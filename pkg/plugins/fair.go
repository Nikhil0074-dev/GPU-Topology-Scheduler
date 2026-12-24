package plugins

import (
	"context"
	"fmt"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"

	"gpu-topology-scheduler/pkg/topology"
)

func wholeGPUs(pod *v1.Pod) (n int64) {
	for _, c := range pod.Spec.Containers {
		q := c.Resources.Limits[topology.Resource]
		n += q.Value()
	}
	return n
}

// unschedulable pods are ignored, so a job that cannot fit never blocks other queues.
func unschedulable(pod *v1.Pod) bool {
	for _, c := range pod.Status.Conditions {
		if c.Type == v1.PodScheduled && c.Reason == v1.PodReasonUnschedulable {
			return true
		}
	}
	return false
}

// checkFair shares GPUs between queues in proportion to their quotas.
func (p *Plugin) checkFair(ctx context.Context, pod *v1.Pod) error {
	mine := pod.Labels[queueLabel]
	if mine == "" || wholeGPUs(pod) == 0 || pod.Labels[topology.GroupLabel] != "" {
		return nil // gangs are left to quota and timeout
	}
	pods, err := p.h.SharedInformerFactory().Core().V1().Pods().Lister().List(labels.Everything())
	if err != nil {
		return err
	}
	used, waiting := map[string]int64{}, map[string]bool{}
	for _, o := range pods {
		q := o.Labels[queueLabel]
		switch {
		case q == "" || o.Status.Phase == v1.PodSucceeded || o.Status.Phase == v1.PodFailed:
		case o.Spec.NodeName != "":
			used[q] += wholeGPUs(o)
		case q != mine && wholeGPUs(o) > 0 && !unschedulable(o) && o.Spec.SchedulerName == pod.Spec.SchedulerName:
			waiting[q] = true
		}
	}
	quota := func(name string) int64 {
		q, err := p.dyn.Resource(queuePolicies).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return 0
		}
		n, _, _ := unstructured.NestedInt64(q.Object, "spec", "gpuQuota")
		return n
	}
	others := map[string][2]int64{}
	for q := range waiting {
		others[q] = [2]int64{used[q], quota(q)}
	}
	if other, hold := topology.Hold(used[mine], quota(mine), others); hold {
		return fmt.Errorf("waiting for queue %s, which has a smaller share", other)
	}
	return nil
}
