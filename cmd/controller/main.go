// Controller emits events for throttling, topology drift and preemption advice.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"time"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/scheme"
	typed "k8s.io/client-go/kubernetes/typed/core/v1"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/tools/record"

	"gpu-topology-scheduler/pkg/advisor"
	"gpu-topology-scheduler/pkg/topology"
)

func gpus(p *v1.Pod) (n int64) {
	for _, c := range p.Spec.Containers {
		q := c.Resources.Limits[topology.Resource]
		n += q.Value()
	}
	return n
}

func priority(p *v1.Pod) int32 {
	if p.Spec.Priority == nil {
		return 0
	}
	return *p.Spec.Priority
}

func main() {
	cfg, err := clientcmd.BuildConfigFromFlags("", os.Getenv("KUBECONFIG"))
	if err != nil {
		log.Fatal(err)
	}
	c := kubernetes.NewForConfigOrDie(cfg)
	b := record.NewBroadcaster()
	b.StartRecordingToSink(&typed.EventSinkImpl{Interface: c.CoreV1().Events("")})
	events := b.NewRecorder(scheme.Scheme, v1.EventSource{Component: "gpu-advisor"})

	ctx := context.Background()
	known, last := map[string]string{}, map[string]string{}
	// report emits only when the message for a key changes.
	report := func(key string, obj *v1.ObjectReference, reason, msg string) {
		if last[key] != msg && msg != "" {
			events.Event(obj, v1.EventTypeWarning, reason, msg)
			log.Printf("%s %s: %s", reason, obj.Name, msg)
		}
		last[key] = msg
	}

	for ; ; time.Sleep(10 * time.Second) {
		nodes, err1 := c.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
		pods, err2 := c.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
		if err1 != nil || err2 != nil {
			log.Print(err1, err2)
			continue
		}
		for _, n := range nodes.Items {
			in, err := topology.Parse(n.Annotations[topology.Annotation])
			if err != nil {
				continue
			}
			ref := &v1.ObjectReference{Kind: "Node", Name: n.Name, UID: n.UID}
			msg := ""
			if in.Headroom() <= 0 {
				msg = "GPU at or above its thermal limit; checkpoint and reschedule"
			}
			report("hot/"+n.Name, ref, "ThermalThrottleRisk", msg)

			ids := []string{}
			for _, g := range in.GPUs {
				ids = append(ids, g.UUID)
			}
			sort.Strings(ids)
			now := strings.Join(ids, ",")
			if old, seen := known[n.Name]; seen && old != now {
				events.Event(ref, v1.EventTypeWarning, "TopologyDrift", fmt.Sprintf("GPU set changed, now %d devices", len(ids)))
			}
			known[n.Name] = now
		}

		for i := range pods.Items {
			p := &pods.Items[i]
			if p.Spec.SchedulerName != "gpu-topology-scheduler" || p.Spec.NodeName != "" || p.Status.Phase != v1.PodPending {
				continue
			}
			msg := ""
			for _, n := range nodes.Items {
				in, err := topology.Parse(n.Annotations[topology.Annotation])
				if err != nil || in.Check(time.Now(), topology.Requirements{Count: gpus(p), MinHeadroom: topology.MinHeadroom}) != nil {
					continue
				}
				q := n.Status.Allocatable[topology.Resource]
				free := q.Value()
				var running []advisor.Running
				for j := range pods.Items {
					r := &pods.Items[j]
					if r.Spec.NodeName != n.Name || r.Status.Phase == v1.PodSucceeded || r.Status.Phase == v1.PodFailed {
						continue
					}
					free -= gpus(r)
					a := advisor.Running{Name: r.Namespace + "/" + r.Name, Priority: priority(r), GPUs: gpus(r),
						Protected: r.Namespace == "kube-system" || r.Labels[topology.GroupLabel] != ""}
					if r.Status.StartTime != nil {
						a.Started = r.Status.StartTime.Time
					}
					a.Checkpoint, _ = time.Parse(time.RFC3339, r.Annotations["gpu.topology/checkpoint-at"])
					running = append(running, a)
				}
				if v, ok := advisor.Victims(time.Now(), priority(p), gpus(p), free, running); ok {
					msg = fmt.Sprintf("on %s, stopping %s would free enough GPUs", n.Name, strings.Join(v, ", "))
					break
				}
			}
			report("preempt/"+string(p.UID), &v1.ObjectReference{Kind: "Pod", Namespace: p.Namespace, Name: p.Name, UID: p.UID},
				"PreemptionAdvice", msg)
		}
	}
}
