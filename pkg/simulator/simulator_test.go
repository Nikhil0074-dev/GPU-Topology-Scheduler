package simulator

import (
	"testing"
	"time"

	"gpu-topology-scheduler/pkg/discovery"
	"gpu-topology-scheduler/pkg/topology"
)

func TestGangIsAllOrNothing(t *testing.T) {
	n := []Node{{Name: "a", Inventory: topology.Inventory{Updated: time.Now(), GPUs: discovery.Mock("a", 60)}}}
	r := Run(n, []Job{{"big", 2, 8, 0, nil}, {"small", 1, 8, 0, nil}})
	if len(r[0].Nodes) != 0 || len(r[1].Nodes) != 1 {
		t.Fatalf("unexpected result %+v", r)
	}
}
