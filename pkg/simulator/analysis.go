package simulator

import (
	"time"

	"gpu-topology-scheduler/pkg/topology"
)

// Verdict explains how one node looks to the first pod of a job.
type Verdict struct {
	Node   string `json:"node"`
	Result string `json:"result"`
}

// Inject returns a copy of the cluster with some nodes overheated or failed.
func Inject(nodes []Node, hot, down []string) []Node {
	has := func(l []string, s string) bool {
		for _, v := range l {
			if v == s {
				return true
			}
		}
		return false
	}
	out := append([]Node(nil), nodes...)
	for i := range out {
		g := append([]topology.GPU(nil), out[i].Inventory.GPUs...)
		for k := range g {
			if has(hot, out[i].Name) {
				g[k].TempC = g[k].LimitC - 2
			}
			if has(down, out[i].Name) {
				g[k].Healthy = false
			}
		}
		out[i].Inventory.GPUs = g
	}
	return out
}

func Explain(nodes []Node, j Job) []Verdict {
	out := []Verdict{}
	scores := leafScores(nodes, nil)
	for _, n := range nodes {
		total := int64(len(n.Inventory.GPUs))
		v := Verdict{Node: n.Name}
		loc := -1.0
		if j.Pods > 1 {
			loc = scores[n.Inventory.Leaf]
		}
		if err := n.Inventory.Check(time.Now(), topology.Requirements{Count: j.GPUs, MinHeadroom: j.headroom()}); err != nil {
			v.Result = "rejected: " + err.Error()
		} else if total-n.Used < j.GPUs {
			v.Result = "rejected: not enough free GPUs"
		} else {
			v.Result = n.Inventory.ScoreWith(j.Weights, n.Used+j.GPUs, total, loc).String()
		}
		out = append(out, v)
	}
	return out
}

// FirstFit is a naive baseline that counts GPUs only. It is not the Kubernetes default scheduler.
func FirstFit(nodes []Node, j Job) []string {
	state := append([]Node(nil), nodes...)
	out := []string{}
	for p := 0; p < j.Pods; p++ {
		for i := range state {
			if int64(len(state[i].Inventory.GPUs))-state[i].Used >= j.GPUs {
				state[i].Used += j.GPUs
				out = append(out, state[i].Name)
				break
			}
		}
	}
	return out
}

// Fragmentation is the share of free GPUs that sit on partly used nodes.
func Fragmentation(nodes []Node) float64 {
	var free, whole int64
	for _, n := range nodes {
		f := max(0, int64(len(n.Inventory.GPUs))-n.Used)
		free += f
		if n.Used == 0 {
			whole += f
		}
	}
	if free == 0 {
		return 0
	}
	return 1 - float64(whole)/float64(free)
}
