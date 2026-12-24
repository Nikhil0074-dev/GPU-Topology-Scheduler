package main

import (
	"context"
	"net/http"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
)

type job struct {
	Pod   string `json:"pod"`
	Node  string `json:"node"`
	Phase string `json:"phase"`
	Group string `json:"group"`
	Queue string `json:"queue"`
}

type policy struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Spec any    `json:"spec"`
}

// extra serves the read-only job and policy lists. Clients are nil in demo mode.
func extra(c kubernetes.Interface, d dynamic.Interface, reply func(http.ResponseWriter, any, error)) {
	http.HandleFunc("GET /api/v1/jobs", func(w http.ResponseWriter, r *http.Request) {
		out := []job{}
		if c == nil {
			reply(w, out, nil)
			return
		}
		pods, err := c.CoreV1().Pods("").List(r.Context(), metav1.ListOptions{})
		if err != nil {
			reply(w, nil, err)
			return
		}
		for _, p := range pods.Items {
			if p.Spec.SchedulerName == "gpu-topology-scheduler" {
				out = append(out, job{p.Namespace + "/" + p.Name, p.Spec.NodeName, string(p.Status.Phase),
					p.Labels["scheduling.example.com/pod-group"], p.Labels["scheduling.example.com/queue"]})
			}
		}
		reply(w, out, nil)
	})
	http.HandleFunc("GET /api/v1/policies", func(w http.ResponseWriter, r *http.Request) {
		out, err := policies(r.Context(), d)
		reply(w, out, err)
	})
}

func policies(ctx context.Context, d dynamic.Interface) ([]policy, error) {
	out := []policy{}
	if d == nil {
		return out, nil
	}
	for _, resource := range []string{"queuepolicies", "podgroups"} {
		list, err := d.Resource(schema.GroupVersionResource{Group: "scheduling.example.com", Version: "v1alpha1", Resource: resource}).
			List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, err
		}
		for _, o := range list.Items {
			out = append(out, policy{o.GetKind(), o.GetName(), o.Object["spec"]})
		}
	}
	return out, nil
}
