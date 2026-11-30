// Package corpustest loads a small corpus for the runner's tests through the
// root module's loader.
package corpustest

import (
	"embed"
	"io/fs"
	"testing"

	routeconformance "github.com/DuncanDoyle/kgateway-route-conformance"
)

//go:embed corpus
var corpus embed.FS

// Corpus loads the test corpus.
func Corpus(t testing.TB) *routeconformance.Corpus {
	t.Helper()
	sub, err := fs.Sub(corpus, "corpus")
	if err != nil {
		t.Fatal(err)
	}
	c, err := routeconformance.LoadFS(sub)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// Case loads the test corpus and returns the named case.
func Case(t testing.TB, name string) *routeconformance.Case {
	t.Helper()
	cs, ok := Corpus(t).Case(name)
	if !ok {
		t.Fatalf("test corpus has no case %q", name)
	}
	return cs
}

// Request returns the named request of cs.
func Request(t testing.TB, cs *routeconformance.Case, name string) *routeconformance.Request {
	t.Helper()
	for _, r := range cs.Requests {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("case %q has no request %q", cs.Name, name)
	return nil
}
