// Package topology holds the node GPU inventory and the pure scoring rules.
package topology

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	Annotation  = "gpu.topology/inventory"
	Resource    = "nvidia.com/gpu"
	MinHeadroom = 12.0
	MaxAge      = 30 * time.Second
	MIGPrefix   = "nvidia.com/mig-" // device plugin "mixed" MIG strategy
	GroupLabel  = "scheduling.example.com/pod-group"
)

type GPU struct {
	UUID    string  `json:"uuid"`
	Model   string  `json:"model,omitempty"`
	TempC   float64 `json:"tempC"`
	LimitC  float64 `json:"limitC"`
	PowerW  float64 `json:"powerW,omitempty"`
	Healthy bool    `json:"healthy"`
	NVLink  bool    `json:"nvlink"`
	Switch  bool    `json:"switch,omitempty"` // linked through NVSwitch
	Peers   []int   `json:"peers,omitempty"`  // GPU indexes linked directly
	PCIBus  string  `json:"pciBus,omitempty"`
	PCIeGen int     `json:"pcieGen,omitempty"`
	NUMA    int     `json:"numa"`
}

type Inventory struct {
	Updated time.Time `json:"updated"`
	Leaf    string    `json:"leaf"`
	GPUs    []GPU     `json:"gpus"`
	Rails   []string  `json:"rails,omitempty"`
	Spine   string    `json:"spine,omitempty"` // spine group above the leaf
	IB      bool      `json:"ib"` // at least one active InfiniBand port
}

// Requirements are the hard constraints of one pod.
type Requirements struct {
	Count       int64
	Resource    string // whole GPU or one MIG profile
	IB          bool
	Group       string
	Model       string // substring of the GPU model; empty means any
	NVLink      bool
	MinHeadroom float64
}

func Parse(s string) (Inventory, error) {
	var in Inventory
	if s == "" {
		return in, errors.New("no GPU inventory")
	}
	err := json.Unmarshal([]byte(s), &in)
	return in, err
}

// Headroom is the margin of the hottest GPU.
func (in Inventory) Headroom() float64 {
	if len(in.GPUs) == 0 {
		return 0
	}
	h := in.GPUs[0].LimitC - in.GPUs[0].TempC
	for _, g := range in.GPUs[1:] {
		h = min(h, g.LimitC-g.TempC)
	}
	return h
}

func (in Inventory) Check(now time.Time, r Requirements) error {
	if now.Sub(in.Updated) > MaxAge {
		return errors.New("stale GPU telemetry")
	}
	if r.IB && !in.IB {
		return errors.New("no active InfiniBand port")
	}
	for _, g := range in.GPUs {
		switch {
		case !g.Healthy:
			return errors.New("unhealthy GPU on node")
		case r.Model != "" && !strings.Contains(g.Model, r.Model):
			return fmt.Errorf("GPU model is not %s", r.Model)
		case r.NVLink && r.Count > 1 && !g.NVLink:
			return errors.New("NVLink required")
		}
	}
	if in.Headroom() < r.MinHeadroom {
		return fmt.Errorf("thermal headroom below %.0f C", r.MinHeadroom)
	}
	return nil
}

type Breakdown struct {
	NVLink, Thermal, Packing, Locality, Total int64
}

func (b Breakdown) String() string {
	return fmt.Sprintf("total %d (NVLink %d, thermal %d, packing %d, locality %d; -1 = n/a)", b.Total, b.NVLink, b.Thermal, b.Packing, b.Locality)
}

// nvlinkScore is the share of GPU pairs with a fast path, 0..100.
func (in Inventory) nvlinkScore() float64 {
	n := len(in.GPUs)
	if n < 2 {
		return 100
	}
	links := 0
	for _, g := range in.GPUs {
		if g.Switch {
			links += n - 1
		} else {
			links += min(len(g.Peers), n-1)
		}
	}
	return 100 * float64(links) / float64(n*(n-1))
}

// Score uses the proposal weights, renormalised over the terms available.
// used includes this pod. locality is the InfiniBand score, or -1 for single-node jobs.
func (in Inventory) Score(used, total int64, locality float64) Breakdown {
	return in.ScoreWith(nil, used, total, locality)
}

// Weights replaces the default scoring weights. Locality applies to pod groups only.
type Weights struct {
	NVLink   float64 `json:"nvlink"`
	Locality float64 `json:"locality"`
	Thermal  float64 `json:"thermal"`
	Packing  float64 `json:"packing"`
}

// Valid requires no negative weight and something to score single pods with.
func (w Weights) Valid() bool {
	return min(w.NVLink, w.Locality, w.Thermal, w.Packing) >= 0 && w.NVLink+w.Thermal+w.Packing > 0
}

// ScoreWith uses custom weights, or the proposal's when custom is nil.
func (in Inventory) ScoreWith(custom *Weights, used, total int64, locality float64) Breakdown {
	if total == 0 || len(in.GPUs) == 0 {
		return Breakdown{}
	}
	n := in.nvlinkScore()
	t := max(0, min(100, 5*in.Headroom()))
	f := 100 * float64(min(used, total)) / float64(total)
	w := Weights{NVLink: 35, Thermal: 20, Packing: 15}
	if locality >= 0 {
		w = Weights{NVLink: 30, Locality: 35, Thermal: 15, Packing: 10}
	}
	if custom != nil {
		w = *custom
	}
	sum, weight := w.NVLink*n+w.Thermal*t+w.Packing*f, w.NVLink+w.Thermal+w.Packing
	if locality >= 0 {
		sum, weight = sum+w.Locality*locality, weight+w.Locality
	}
	sum /= weight
	return Breakdown{int64(n), int64(t), int64(f), int64(locality), int64(sum)}
}

// LeafScores rates InfiniBand leaves 0..100, shared by the scheduler and simulator.
// peers counts placed group members per leaf; free counts free GPUs per leaf.
// With no members placed yet, leaves with more free capacity win.
func LeafScores(peers map[string]int, free map[string]int64, spine map[string]string) map[string]float64 {
	total, most := 0, int64(1)
	for _, p := range peers {
		total += p
	}
	for _, f := range free {
		most = max(most, f)
	}
	out := map[string]float64{}
	for leaf, f := range free {
		if total > 0 {
			// A peer on the same leaf counts fully, one behind the same spine counts half.
			near := float64(peers[leaf])
			for other, n := range peers {
				if other != leaf && spine[leaf] != "" && spine[leaf] == spine[other] {
					near += 0.5 * float64(n)
				}
			}
			out[leaf] = 100 * near / float64(total)
		} else {
			out[leaf] = 100 * float64(f) / float64(most)
		}
	}
	return out
}
