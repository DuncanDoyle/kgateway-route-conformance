package coverage

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/matrix"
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

var (
	cell25  = matrix.Cell{Minor: "2.5", Profile: "default", Shards: 1}
	cell25x = matrix.Cell{Minor: "2.5", Profile: "default", Shards: 3}
)

// pass gives every request a pass.
func pass(string, string) report.Result { return report.Pass }

// shardReports writes one report per shard of cell, with result(case, request)
// for every expected request, written and read back like a real report.
func shardReports(t *testing.T, corpus *rc.Corpus, cell matrix.Cell, result func(kase, request string) report.Result) []*report.Report {
	t.Helper()
	digest, err := report.CorpusDigest(corpus, cell.Minor)
	if err != nil {
		t.Fatal(err)
	}
	patch := map[string]string{"2.3": "v2.3.11", "2.4": "v2.4.9", "2.5": "v2.5.3"}[cell.Minor]
	var out []*report.Report
	for i := range cell.Shards {
		r := &report.Report{Header: report.Header{Kgateway: patch, Profile: cell.Profile, Minor: cell.Minor,
			CorpusDigest: digest, Shard: i, Shards: cell.Shards}}
		for _, c := range corpus.Cases() {
			if matrix.ShardOf(c.Name, cell.Shards) != i || c.Profile != cell.Profile || !c.AppliesTo(cell.Minor) {
				continue
			}
			for _, q := range c.Requests {
				if _, ok := q.Expectation(cell.Minor); ok {
					r.Add(report.Entry{Case: c.Name, Request: q.Name, Minor: cell.Minor, Result: result(c.Name, q.Name)})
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
		out = append(out, r)
	}
	return out
}

// TestCommittedFormat rebuilds the committed coverage.yaml over the committed
// matrix, from reports where a request passes exactly when coverage.yaml lists
// its case for the cell, and wants the same bytes.
func TestCommittedFormat(t *testing.T) {
	committed, err := os.ReadFile("../../../coverage.yaml")
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("not in a repository checkout")
	}
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../../.github/runner-matrix.json")
	if err != nil {
		t.Fatal(err)
	}
	cells, err := matrix.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	corpus := loadCorpus(t)
	var reports []*report.Report
	for _, c := range cells {
		pin, _ := rc.PinnedPatch(c.Minor)
		reports = append(reports, shardReports(t, corpus, c, func(kase, _ string) report.Result {
			if slices.Contains(corpus.Coverage(kase), rc.Verification{Patch: pin, Profile: c.Profile}) {
				return report.Pass
			}
			return report.Fail
		})...)
	}
	cov, err := Build(corpus, reports, cells)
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

// A case with a failed request is left out; the others of its shard are listed.
// Two failed shards in one cell are not an error.
func TestFailedRequestsLeftOut(t *testing.T) {
	corpus := loadCorpus(t)
	failed := map[string]bool{"method-header-query-counts": true, "tie-creation-time": true} // shards 0 and 1 of 3
	reports := shardReports(t, corpus, cell25x, func(kase, _ string) report.Result {
		if failed[kase] {
			return report.Fail
		}
		return report.Pass
	})
	// One request of a third case is unstable.
	r := reports[matrix.ShardOf("path-longest-prefix", 3)]
	r.Requests[slices.IndexFunc(r.Requests, func(e report.Entry) bool { return e.Case == "path-longest-prefix" })].Result = report.Unstable
	cov, err := Build(corpus, reports, []matrix.Cell{cell25x})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"method-header-query-counts", "tie-creation-time", "path-longest-prefix"} {
		if len(cov[name]) > 0 {
			t.Errorf("%s listed: %v", name, cov[name])
		}
	}
	if want := []Verification{{"v2.5.3", "default"}}; !slices.Equal(cov["path-exact-before-prefix"], want) {
		t.Errorf("path-exact-before-prefix: %v, want %v", cov["path-exact-before-prefix"], want)
	}
	if len(cov) != 11 { // 14 cases on 2.5, 3 left out
		t.Errorf("%d cases listed, want 11", len(cov))
	}
}

func TestBuildRejects(t *testing.T) {
	corpus := loadCorpus(t)
	// entry finds the first entry of case kase in reports.
	entry := func(rs []*report.Report, kase string) (*report.Report, int) {
		for _, r := range rs {
			for i, e := range r.Requests {
				if e.Case == kase {
					return r, i
				}
			}
		}
		t.Fatalf("no entry for %s", kase)
		return nil, 0
	}
	for _, tt := range []struct {
		name   string
		change func([]*report.Report) []*report.Report
		want   string
	}{
		{"stale corpus", func(rs []*report.Report) []*report.Report { rs[0].Header.CorpusDigest = "sha256:old"; return rs }, "ran another corpus"},
		{"no digest", func(rs []*report.Report) []*report.Report { rs[0].Header.CorpusDigest = ""; return rs }, "ran another corpus"},
		{"overrides", func(rs []*report.Report) []*report.Report { rs[0].Header.ChartOverrides = true; return rs }, "chart overrides"},
		{"other patch", func(rs []*report.Report) []*report.Report { rs[0].Header.Kgateway = "v2.5.2"; return rs }, "but v2.5.3 is pinned"},
		{"no profile", func(rs []*report.Report) []*report.Report { rs[0].Header.Profile = ""; return rs }, "want a patch"},
		{"not a matrix cell", func(rs []*report.Report) []*report.Report { rs[0].Header.Profile = "weighted"; return rs }, "2.5/weighted is not a matrix cell"},
		{"wrong shards", func(rs []*report.Report) []*report.Report {
			for _, r := range rs {
				r.Header.Shards = 2
			}
			return rs
		}, "cell 2.5/default has 3 shards in the matrix, the report says 2"},
		{"shard out of range", func(rs []*report.Report) []*report.Report { rs[2].Header.Shard = 3; return rs }, "shard 3 of 3"},
		{"missing shard", func(rs []*report.Report) []*report.Report { return rs[:2] }, "no report for shard 2 of 3 of cell 2.5/default"},
		{"two reports for a shard", func(rs []*report.Report) []*report.Report { return append(rs, rs[1]) }, "a second report for shard 1 of 3"},
		{"misplaced case", func(rs []*report.Report) []*report.Report {
			// tie-creation-time is in shard 1; move its entries to shard 0.
			for i := 0; i < len(rs[1].Requests); {
				if e := rs[1].Requests[i]; e.Case == "tie-creation-time" {
					rs[0].Requests = append(rs[0].Requests, e)
					rs[1].Requests = slices.Delete(rs[1].Requests, i, i+1)
					continue
				}
				i++
			}
			return rs
		}, "case tie-creation-time belongs in shard 1 of 3, not 0"},
		{"missing result", func(rs []*report.Report) []*report.Report {
			r, i := entry(rs, "delegation-basic")
			r.Requests = slices.Delete(r.Requests, i, i+1)
			return rs
		}, "no result for case delegation-basic"},
		{"duplicate result", func(rs []*report.Report) []*report.Report {
			r, i := entry(rs, "delegation-basic")
			r.Add(r.Requests[i])
			return rs
		}, "two results for case delegation-basic"},
		{"unknown request", func(rs []*report.Report) []*report.Report {
			r, i := entry(rs, "path-longest-prefix")
			e := r.Requests[i]
			e.Request = "never-run"
			r.Add(e)
			return rs
		}, `case path-longest-prefix has no request "never-run"`},
		{"unknown case", func(rs []*report.Report) []*report.Report {
			// "gone" hashes to some shard; put it where it belongs so the name check fails.
			rs[matrix.ShardOf("gone", 3)].Add(report.Entry{Case: "gone", Request: "x", Result: report.Pass})
			return rs
		}, "case gone is not in the corpus"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rs := tt.change(shardReports(t, corpus, cell25x, pass))
			_, err := Build(corpus, rs, []matrix.Cell{cell25x})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %v, want %q", err, tt.want)
			}
		})
	}
}

