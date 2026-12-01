package report

import (
	"testing"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
)

func TestCorpusDigest(t *testing.T) {
	c, err := rc.Load()
	if err != nil {
		t.Fatal(err)
	}
	a, _ := CorpusDigest(c, "2.5")
	b, _ := CorpusDigest(c, "2.5")
	// same-port-wildcard-listener applies from 2.4, so 2.3 has other expectations.
	other, _ := CorpusDigest(c, "2.3")
	if a == "" || a != b || a == other {
		t.Errorf("digests %q %q %q", a, b, other)
	}
}
