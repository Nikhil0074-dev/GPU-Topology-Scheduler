package plugins

import (
	"context"
	"fmt"
	"time"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/kubernetes/pkg/scheduler/framework"

	"gpu-topology-scheduler/pkg/topology"
)

var podGroups = schema.GroupVersionResource{Group: "scheduling.example.com", Version: "v1alpha1", Resource: "podgroups"}

var (
	_ framework.QueueSortPlugin = &Plugin{}
	_ framework.ReservePlugin   = &Plugin{}
	_ framework.PermitPlugin    = &Plugin{}
)

func sameGroup(a, b *v1.Pod) bool {
	return a.Namespace == b.Namespace && a.Labels[topology.GroupLabel] == b.Labels[topology.GroupLabel]
}

// Less orders by priority, then age, keeping group members next to each other.
func (p *Plugin) Less(a, b *framework.QueuedPodInfo) bool {
	var pa, pb int32
	if a.Pod.Spec.Priority != nil {
		pa = *a.Pod.Spec.Priority
	}
	if b.Pod.Spec.Priority != nil {
		pb = *b.Pod.Spec.Priority
	}
	if pa != pb {
		return pa > pb
	}
	ta, tb := a.Pod.CreationTimestamp, b.Pod.CreationTimestamp
	if !ta.Equal(&tb) {
		return ta.Before(&tb)
	}
	return a.Pod.Namespace+"/"+a.Pod.Labels[topology.GroupLabel] < b.Pod.Namespace+"/"+b.Pod.Labels[topology.GroupLabel]
}

func (p *Plugin) podGroup(ctx context.Context, pod *v1.Pod) (int, time.Duration, error) {
	name := pod.Labels[topology.GroupLabel]
	g, err := p.dyn.Resource(podGroups).Namespace(pod.Namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return 0, 0, fmt.Errorf("PodGroup %s: %w", name, err)
	}
	minimum, _, _ := unstructured.NestedInt64(g.Object, "spec", "minAvailable")
	secs, _, _ := unstructured.NestedInt64(g.Object, "spec", "scheduleTimeoutSeconds")
	if secs <= 0 || secs > 900 { // the framework allows at most 15 minutes
		secs = 600
	}
	return int(minimum), time.Duration(secs) * time.Second, nil
}

// checkGang stops a group from holding GPUs before all its pods exist.
func (p *Plugin) checkGang(ctx context.Context, pod *v1.Pod) error {
	group := pod.Labels[topology.GroupLabel]
	if group == "" {
		return nil
	}
	minimum, _, err := p.podGroup(ctx, pod)
	if err != nil {
		return err
	}
	pods, err := p.h.SharedInformerFactory().Core().V1().Pods().Lister().Pods(pod.Namespace).
		List(labels.SelectorFromSet(labels.Set{topology.GroupLabel: group}))
	if err != nil {
		return err
	}
	if len(pods) < minimum {
		return fmt.Errorf("PodGroup needs %d pods, %d exist", minimum, len(pods))
	}
	return nil
}

// Permit holds each member until minAvailable pods have a place.
// Waiting pods are already assumed, so their GPUs stay reserved.
func (p *Plugin) Permit(ctx context.Context, _ *framework.CycleState, pod *v1.Pod, _ string) (*framework.Status, time.Duration) {
	if pod.Labels[topology.GroupLabel] == "" {
		return nil, 0
	}
	minimum, timeout, err := p.podGroup(ctx, pod)
	if err != nil {
		return framework.AsStatus(err), 0
	}
	all, err := p.h.SnapshotSharedLister().NodeInfos().List()
	if err != nil {
		return framework.AsStatus(err), 0
	}
	placed := 1 // this pod is not in the snapshot yet
	for _, ni := range all {
		for _, pi := range ni.Pods {
			phase := pi.Pod.Status.Phase
			if pi.Pod.UID != pod.UID && sameGroup(pod, pi.Pod) && phase != v1.PodSucceeded && phase != v1.PodFailed {
				placed++
			}
		}
	}
	if placed < minimum {
		return framework.NewStatus(framework.Wait), timeout
	}
	p.h.IterateOverWaitingPods(func(w framework.WaitingPod) {
		if sameGroup(pod, w.GetPod()) {
			w.Allow(Name)
		}
	})
	return nil, 0
}

func (p *Plugin) Reserve(context.Context, *framework.CycleState, *v1.Pod, string) *framework.Status {
	return nil
}

// Unreserve releases the whole group when one member times out or fails.
func (p *Plugin) Unreserve(_ context.Context, _ *framework.CycleState, pod *v1.Pod, _ string) {
	if pod.Labels[topology.GroupLabel] == "" {
		return
	}
	p.h.IterateOverWaitingPods(func(w framework.WaitingPod) {
		if sameGroup(pod, w.GetPod()) {
			w.Reject(Name, "gang member released")
		}
	})
}
