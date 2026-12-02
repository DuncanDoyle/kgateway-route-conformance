package report

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
)

// CorpusDigest returns a SHA-256 over every case of c with the effective
// expectations for minor. Coverage accepts a report only when its digest
// equals the corpus being certified; a version string cannot show
// uncommitted edits in a source build.
func CorpusDigest(c *rc.Corpus, minor string) (string, error) {
	type request struct {
		*rc.Request
		Expect *rc.Expectation `json:",omitempty"`
	}
	type entry struct {
		*rc.Case
		Requests []request
	}
	var all []entry
	for _, cs := range c.Cases() {
		e := entry{Case: cs}
		for _, r := range cs.Requests {
			q := request{Request: r}
			if x, ok := r.Expectation(minor); ok {
				q.Expect = &x
			}
			e.Requests = append(e.Requests, q)
		}
		all = append(all, e)
	}
	data, err := json.Marshal(all)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}
