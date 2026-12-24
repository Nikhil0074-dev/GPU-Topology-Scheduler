package advisor

import (
	"testing"
	"time"
)

func TestVictims(t *testing.T) {
	now := time.Now()
	p := Running{Name: "a", Priority: 1, GPUs: 8, Started: now.Add(-time.Hour), Checkpoint: now.Add(-time.Minute)}
	if v, ok := Victims(now, 10, 8, 0, []Running{p}); !ok || len(v) != 1 {
		t.Fatal("expected one victim")
	}
	p.Checkpoint = time.Time{}
	if _, ok := Victims(now, 10, 8, 0, []Running{p}); ok {
		t.Fatal("uncheckpointed pod selected")
	}
}
