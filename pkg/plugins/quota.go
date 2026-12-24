package plugins

import (
	"context"
	"fmt"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"gpu-topology-scheduler/pkg/topology"
)

const queueLabel = "scheduling.example.com/queue"

var queuePolicies = podGroups.GroupVersion().WithResource("queuepolicies")

// checkQuota limits the whole GPUs held by one queue, counting assumed pods.
// For a gang it asks for room for every member still to be placed.
// MIG instances are not counted, and unlabelled pods have no quota.
func (p *Plugin) checkQuota(ctx context.Context, pod *v1.Pod, r topology.Requirements) error {
	queue := pod.Labels[queueLabel]
	if queue == "" || r.Resource != topology.Resource {
		return nil
	}
	q, err := p.dyn.Resource(queuePolicies).Get(ctx, queue, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("QueuePolicy %s: %w", queue, err)
	}
	quota, _, _ := unstructured.NestedInt64(q.Object, "spec", "gpuQuota")
	all, err := p.h.SnapshotSharedLister().NodeInfos().List()
	if err != nil {
		return err
	}
	var used int64
	members := 0
	for _, ni := range all {
		for _, pi := range ni.Pods {
			o := pi.Pod
			if o.Status.Phase == v1.PodSucceeded || o.Status.Phase == v1.PodFailed {
				continue
			}
			if r.Group != "" && sameGroup(pod, o) {
				members++
			}
			if o.Labels[queueLabel] == queue {
				for _, c := range o.Spec.Containers {
					g := c.Resources.Limits[topology.Resource]
					used += g.Value()
				}
			}
		}
	}
	need := r.Count
	if r.Group != "" {
		minimum, _, err := p.podGroup(ctx, pod)
		if err != nil {
			return err
		}
		need *= int64(max(1, minimum-members))
	}
	if used+need > quota {
		return fmt.Errorf("queue %s quota exceeded: %d used, %d needed, limit %d", queue, used, need, quota)
	}
	return nil
}
