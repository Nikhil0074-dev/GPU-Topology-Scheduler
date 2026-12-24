package topology

import "strings"

// Hold reports whether a queue should wait: another queue with schedulable
// pending work holds a smaller share of its own quota.
func Hold(used, quota int64, waiting map[string][2]int64) (string, bool) {
	if quota <= 0 {
		return "", false
	}
	mine := float64(used) / float64(quota)
	for name, q := range waiting { // q is {used, quota}
		if q[1] > 0 && float64(q[0])/float64(q[1]) < mine {
			return name, true
		}
	}
	return "", false
}

// MissingRail returns the first required rail that is not active on the node.
func (in Inventory) MissingRail(required string) string {
	for _, want := range strings.Split(required, ",") {
		found := want == ""
		for _, r := range in.Rails {
			found = found || r == strings.TrimSpace(want)
		}
		if !found {
			return want
		}
	}
	return ""
}
