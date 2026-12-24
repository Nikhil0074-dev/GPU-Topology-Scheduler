package topology

import "testing"

func TestHoldAndRails(t *testing.T) {
	if _, hold := Hold(8, 16, map[string][2]int64{"b": {0, 16}}); !hold {
		t.Fatal("larger share should wait")
	}
	if _, hold := Hold(0, 16, map[string][2]int64{"b": {0, 16}}); hold {
		t.Fatal("equal shares must not block each other")
	}
	in := Inventory{Rails: []string{"0", "1"}}
	if in.MissingRail("0,1") != "" || in.MissingRail("0,2") != "2" {
		t.Fatal("rail check")
	}
}
