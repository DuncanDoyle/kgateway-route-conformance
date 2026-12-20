package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/kind"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/report"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/versions"
)

// fakeAdmission rejects every object of the named case and records the cases it saw.
type fakeAdmission struct {
	reject string
	seen   []string
	closed bool
}

func (f *fakeAdmission) Admit(_ context.Context, c *rc.Case) []error {
	f.seen = append(f.seen, c.Name)
	if c.Name == f.reject {
		return []error{errors.New("routes.yaml: apply HTTPRoute infra/x: denied")}
	}
	return nil
}

func (f *fakeAdmission) Close(context.Context) error { f.closed = true; return nil }

func withFakeAdmission(t *testing.T, f *fakeAdmission) {
	old := newAdmissionCluster
	newAdmissionCluster = func(context.Context, string, string, io.Writer, bool, versions.Pins, versions.Chart) (admissionCluster, error) {
		return f, nil
	}
	t.Cleanup(func() { newAdmissionCluster = old })
}

func TestAdmission(t *testing.T) {
	f := &fakeAdmission{reject: "delegation-basic"}
	withFakeAdmission(t, f)
	var out, errOut bytes.Buffer
	code := realMain(context.Background(), []string{"admission", "-minor", "2.5"}, &out, &errOut)
	if code != 1 || !f.closed {
		t.Fatalf("exit %d, closed %v: %s %s", code, f.closed, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "FAIL delegation-basic\n     routes.yaml: apply HTTPRoute infra/x: denied") {
		t.Errorf("rejection not named:\n%s", out.String())
	}
	corpus, err := rc.Load()
	if err != nil {
		t.Fatal(err)
	}
	inRange := 0
	for _, c := range corpus.Cases() {
		if c.AppliesTo("2.5") {
			inRange++
		}
	}
	if len(f.seen) != inRange || inRange == 0 {
		t.Errorf("checked %d cases, %d in range", len(f.seen), inRange)
	}
}

func TestAdmissionSelection(t *testing.T) {
	f := &fakeAdmission{}
	withFakeAdmission(t, f)
	var out, errOut bytes.Buffer
	if code := realMain(context.Background(), []string{"admission", "-minor", "2.5", "-case", "no-such-case"}, &out, &errOut); code != 2 {
		t.Errorf("unknown case: exit %d", code)
	}
	if code := realMain(context.Background(), []string{"admission", "-minor", "2.5", "-case", "path-longest-prefix"}, &out, &errOut); code != 0 {
		t.Errorf("exit %d: %s", code, errOut.String())
	}
	if len(f.seen) != 1 || f.seen[0] != "path-longest-prefix" {
		t.Errorf("checked %v", f.seen)
	}
	for _, args := range [][]string{{"admission"}, {"admission", "-minor", "2.5", "extra"}} {
		if code := realMain(context.Background(), args, &out, &errOut); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}

func writeTestReport(t *testing.T, path string, r *report.Report) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := report.Write(&b, r); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCoverage(t *testing.T) {
	dir := t.TempDir()
	corpus, err := rc.Load()
	if err != nil {
		t.Fatal(err)
	}
	digest, err := report.CorpusDigest(corpus, "2.5")
	if err != nil {
		t.Fatal(err)
	}
	// Every expected request of the cell has a result; one case has a setup failure.
	r := &report.Report{Header: report.Header{Kgateway: "v2.5.3", Profile: "default", Minor: "2.5", CorpusDigest: digest, Shards: 1}}
	for _, c := range corpus.Cases() {
		if c.Profile != "default" || !c.AppliesTo("2.5") {
			continue
		}
		for _, q := range c.Requests {
			if _, ok := q.Expectation("2.5"); !ok {
				continue
			}
			res := report.Pass
			if c.Name == "path-exact-before-prefix" {
				res = report.SetupFailed
			}
			r.Add(report.Entry{Case: c.Name, Request: q.Name, Minor: "2.5", Result: res})
		}
	}
	// download-artifact puts each artifact in its own directory.
	writeTestReport(t, filepath.Join(dir, "report-2.5-default", "report.yaml"), r)
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("not a report"), 0o644); err != nil {
		t.Fatal(err)
	}
	outFile := filepath.Join(t.TempDir(), "coverage.yaml")
	var out, errOut bytes.Buffer
	// Without -expect nothing checks the matrix, so the command refuses to run.
	if code := realMain(context.Background(), []string{"coverage", "-reports", dir, "-out", outFile}, &out, &errOut); code != 2 {
		t.Errorf("no -expect: exit %d", code)
	}
	if code := realMain(context.Background(), []string{"coverage", "-reports", dir, "-expect", "2.5/weighted", "-out", outFile}, &out, &errOut); code != 1 {
		t.Errorf("missing matrix cell: exit %d", code)
	}
	if code := realMain(context.Background(), []string{"coverage", "-reports", dir, "-expect", "2.5/default", "-out", outFile}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	got, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "\n  path-longest-prefix:\n    - {patch: v2.5.3, profile: default}\n") ||
		strings.Contains(string(got), "path-exact-before-prefix") {
		t.Errorf("got\n%s", got)
	}
	// The same report does not pass as shard 0 of a two-shard cell.
	if code := realMain(context.Background(), []string{"coverage", "-reports", dir, "-expect", "2.5/default/2", "-out", outFile}, &out, &errOut); code != 1 {
		t.Errorf("wrong shards: exit %d", code)
	}
}

func TestCoverageErrors(t *testing.T) {
	bad := t.TempDir()
	if err := os.WriteFile(filepath.Join(bad, "r.yaml"), []byte("header: {}\nunknown: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"coverage"},
		{"coverage", "-reports", t.TempDir(), "-expect", "2.5/default"}, // no reports
		{"coverage", "-reports", bad, "-expect", "2.5/default"},         // not a report
	} {
		var out, errOut bytes.Buffer
		if code := realMain(context.Background(), args, &out, &errOut); code == 0 {
			t.Errorf("%v: exit 0", args)
		}
	}
}

// rejectService is a kind.AdmitClient that rejects one Service on its dry run.
type rejectService struct{ ns, name string }

func (rejectService) Apply(context.Context, *unstructured.Unstructured) error { return nil }

func (r rejectService) DryRunApply(_ context.Context, u *unstructured.Unstructured) error {
	if u.GetKind() == "Service" && u.GetNamespace() == r.ns && u.GetName() == r.name {
		return errors.New("is invalid")
	}
	return nil
}

// kindAdmission runs the real kind.Admit over a fake API.
type kindAdmission struct{ api kind.AdmitClient }

func (k kindAdmission) Admit(ctx context.Context, c *rc.Case) []error {
	return kind.Admit(ctx, k.api, c)
}
func (kindAdmission) Close(context.Context) error { return nil }

func TestAdmissionRejectsMarker(t *testing.T) {
	old := newAdmissionCluster
	newAdmissionCluster = func(context.Context, string, string, io.Writer, bool, versions.Pins, versions.Chart) (admissionCluster, error) {
		return kindAdmission{rejectService{"infra", "a-short-r0"}}, nil
	}
	t.Cleanup(func() { newAdmissionCluster = old })
	var out, errOut bytes.Buffer
	code := realMain(context.Background(), []string{"admission", "-minor", "2.5", "-case", "path-longest-prefix"}, &out, &errOut)
	if code != 1 || !strings.Contains(out.String(), "FAIL path-longest-prefix\n     derived marker: Service infra/a-short-r0: is invalid") {
		t.Errorf("exit %d:\n%s", code, out.String())
	}
}
