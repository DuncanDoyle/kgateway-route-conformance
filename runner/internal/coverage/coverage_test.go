package coverage

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/report"
)

func loadCorpus(t *testing.T) *rc.Corpus {
	t.Helper()
	c, err := rc.Load()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// fullReport has one passing entry per request of every case in range for 2.5,
// written and read back like a real report.
func fullReport(t *testing.T, corpus *rc.Corpus, profile string) *report.Report {
	t.Helper()
	digest, err := report.CorpusDigest(corpus, "2.5")
	if err != nil {
		t.Fatal(err)
	}
	r := &report.Report{Header: report.Header{Kgateway: "v2.5.2", Profile: profile, Minor: "2.5", CorpusDigest: digest}}
	for _, c := range corpus.Cases() {
		for _, q := range c.Requests {
			if _, ok := q.Expectation("2.5"); ok {
				r.Add(report.Entry{Case: c.Name, Request: q.Name, Minor: "2.5", Result: report.Pass})
			}
		}
	}
	var b bytes.Buffer
	if err := report.Write(&b, r); err != nil {
		t.Fatal(err)
	}
	r, err = report.Read(&b)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// without drops the entries of case c for which drop returns true.
func without(r *report.Report, c string, drop func(report.Entry) bool) {
	r.Requests = slices.DeleteFunc(r.Requests, func(e report.Entry) bool { return e.Case == c && drop(e) })
}

// TestCommittedFormat rebuilds the committed coverage.yaml from one full report
// and wants the same bytes.
func TestCommittedFormat(t *testing.T) {
	committed, err := os.ReadFile("../../../coverage.yaml")
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("not in a repository checkout")
	}
	if err != nil {
		t.Fatal(err)
	}
	corpus := loadCorpus(t)
	cov, err := Build(corpus, []*report.Report{fullReport(t, corpus, "default")}, []Cell{{"2.5", "default"}})
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := Write(&b, cov); err != nil {
		t.Fatal(err)
	}
	if b.String() != string(committed) {
		t.Errorf("rebuilt coverage differs from the committed file:\n%s", b.String())
	}
}

func TestIncompleteCasesLeftOut(t *testing.T) {
	corpus := loadCorpus(t)
	const multi = "method-header-query-counts"
	if c, _ := corpus.Case(multi); len(c.Requests) < 2 {
		t.Fatalf("%s needs several requests for this test", multi)
	}
	r := fullReport(t, corpus, "default")
	// A missing request: only the first of the case's requests ran.
	first := true
	without(r, multi, func(report.Entry) bool { d := !first; first = false; return d })
	// A failed request, and a case-level setup failure.
	for i, e := range r.Requests {
		if e.Case == "path-longest-prefix" {
			r.Requests[i].Result = report.Fail
		}
	}
	without(r, "tie-creation-time", func(report.Entry) bool { return true })
	r.Add(report.Entry{Case: "tie-creation-time", Minor: "2.5", Result: report.SetupFailed})
	// A second report repeats one request: it no longer has exactly one result.
	dup := fullReport(t, corpus, "default")
	dup.Requests = slices.DeleteFunc(dup.Requests, func(e report.Entry) bool { return e.Case != "delegation-basic" })[:1]

	cov, err := Build(corpus, []*report.Report{r, dup}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{multi, "path-longest-prefix", "tie-creation-time", "delegation-basic"} {
		if len(cov[name]) > 0 {
			t.Errorf("%s listed: %v", name, cov[name])
		}
	}
	if len(cov["path-exact-before-prefix"]) == 0 {
		t.Errorf("complete case left out")
	}
}

func TestBuildRejects(t *testing.T) {
	corpus := loadCorpus(t)
	for name, change := range map[string]func(*report.Report){
		"stale corpus": func(r *report.Report) { r.Header.CorpusDigest = "sha256:old" },
		"no digest":    func(r *report.Report) { r.Header.CorpusDigest = "" },
		"overrides":    func(r *report.Report) { r.Header.ChartOverrides = true },
		"other patch":  func(r *report.Report) { r.Header.Kgateway = "v2.5.1" },
		"no profile":   func(r *report.Report) { r.Header.Profile = "" },
		"unknown case": func(r *report.Report) { r.Add(report.Entry{Case: "gone", Request: "x", Result: report.Pass}) },
		"unknown request": func(r *report.Report) {
			r.Add(report.Entry{Case: "delegation-basic", Request: "gone", Result: report.Pass})
		},
	} {
		r := fullReport(t, corpus, "default")
		change(r)
		if _, err := Build(corpus, []*report.Report{r}, nil); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestMatrixCells(t *testing.T) {
	corpus := loadCorpus(t)
	r := fullReport(t, corpus, "default")
	for _, tt := range []struct {
		expect []Cell
		err    string
	}{
		{[]Cell{{"2.5", "default"}}, ""},
		{[]Cell{{"2.5", "default"}, {"2.5", "weighted"}}, "no report for matrix cell 2.5/weighted"},
		{[]Cell{{"2.5", "weighted"}}, "no report for matrix cell 2.5/weighted"},
	} {
		_, err := Build(corpus, []*report.Report{r}, tt.expect)
		if (err == nil) != (tt.err == "") || (err != nil && !strings.Contains(err.Error(), tt.err)) {
			t.Errorf("expect %v: error %v, want %q", tt.expect, err, tt.err)
		}
	}
	if _, err := ParseCell("2.5"); err == nil {
		t.Error("ParseCell accepted a cell without a profile")
	}
}

func TestOrderAndEmpty(t *testing.T) {
	vs := []Verification{{"v2.5.10", "default"}, {"v2.5.2", "weighted"}, {"v2.5.2", "default"}}
	slices.SortFunc(vs, compare)
	want := []Verification{{"v2.5.2", "default"}, {"v2.5.2", "weighted"}, {"v2.5.10", "default"}}
	if !slices.Equal(vs, want) {
		t.Errorf("order %v", vs)
	}
	var b bytes.Buffer
	if err := Write(&b, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(b.String(), "\ncases: {}\n") {
		t.Errorf("got %q", b.String())
	}
}
