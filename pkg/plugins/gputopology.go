// Package plugins implements PreFilter, Filter, PreScore, Score and PostBind.
package plugins

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	"k8s.io/kubernetes/pkg/scheduler/framework"
	fwruntime "k8s.io/kubernetes/pkg/scheduler/framework/runtime"

	"gpu-topology-scheduler/pkg/topology"
)

const Name = "GPUTopology"

const (
	reqKey   framework.StateKey = Name + "/requirements"
	scoreKey framework.StateKey = Name + "/scores"
)

type reqState struct{ topology.Requirements }

func (s *reqState) Clone() framework.StateData { return s }

type scoreState struct {
	locality map[string]float64 // nil for single-node jobs
	byNode   sync.Map
}

func (s *scoreState) Clone() framework.StateData { return s }

type Plugin struct {
	h   framework.Handle
	dyn dynamic.Interface
	min float64 // cluster thermal policy
	weights *topology.Weights // nil means the defaults
}

var (
	_ framework.PreFilterPlugin = &Plugin{}
	_ framework.FilterPlugin    = &Plugin{}
	_ framework.PreScorePlugin  = &Plugin{}
	_ framework.ScorePlugin     = &Plugin{}
	_ framework.PostBindPlugin  = &Plugin{}
)

func New(_ context.Context, obj runtime.Object, h framework.Handle) (framework.Plugin, error) {
	dyn, err := dynamic.NewForConfig(h.KubeConfig())
	if err != nil {
		return nil, err
	}
	h.SharedInformerFactory().Core().V1().Pods().Lister() // register before informers start
	args := struct {
		MinHeadroomC float64           `json:"minHeadroomC"`
		Weights      *topology.Weights `json:"weights"`
	}{MinHeadroomC: topology.MinHeadroom}
	if err := fwruntime.DecodeInto(obj, &args); err != nil {
		return nil, err
	}
	if args.Weights != nil && !args.Weights.Valid() {
		return nil, errors.New("invalid scoring weights")
	}
	return &Plugin{h: h, dyn: dyn, min: args.MinHeadroomC, weights: args.Weights}, nil
}

func (p *Plugin) Name() string { return Name }

func (p *Plugin) PreFilter(ctx context.Context, state *framework.CycleState, pod *v1.Pod) (*framework.PreFilterResult, *framework.Status) {
	r := topology.Requirements{
		Model:       pod.Annotations["gpu.topology/model"],
		NVLink:      pod.Annotations["gpu.topology/require-nvlink"] == "true",
		MinHeadroom: p.min,
	}
	r.IB = pod.Annotations["gpu.topology/require-infiniband"] == "true"
	r.Group = pod.Labels[topology.GroupLabel]
	for _, c := range pod.Spec.Containers {
		for name, q := range c.Resources.Limits {
			n := string(name)
			if n != topology.Resource && !strings.HasPrefix(n, topology.MIGPrefix) {
				continue
			}
			if r.Resource != "" && r.Resource != n {
				return nil, framework.NewStatus(framework.UnschedulableAndUnresolvable, "use one GPU resource type per pod")
			}
			r.Resource = n
			r.Count += q.Value()
		}
	}
	if r.Resource != topology.Resource {
		r.NVLink = false
	}
	if r.Count == 0 {
		return nil, framework.NewStatus(framework.Skip)
	}
	if v := pod.Annotations["gpu.topology/min-headroom"]; v != "" {
		h, err := strconv.ParseFloat(v, 64)
		if err != nil || !(h >= 0) {
			return nil, framework.NewStatus(framework.UnschedulableAndUnresolvable, "invalid min-headroom annotation")
		}
		r.MinHeadroom = max(p.min, h)
	}
	if err := p.checkGang(ctx, pod); err != nil {
		return nil, framework.NewStatus(framework.Unschedulable, err.Error())
	}
	if err := errors.Join(p.checkQuota(ctx, pod, r), p.checkFair(ctx, pod)); err != nil {
		return nil, framework.NewStatus(framework.Unschedulable, err.Error())
	}
	state.Write(reqKey, &reqState{r})
	return nil, nil
}

func (p *Plugin) PreFilterExtensions() framework.PreFilterExtensions { return nil }

func requirements(state *framework.CycleState) (topology.Requirements, error) {
	d, err := state.Read(reqKey)
	if err != nil {
		return topology.Requirements{}, err
	}
	return d.(*reqState).Requirements, nil
}

