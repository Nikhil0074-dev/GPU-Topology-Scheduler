package history

import (
	"path/filepath"
	"testing"
)

func TestSurvivesReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.jsonl")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.Add(Record{ID: "1", Pod: "a"}); err != nil {
			t.Fatal(err)
		}
	}
	again, err := Open(path)
	if err != nil || len(again.List()) != 1 {
		t.Fatal("record lost or duplicated", err)
	}
}
