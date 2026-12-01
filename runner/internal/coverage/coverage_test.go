package coverage

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/report"
)

func rep(patch, profile string, entries ...report.Entry) *report.Report {
	r := &report.Report{Header: report.Header{Kgateway: patch, Profile: profile, Minor: "2.5"}}
	for _, e := range entries {
		r.Add(e)
	}
	return r
}

func entry(c string, res report.Result) report.Entry {
	return report.Entry{Case: c, Request: "r", Minor: "2.5", Result: res}
}

func TestBuild(t *testing.T) {
	cov, err := Build([]*report.Report{
		rep("v2.5.2", "default",
			entry("all-pass", report.Pass), entry("all-pass", report.UnprovableDeclared),
			entry("one-fail", report.Pass), entry("one-fail", report.Fail),
			entry("setup", report.SetupFailed),
			entry("skipped", report.Skipped),
			entry("rerun", report.Pass),
		),
		// A second report of the same patch and profile: one failure removes the case.
		rep("v2.5.2", "default", entry("rerun", report.Unstable)),
		rep("v2.5.10", "default", entry("all-pass", report.Pass)),
		rep("v2.5.2", "weighted", entry("all-pass", report.Pass)),
	})
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := Write(&b, cov); err != nil {
		t.Fatal(err)
	}
	want := header + `cases:
  all-pass:
    - {patch: v2.5.2, profile: default}
    - {patch: v2.5.2, profile: weighted}
    - {patch: v2.5.10, profile: default}
`
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}

func TestBuildRejects(t *testing.T) {
	over := rep("v2.5.2", "default")
	over.Header.ChartOverrides = true
	for name, r := range map[string]*report.Report{
		"overrides":  over,
		"no patch":   rep("2.5", "default"),
		"no profile": rep("v2.5.2", ""),
	} {
		if _, err := Build([]*report.Report{r}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestWriteEmpty(t *testing.T) {
	var b bytes.Buffer
	if err := Write(&b, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(b.String(), "\ncases: {}\n") {
		t.Errorf("got %q", b.String())
	}
}

// TestCommittedFormat rebuilds the committed coverage.yaml from passing entries
// for the cases it lists, through a report written and read back, and wants the same bytes.
func TestCommittedFormat(t *testing.T) {
	committed, err := os.ReadFile("../../../coverage.yaml")
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("not in a repository checkout")
	}
	if err != nil {
		t.Fatal(err)
	}
	corpus, err := rc.Load()
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[Verification]*report.Report{}
	var reports []*report.Report
	for _, c := range corpus.Cases() {
		for _, v := range corpus.Coverage(c.Name) {
			k := Verification{v.Patch, v.Profile}
			if byKey[k] == nil {
				byKey[k] = rep(v.Patch, v.Profile)
				reports = append(reports, byKey[k])
			}
			for _, r := range c.Requests {
				byKey[k].Add(report.Entry{Case: c.Name, Request: r.Name, Minor: "2.5", Result: report.Pass})
			}
		}
	}
	for i, r := range reports {
		var b bytes.Buffer
		if err := report.Write(&b, r); err != nil {
			t.Fatal(err)
		}
		if reports[i], err = report.Read(&b); err != nil {
			t.Fatal(err)
		}
	}
	cov, err := Build(reports)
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
