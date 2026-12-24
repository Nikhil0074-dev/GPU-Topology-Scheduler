// API and dashboard. -demo uses a virtual cluster instead of Kubernetes.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	"gpu-topology-scheduler/pkg/discovery"
	"gpu-topology-scheduler/pkg/history"
	"gpu-topology-scheduler/pkg/simulator"
	"gpu-topology-scheduler/pkg/topology"
)

//go:embed web
var web embed.FS

func demo() (out []simulator.Node) {
	for i, t := range []float64{62, 65, 81, 68} {
		name := fmt.Sprintf("node-%c", 'a'+i)
		out = append(out, simulator.Node{Name: name, Inventory: topology.Inventory{
			Updated: time.Now(), Leaf: fmt.Sprintf("leaf-%02d", i/2+1), IB: true, Spine: "spine-01", GPUs: discovery.Mock(name, t)}})
	}
	return out
}

func live(ctx context.Context, c kubernetes.Interface) ([]simulator.Node, error) {
	nodes, err := c.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	pods, err := c.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	used := map[string]int64{}
	for _, p := range pods.Items {
		if p.Status.Phase == v1.PodSucceeded || p.Status.Phase == v1.PodFailed {
			continue
		}
		for _, ct := range p.Spec.Containers {
			q := ct.Resources.Limits[topology.Resource]
			used[p.Spec.NodeName] += q.Value()
		}
	}
	out := []simulator.Node{}
	for _, n := range nodes.Items {
		if in, err := topology.Parse(n.Annotations[topology.Annotation]); err == nil {
			mig := map[string]int64{}
			for name, q := range n.Status.Allocatable {
				if strings.HasPrefix(string(name), topology.MIGPrefix) {
					mig[strings.TrimPrefix(string(name), topology.MIGPrefix)] = q.Value()
				}
			}
			out = append(out, simulator.Node{Name: n.Name, Used: used[n.Name], Inventory: in, MIG: mig})
		}
	}
	return out, nil
}

func main() {
	isDemo := flag.Bool("demo", false, "use a virtual cluster")
	file := flag.String("history", "placements.jsonl", "placement history file")
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	flag.Parse()
	token := os.Getenv("GTS_TOKEN")
	if token == "" && !loopback(*addr) {
		log.Fatal("set GTS_TOKEN before listening beyond this computer")
	}
	var store history.Log
	var err error
	if url := os.Getenv("DATABASE_URL"); url != "" {
		store, err = history.OpenPostgres(url)
	} else {
		store, err = history.Open(*file)
	}
	if err != nil {
		log.Fatal(err)
	}
	var c kubernetes.Interface
	var d dynamic.Interface
	if !*isDemo {
		cfg, err := clientcmd.BuildConfigFromFlags("", os.Getenv("KUBECONFIG"))
		if err != nil {
			log.Fatal(err)
		}
		c = kubernetes.NewForConfigOrDie(cfg)
		d = dynamic.NewForConfigOrDie(cfg)
	}
	nodes := func(ctx context.Context) ([]simulator.Node, error) {
		if *isDemo {
			return demo(), nil
		}
		return live(ctx, c)
	}
	reply := func(w http.ResponseWriter, v any, err error) {
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
	http.HandleFunc("GET /api/v1/topology/nodes", func(w http.ResponseWriter, r *http.Request) {
		n, err := nodes(r.Context())
		reply(w, n, err)
	})
	http.HandleFunc("POST /api/v1/simulate", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Job  simulator.Job `json:"job"`
			Hot  []string      `json:"hot"`
			Down []string      `json:"down"`
		}
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req)
		if err != nil || req.Job.Pods < 1 || req.Job.Pods > 1000 || req.Job.GPUs < 1 || req.Job.Weights != nil && !req.Job.Weights.Valid() {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		n, err := nodes(r.Context())
		if err != nil {
			reply(w, nil, err)
			return
		}
		n = simulator.Inject(n, req.Hot, req.Down)
		reply(w, map[string]any{
			"result":        simulator.Run(n, []simulator.Job{req.Job})[0],
			"nodes":         simulator.Explain(n, req.Job),
			"baseline":      simulator.FirstFit(n, req.Job),
			"fragmentation": simulator.Fragmentation(n),
			"capacity":      simulator.Capacity(n, req.Job),
		}, nil)
	})
	http.HandleFunc("GET /api/v1/placements", func(w http.ResponseWriter, r *http.Request) {
		reply(w, store.List(), nil)
	})
	if !*isDemo {
		go record(c, store)
	}
	extra(c, d, reply)
	http.HandleFunc("GET /api/v1/settings", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{"demo": *isDemo, "tokenRequired": token != "",
			"database": os.Getenv("DATABASE_URL") != "", "minHeadroomDefault": topology.MinHeadroom}, nil)
	})
	static, _ := fs.Sub(web, "web")
	http.Handle("/", http.FileServerFS(static))
	log.Printf("listening on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, protect(token, http.DefaultServeMux))) // no TLS: use a proxy for remote access
}

// record copies placement events into the store before Kubernetes expires them.
func record(c kubernetes.Interface, store history.Log) {
	for ; ; time.Sleep(10 * time.Second) {
		events, err := c.CoreV1().Events("").List(context.Background(), metav1.ListOptions{FieldSelector: "reason=GPUPlacement"})
		if err != nil {
			log.Print(err)
			continue
		}
		for _, e := range events.Items {
			err := store.Add(history.Record{ID: string(e.UID), Time: e.CreationTimestamp.Time,
				Pod: e.InvolvedObject.Namespace + "/" + e.InvolvedObject.Name, Decision: e.Message})
			if err != nil {
				log.Print(err)
			}
		}
	}
}
