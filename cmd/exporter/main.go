// Exporter publishes GPU inventory as a node annotation and Prometheus metrics.
// -mode=mock simulates every worker; -mode=nvml reads the node named by NODE_NAME.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	"gpu-topology-scheduler/pkg/discovery"
	"gpu-topology-scheduler/pkg/topology"
)

var labels = []string{"node", "gpu"}

func gauge(name string) *prometheus.GaugeVec {
	g := prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: name, Help: name}, labels)
	prometheus.MustRegister(g)
	return g
}

var (
	temp     = gauge("gpu_temperature_celsius")
	power    = gauge("gpu_power_usage_watts")
	headroom = gauge("gpu_thermal_headroom_celsius")
	nvlink   = gauge("nvlink_link_status")
)

func publish(ctx context.Context, c kubernetes.Interface, node, leaf string, gpus []topology.GPU, ib bool, spine string, rails ...string) {
	for i, g := range gpus {
		l := prometheus.Labels{"node": node, "gpu": strconv.Itoa(i)}
		temp.With(l).Set(g.TempC)
		power.With(l).Set(g.PowerW)
		headroom.With(l).Set(g.LimitC - g.TempC)
		up := 0.0
		if g.NVLink {
			up = 1
		}
		nvlink.With(l).Set(up)
	}
	raw, _ := json.Marshal(topology.Inventory{Updated: time.Now(), Leaf: leaf, GPUs: gpus, IB: ib, Spine: spine, Rails: rails})
	patch, _ := json.Marshal(map[string]any{"metadata": map[string]any{"annotations": map[string]string{topology.Annotation: string(raw)}}})
	if _, err := c.CoreV1().Nodes().Patch(ctx, node, types.MergePatchType, patch, metav1.PatchOptions{}); err != nil {
		log.Print(err)
	}
}

func main() {
	mode := flag.String("mode", "mock", "mock or nvml")
	flag.Parse()
	cfg, err := clientcmd.BuildConfigFromFlags("", os.Getenv("KUBECONFIG"))
	if err != nil {
		log.Fatal(err)
	}
	c := kubernetes.NewForConfigOrDie(cfg)
	ctx := context.Background()
	http.Handle("/metrics", promhttp.Handler())
	go func() { log.Fatal(http.ListenAndServe(":9500", nil)) }()

	for ; ; time.Sleep(5 * time.Second) {
		if *mode == "nvml" {
			gpus, err := discovery.NVML()
			if err != nil {
				log.Print(err) // the annotation goes stale, so the scheduler rejects the node
				continue
			}
			// The leaf comes from a node label set by the administrator.
			node, err := c.CoreV1().Nodes().Get(ctx, os.Getenv("NODE_NAME"), metav1.GetOptions{})
			if err != nil {
				log.Print(err)
				continue
			}
			publish(ctx, c, node.Name, node.Labels["gpu.topology/leaf"], gpus, ibActive(), node.Labels["gpu.topology/spine"],
				strings.Split(node.Labels["gpu.topology/rails"], ".")...)
			continue
		}
		nodes, err := c.CoreV1().Nodes().List(ctx, metav1.ListOptions{LabelSelector: "!node-role.kubernetes.io/control-plane"})
		if err != nil {
			log.Print(err)
			continue
		}
		for i, n := range nodes.Items {
			t := 62.0 + float64(i*3)
			if i == 2 {
				t = 81
			}
			publish(ctx, c, n.Name, fmt.Sprintf("leaf-%02d", i/2+1), discovery.Mock(n.Name, t), true, "spine-01", "0", "1", "2", "3")
			capacity := []byte(`{"status":{"capacity":{"nvidia.com/gpu":"8"}}}`)
			if i == 3 { // one GPU split into seven MIG instances
				capacity = []byte(`{"status":{"capacity":{"nvidia.com/gpu":"7","nvidia.com/mig-1g.10gb":"7"}}}`)
			}
			if _, err := c.CoreV1().Nodes().Patch(ctx, n.Name, types.MergePatchType, capacity, metav1.PatchOptions{}, "status"); err != nil {
				log.Print(err)
			}
		}
	}
}

func ibActive() bool {
	ports, _ := filepath.Glob("/sys/class/infiniband/*/ports/*")
	for _, p := range ports {
		layer, _ := os.ReadFile(p + "/link_layer")
		state, _ := os.ReadFile(p + "/state")
		if strings.TrimSpace(string(layer)) == "InfiniBand" && strings.Contains(string(state), "ACTIVE") {
			return true
		}
	}
	return false
}