// A result for a case that is out of range on the cell's minor is rejected
// unless it is a skip, which is what the runner writes for such a case.
func TestUnexpectedResult(t *testing.T) {
	corpus := loadCorpus(t)
	const outOfRange = "same-port-wildcard-listener" // min 2.4
	cell23 := matrix.Cell{Minor: "2.3", Profile: "default", Shards: 1}
	c, _ := corpus.Case(outOfRange)
	for _, tt := range []struct {
		result report.Result
		ok     bool
	}{{report.Skipped, true}, {report.Pass, false}} {
		rs := shardReports(t, corpus, cell23, pass)
		rs[0].Add(report.Entry{Case: outOfRange, Request: c.Requests[0].Name, Minor: "2.3", Result: tt.result})
		_, err := Build(corpus, rs, []matrix.Cell{cell23})
		if (err == nil) != tt.ok || (err != nil && !strings.Contains(err.Error(), "cell 2.3/default: unexpected result pass for case same-port-wildcard-listener")) {
			t.Errorf("%s: error %v", tt.result, err)
		}
	}
}

func TestMatrixCells(t *testing.T) {
	corpus := loadCorpus(t)
	rs := shardReports(t, corpus, cell25, pass)
	weighted := matrix.Cell{Minor: "2.5", Profile: "weighted", Shards: 1}
	for _, tt := range []struct {
		cells []matrix.Cell
		err   string
	}{
		{[]matrix.Cell{cell25}, ""},
		{nil, "no matrix cells"},
		{[]matrix.Cell{cell25, cell25}, "matrix cell 2.5/default given twice"},
		{[]matrix.Cell{cell25, weighted}, "no report for shard 0 of 1 of cell 2.5/weighted"},
		{[]matrix.Cell{weighted}, "2.5/default is not a matrix cell"},
	} {
		_, err := Build(corpus, rs, tt.cells)
		if (err == nil) != (tt.err == "") || (err != nil && !strings.Contains(err.Error(), tt.err)) {
			t.Errorf("cells %v: error %v, want %q", tt.cells, err, tt.err)
		}
	}
}

