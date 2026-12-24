package simulator

import (
	"testing"
	"time"

	"gpu-topology-scheduler/pkg/discovery"
	"gpu-topology-scheduler/pkg/topology"
)

func TestInjectAndFragmentation(t *testing.T) {
	n := []Node{{Name: "a", Inventory: topology.Inventory{Updated: time.Now(), GPUs: discovery.Mock("a", 60)}}}
	hot := Inject(n, []string{"a"}, nil)
	if len(Run(hot, []Job{{"j", 1, 1, 0, nil}})[0].Nodes) != 0 {
		t.Fatal("hot node used")
	}
	if n[0].Inventory.GPUs[0].TempC != 60 {
		t.Fatal("original changed")
	}
	if Fragmentation(n) != 0 {
		t.Fatal("empty node is not fragmented")
	}
}

func TestCapacityAndThreshold(t *testing.T) {
	n := []Node{{Name: "a", Inventory: topology.Inventory{Updated: time.Now(), GPUs: discovery.Mock("a", 60)}}}
	if got := Capacity(n, Job{"j", 1, 2, 0, nil}); got != 4 {
		t.Fatalf("capacity %d", got)
	}
	if got := Capacity(n, Job{"j", 1, 2, 30, nil}); got != 0 {
		t.Fatalf("strict threshold capacity %d", got)
	}
}
