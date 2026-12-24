// Package simulator places jobs on a virtual cluster with the scheduler's own rules.
// It shares the scheduler's leaf scoring and does not model MIG, CPU or memory.
package simulator

import (
	"time"

	"gpu-topology-scheduler/pkg/topology"
)

type Node struct {
	Name      string             `json:"name"`
	MIG       map[string]int64   `json:"mig,omitempty"` // instances per profile
	Used      int64              `json:"used"`
	Inventory topology.Inventory `json:"inventory"`
}

// Job is a gang of Pods, each needing GPUs whole GPUs.
type Job struct {
	Name string `json:"name"`
	Pods int    `json:"pods"`
	GPUs int64  `json:"gpus"`

	MinHeadroom float64 `json:"minHeadroom"` // 0 means the default
	Weights     *topology.Weights `json:"weights"`     // nil means the defaults
}

type Result struct {
	Job    string   `json:"job"`
	Nodes  []string `json:"nodes"`
	Scores []int64  `json:"scores"`
	Reason string   `json:"reason,omitempty"`
}

// Run places jobs in order. A job that does not fit completely takes nothing.
func Run(nodes []Node, jobs []Job) []Result {
	state := append([]Node(nil), nodes...)
	out := []Result{}
	for _, j := range jobs {
		trial := append([]Node(nil), state...)
		res := Result{Job: j.Name}
		leaves := map[string]int{}
		for p := 0; p < j.Pods; p++ {
			scores := leafScores(trial, leaves)
			best, score := -1, int64(-1)
			for i, n := range trial {
				req := topology.Requirements{Count: j.GPUs, MinHeadroom: j.headroom()}
				total := int64(len(n.Inventory.GPUs))
				if total-n.Used < j.GPUs || n.Inventory.Check(time.Now(), req) != nil {
					continue
				}
				loc := -1.0
				if j.Pods > 1 {
					loc = scores[n.Inventory.Leaf]
				}
				if s := n.Inventory.ScoreWith(j.Weights, n.Used+j.GPUs, total, loc).Total; s > score {
					best, score = i, s
				}
			}
			if best < 0 {
				break
			}
			trial[best].Used += j.GPUs
			leaves[trial[best].Inventory.Leaf]++
			res.Nodes = append(res.Nodes, trial[best].Name)
			res.Scores = append(res.Scores, score)
		}
		if j.Pods < 1 || j.GPUs < 1 || len(res.Nodes) < j.Pods {
			res = Result{Job: j.Name, Reason: "not enough suitable GPUs or invalid job"}
		} else {
			state = trial
		}
		out = append(out, res)
	}
	return out
}

func leafScores(nodes []Node, peers map[string]int) map[string]float64 {
	free := map[string]int64{}
	spine := map[string]string{}
	for _, n := range nodes {
		spine[n.Inventory.Leaf] = n.Inventory.Spine
		free[n.Inventory.Leaf] += max(0, int64(len(n.Inventory.GPUs))-n.Used)
	}
	return topology.LeafScores(peers, free, spine)
}

func (j Job) headroom() float64 {
	if j.MinHeadroom > 0 {
		return j.MinHeadroom
	}
	return topology.MinHeadroom
}

// Capacity is how many copies of the job fit at once, up to 100.
func Capacity(nodes []Node, j Job) int {
	jobs := make([]Job, 100)
	for i := range jobs {
		jobs[i] = j
	}
	n := 0
	for _, r := range Run(nodes, jobs) {
		if r.Reason == "" {
			n++
		}
	}
	return n
}