func (p *Plugin) Filter(_ context.Context, state *framework.CycleState, pod *v1.Pod, ni *framework.NodeInfo) *framework.Status {
	r, err := requirements(state)
	if err != nil {
		return framework.AsStatus(err)
	}
	in, err := topology.Parse(ni.Node().Annotations[topology.Annotation])
	if err == nil {
		err = in.Check(time.Now(), r)
	}
	if err == nil {
		if rail := in.MissingRail(pod.Annotations["gpu.topology/require-rails"]); rail != "" {
			err = errors.New("InfiniBand rail not active: " + rail)
		}
	}
	if err != nil {
		return framework.NewStatus(framework.Unschedulable, err.Error())
	}
	return nil
}

func (p *Plugin) PreScore(_ context.Context, state *framework.CycleState, pod *v1.Pod, nodes []*framework.NodeInfo) *framework.Status {
	r, err := requirements(state)
	if err != nil {
		return framework.NewStatus(framework.Skip)
	}
	s := &scoreState{}
	if r.Group != "" {
		all, err := p.h.SnapshotSharedLister().NodeInfos().List()
		if err != nil {
			return framework.AsStatus(err)
		}
		s.locality = locality(all, nodes, pod.Namespace, r)
	}
	state.Write(scoreKey, s)
	return nil
}

func (p *Plugin) Score(_ context.Context, state *framework.CycleState, _ *v1.Pod, node string) (int64, *framework.Status) {
	r, err := requirements(state)
	if err != nil {
		return 0, framework.AsStatus(err)
	}
	d, err := state.Read(scoreKey)
	if err != nil {
		return 0, framework.AsStatus(err)
	}
	ni, err := p.h.SnapshotSharedLister().NodeInfos().Get(node)
	if err != nil {
		return 0, framework.AsStatus(err)
	}
	in, err := topology.Parse(ni.Node().Annotations[topology.Annotation])
	if err != nil {
		return 0, framework.AsStatus(err)
	}
	s := d.(*scoreState)
	loc := -1.0
	if s.locality != nil {
		loc = s.locality[node]
	}
	res := v1.ResourceName(r.Resource)
	b := in.ScoreWith(p.weights, r.Count+ni.Requested.ScalarResources[res], ni.Allocatable.ScalarResources[res], loc)
	s.byNode.Store(node, b)
	return b.Total, nil
}

func (p *Plugin) ScoreExtensions() framework.ScoreExtensions { return nil }

// PostBind records why the node was chosen. With a single feasible node, scoring is skipped.
func (p *Plugin) PostBind(_ context.Context, state *framework.CycleState, pod *v1.Pod, node string) {
	if _, err := requirements(state); err != nil {
		return
	}
	note := "only feasible node, not scored"
	if d, err := state.Read(scoreKey); err == nil {
		if b, ok := d.(*scoreState).byNode.Load(node); ok {
			note = b.(topology.Breakdown).String()
		}
	}
	p.h.EventRecorder().Eventf(pod, nil, v1.EventTypeNormal, "GPUPlacement", "Scheduling", "%s: %s", node, note)
}

func leafOf(ni *framework.NodeInfo) string {
	in, err := topology.Parse(ni.Node().Annotations[topology.Annotation])
	if err != nil || in.Leaf == "" {
		return ni.Node().Name // unknown leaf: only the node itself counts as local
	}
	return in.Leaf
}

// locality scores candidates 0..100 by InfiniBand leaf. With group members already
// placed, their leaves win. For the first member, leaves with more free capacity win.
func locality(all, candidates []*framework.NodeInfo, namespace string, r topology.Requirements) map[string]float64 {
	res := v1.ResourceName(r.Resource)
	peers, free := map[string]int{}, map[string]int64{}
	spine := map[string]string{}
	for _, ni := range all {
		leaf := leafOf(ni)
		if in, err := topology.Parse(ni.Node().Annotations[topology.Annotation]); err == nil {
			spine[leaf] = in.Spine
		}
		free[leaf] += max(0, ni.Allocatable.ScalarResources[res]-ni.Requested.ScalarResources[res])
		for _, pi := range ni.Pods {
			if pi.Pod.Namespace == namespace && pi.Pod.Labels[topology.GroupLabel] == r.Group {
				peers[leaf]++
			}
		}
	}
	scores := topology.LeafScores(peers, free, spine)
	out := map[string]float64{}
	for _, ni := range candidates {
		out[ni.Node().Name] = scores[leafOf(ni)]
	}
	return out
}
