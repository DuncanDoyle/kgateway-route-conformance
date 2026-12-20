package report

import (
	"bytes"
	"runtime/debug"
	"testing"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/classify"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/corpustest"
	"go.yaml.in/yaml/v3"
)

func TestCorpusVersion(t *testing.T) {
	settings := []debug.BuildSetting{{Key: "vcs.revision", Value: "abc123"}, {Key: "vcs.modified", Value: "true"}}
	tests := []struct {
		name string
		bi   *debug.BuildInfo
		want string
	}{
		{"tagged", &debug.BuildInfo{Deps: []*debug.Module{{Path: rc.ModulePath, Version: "v0.1.0"}}}, "v0.1.0"},
		{"workspace", &debug.BuildInfo{Deps: []*debug.Module{{Path: rc.ModulePath, Version: "(devel)"}}, Settings: settings}, "devel abc123 (modified)"},
		{"missing", &debug.BuildInfo{}, "unknown"},
	}
	for _, tt := range tests {
		if got := CorpusVersion(tt.bi); got != tt.want {
			t.Errorf("%s: CorpusVersion = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestTotalsAddUp(t *testing.T) {
	var r Report
	for _, res := range []Result{Pass, Pass, Fail, UnprovableDeclared, Unstable, SetupFailed, Skipped, Skipped} {
		r.Add(Entry{Case: "c", Request: "r", Minor: "2.5", Result: res})
	}
	tot := r.Totals
	sum := tot.Passed + tot.Failed + tot.UnprovableDeclared + tot.Unstable + tot.SetupFailed + tot.Skipped
	if tot.Total != len(r.Requests) || sum != tot.Total {
		t.Errorf("totals %+v do not add up to %d entries", tot, len(r.Requests))
	}
	if tot.Passed != 2 || tot.Skipped != 2 || r.OK() {
		t.Errorf("totals %+v, OK %v", tot, r.OK())
	}
}

func TestWrite(t *testing.T) {
	c := corpustest.Case(t, "sample")
	req := corpustest.Request(t, c, "via-a")
	exp, _ := req.Expectation("2.5")
	res := classify.Result{Class: classify.ClassEcho, Status: 200, Marker: &c.Markers[0]}
	r := &Report{Header: Header{CorpusVersion: "devel abc123", Minor: "2.5", Profile: rc.DefaultProfile}}
	r.Add(Entry{Case: c.Name, Request: req.Name, Minor: "2.5", Result: Pass,
		Expected: ExpectedFrom(exp), Observed: ObservedFrom(res), Evidence: EvidenceFrom(exp.Evidence), Attempts: 3})

	var buf bytes.Buffer
	if err := Write(&buf, r); err != nil {
		t.Fatal(err)
	}
	var back Report
	if err := yaml.Unmarshal(buf.Bytes(), &back); err != nil {
		t.Fatal(err)
	}
	e := back.Requests[0]
	if back.Header.CorpusVersion != "devel abc123" || back.Totals.Passed != 1 || back.Totals.Total != 1 {
		t.Errorf("round trip: %+v", back)
	}
	if e.Expected.Route != "team-a/child" || len(e.Expected.Chain) != 2 || e.Evidence["chain"] != string(rc.EvidenceProvenByHeader) {
		t.Errorf("entry: %+v\n%s", e, buf.String())
	}
}

// The root module's profile-name guard copies ProfilePattern; keep the two equal.
func TestProfilePatternMatchesRoot(t *testing.T) {
	const root = `^[A-Za-z0-9][A-Za-z0-9_.,=-]*$` // profiles_test.go in the root module
	if ProfilePattern.String() != root {
		t.Errorf("ProfilePattern = %s; update profilePattern in the root module's profiles_test.go to match", ProfilePattern)
	}
}
