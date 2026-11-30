package corpustest

import "testing"

func TestSampleLoads(t *testing.T) {
	c := Case(t, "sample")
	if len(c.Markers) != 3 || len(c.NonForwarding) != 1 || len(c.Requests) != 6 {
		t.Errorf("markers %d, nonForwarding %d, requests %d", len(c.Markers), len(c.NonForwarding), len(c.Requests))
	}
}
