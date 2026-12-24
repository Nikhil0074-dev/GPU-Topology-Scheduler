// Package advisor recommends preemption victims. It never evicts anything.
package advisor

import (
	"sort"
	"time"
)

const (
	MaxCheckpointAge = 30 * time.Minute
	MinRuntime       = 10 * time.Minute
)

type Running struct {
	Name                string
	Priority            int32
	GPUs                int64
	Started, Checkpoint time.Time
	Protected           bool // system pods and gang members
}

// Victims returns the lowest-priority checkpointed pods whose GPUs, with the free
// ones, cover need. ok is false if preemption cannot or need not help.
func Victims(now time.Time, priority int32, need, free int64, pods []Running) (names []string, ok bool) {
	if need <= free {
		return nil, false
	}
	var c []Running
	for _, p := range pods {
		if !p.Protected && p.GPUs > 0 && p.Priority < priority && !p.Checkpoint.IsZero() &&
			now.Sub(p.Checkpoint) <= MaxCheckpointAge && now.Sub(p.Started) >= MinRuntime {
			c = append(c, p)
		}
	}
	sort.Slice(c, func(i, j int) bool {
		if c[i].Priority != c[j].Priority {
			return c[i].Priority < c[j].Priority
		}
		return c[i].Checkpoint.After(c[j].Checkpoint)
	})
	for _, p := range c {
		names = append(names, p.Name)
		if free += p.GPUs; free >= need {
			return names, true
		}
	}
	return nil, false
}
