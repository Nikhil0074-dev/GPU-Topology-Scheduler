package topology

import (
	"testing"
	"time"
)

func inv(temp float64) Inventory {
	return Inventory{Updated: time.Now(), GPUs: []GPU{
		{Model: "H100", TempC: temp, LimitC: 83, Healthy: true, NVLink: true, Peers: []int{1}},
		{Model: "H100", TempC: temp, LimitC: 83, Healthy: true, NVLink: true, Peers: []int{0}},
	}}
}

func TestCheck(t *testing.T) {
	r := Requirements{Count: 2, Model: "H100", MinHeadroom: MinHeadroom}
	if err := inv(62).Check(time.Now(), r); err != nil {
		t.Fatal(err)
	}
	if inv(81).Check(time.Now(), r) == nil {
		t.Fatal("hot node accepted")
	}
	r.Model = "A100"
	if inv(62).Check(time.Now(), r) == nil {
		t.Fatal("wrong model accepted")
	}
}

func TestScore(t *testing.T) {
	if inv(62).Score(2, 2, -1).Total <= inv(62).Score(1, 2, -1).Total {
		t.Fatal("fuller node should score higher")
	}
	if got := inv(62).Score(1, 2, -1).NVLink; got != 100 {
		t.Fatalf("NVLink score %d", got)
	}
}

func TestLocality(t *testing.T) {
	if inv(62).Score(1, 2, 100).Total <= inv(62).Score(1, 2, 0).Total {
		t.Fatal("same leaf should score higher")
	}
}

func TestStaleTelemetryRejected(t *testing.T) {
	if inv(62).Check(time.Now().Add(time.Minute), Requirements{}) == nil {
		t.Fatal("stale data accepted")
	}
}

func TestCustomWeights(t *testing.T) {
	w := &Weights{Packing: 1}
	if got := inv(62).ScoreWith(w, 1, 2, -1).Total; got != 50 {
		t.Fatalf("packing-only score %d", got)
	}
	if (Weights{Locality: 1}).Valid() || (Weights{NVLink: -1, Thermal: 2}).Valid() {
		t.Fatal("invalid weights accepted")
	}
}

func TestSpineDistance(t *testing.T) {
	s := LeafScores(map[string]int{"a": 1}, map[string]int64{"a": 8, "b": 8, "c": 8},
		map[string]string{"a": "s1", "b": "s1", "c": "s2"})
	if s["a"] != 100 || s["b"] != 50 || s["c"] != 0 {
		t.Fatal(s)
	}
}