func TestOrderAndEmpty(t *testing.T) {
	vs := []Verification{{"v2.5.10", "default"}, {"v2.5.3", "weighted"}, {"v2.5.3", "default"}}
	slices.SortFunc(vs, compare)
	want := []Verification{{"v2.5.3", "default"}, {"v2.5.3", "weighted"}, {"v2.5.10", "default"}}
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

// skipCorpus has one case the loader reads and one it skips as needing a newer
// loader. Both are in shard 0 of 2, so shard 1 is empty.
var skipCorpus = fstest.MapFS{
	"cases/known/case.yaml": {Data: []byte(`schemaVersion: v1alpha1
name: known
description: A case this loader reads.
kgateway: {min: "2.5"}
resources: [gateway.yaml]
requests:
  - name: miss
    request: {port: 8080, host: example.com, path: /x}
    expect: {outcome: no-match}
`)},
	"cases/known/gateway.yaml": {Data: []byte(gateway)},
	"cases/newer/case.yaml": {Data: []byte(`schemaVersion: v1alpha1
name: newer
description: Uses a controller setting a newer loader knows.
kgateway: {min: "2.5"}
settings: {KGW_SOMETHING_NEW: "true"}
resources: [gateway.yaml]
requests:
  - name: miss
    request: {port: 8080, host: example.com, path: /x}
    expect: {outcome: no-match}
`)},
	"cases/newer/gateway.yaml": {Data: []byte(gateway)},
}

const gateway = `apiVersion: gateway.networking.k8s.io/v1
kind: Gateway
metadata: {name: gw, namespace: infra}
spec:
  gatewayClassName: kgateway
  listeners: [{name: http, port: 8080, protocol: HTTP}]
`

func TestLoaderSkippedCaseAndEmptyShard(t *testing.T) {
	corpus, err := rc.LoadFS(skipCorpus)
	if err != nil {
		t.Fatal(err)
	}
	if len(corpus.Skipped()) != 1 || corpus.Skipped()[0].Case != "newer" {
		t.Fatalf("fixture: skipped %v", corpus.Skipped())
	}
	digest, err := report.CorpusDigest(corpus, "2.5")
	if err != nil {
		t.Fatal(err)
	}
	cell := matrix.Cell{Minor: "2.5", Profile: "default", Shards: 2}
	mk := func(newer report.Entry) []*report.Report {
		h := report.Header{Kgateway: "v2.5.3", Profile: "default", Minor: "2.5", CorpusDigest: digest, Shards: 2}
		r := &report.Report{Header: h}
		r.Add(report.Entry{Case: "known", Request: "miss", Minor: "2.5", Result: report.Pass})
		r.Add(newer)
		h.Shard = 1
		return []*report.Report{r, {Header: h}} // shard 1 has no cases: an empty report
	}
	// The engine's case-level skip is accepted, and the skipped case is left out.
	cov, err := Build(corpus, mk(report.Entry{Case: "newer", Minor: "2.5", Result: report.Skipped}), []matrix.Cell{cell})
	if err != nil {
		t.Fatal(err)
	}
	if len(cov["known"]) != 1 || len(cov["newer"]) != 0 {
		t.Errorf("coverage %v", cov)
	}
	// A skipped case cannot have run, and a case nobody knows is still an error.
	// The first two entries each break one guard: request-level, and not skipped.
	for _, e := range []report.Entry{
		{Case: "newer", Request: "miss", Minor: "2.5", Result: report.Skipped},
		{Case: "newer", Minor: "2.5", Result: report.SetupFailed},
		{Case: "newer", Request: "miss", Minor: "2.5", Result: report.Pass},
		{Case: "gone", Minor: "2.5", Result: report.Skipped},
	} {
		if _, err := Build(corpus, mk(e), []matrix.Cell{cell}); err == nil {
			t.Errorf("entry %+v: no error", e)
		}
	}
}
