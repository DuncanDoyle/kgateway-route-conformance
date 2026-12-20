package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/run"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/versions"
)

func TestVersion(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := realMain(context.Background(), []string{"version"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if !strings.HasPrefix(out.String(), "runner ") || !strings.Contains(out.String(), "\ncorpus ") {
		t.Errorf("output %q", out.String())
	}
}

func TestRunUsage(t *testing.T) {
	tests := []struct {
		args []string
		code int
	}{
		{nil, 2},
		{[]string{"nope"}, 2},
		{[]string{"run"}, 2},
		{[]string{"run", "-minor", "9.9"}, 1},
		{[]string{"run", "-minor", "2.5", "-chart-crds", "no-version"}, 2},
		{[]string{"run", "-minor", "2.5", "-profile", "my profile"}, 2},
		{[]string{"run", "-minor", "2.5", "-shards", "0"}, 2},
		{[]string{"run", "-minor", "2.5", "-shard", "2", "-shards", "2"}, 2},
		{[]string{"run", "-minor", "2.5", "-shard", "-1"}, 2},
	}
	for _, tt := range tests {
		var out, errOut bytes.Buffer
		if code := realMain(context.Background(), tt.args, &out, &errOut); code != tt.code {
			t.Errorf("%v: exit %d, want %d (%s)", tt.args, code, tt.code, errOut.String())
		}
	}
}

// failingInstaller stands in for kind: it never creates a cluster.
type failingInstaller struct{ calls *int }

func (f failingInstaller) Install(context.Context, run.ClusterConfig) (run.Cluster, error) {
	*f.calls++
	return nil, errors.New("no clusters in unit tests")
}

func TestRunWritesReport(t *testing.T) {
	// Whether or not the embedded corpus has cases, the run writes a report and
	// never reaches kind: any case to run fails at the fake install.
	calls := 0
	old := newInstaller
	newInstaller = func(string, string, io.Writer, bool) run.Installer { return failingInstaller{&calls} }
	defer func() { newInstaller = old }()
	var out, errOut bytes.Buffer
	code := realMain(context.Background(), []string{"run", "-minor", "2.5", "-diagnostics", ""}, &out, &errOut)
	if !strings.Contains(out.String(), "totals:") {
		t.Fatalf("exit %d, no report: %s %s", code, out.String(), errOut.String())
	}
	if calls > 0 && (code != 1 || !strings.Contains(out.String(), "no clusters in unit tests")) {
		t.Errorf("install called, exit %d: %s", code, out.String())
	}
	if calls == 0 && code != 0 {
		t.Errorf("nothing to run, exit %d: %s", code, errOut.String())
	}
}

func TestChartOverrides(t *testing.T) {
	pins, err := versions.For("2.5")
	if err != nil {
		t.Fatal(err)
	}
	c, err := chartOverrides(pins.Charts, "", "oci://example.test/charts/kgateway@v2.5.3-build.1")
	if err != nil {
		t.Fatal(err)
	}
	if c.Kgateway.Ref != "oci://example.test/charts/kgateway" || c.Kgateway.Version != "v2.5.3-build.1" || c.CRDs != pins.Charts.CRDs {
		t.Errorf("charts %+v", c)
	}
	if c, _ := chartOverrides(pins.Charts, "", ""); c != nil {
		t.Errorf("no overrides gave %+v", c)
	}
}

func TestUsageShowsExpect(t *testing.T) {
	var out, errOut bytes.Buffer
	realMain(context.Background(), nil, &out, &errOut)
	if !strings.Contains(errOut.String(), "runner coverage -reports <dir> -expect <minor>/<profile>[/<shards>]") {
		t.Errorf("usage %q", errOut.String())
	}
}
