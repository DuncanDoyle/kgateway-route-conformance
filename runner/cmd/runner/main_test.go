package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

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
	}
	for _, tt := range tests {
		var out, errOut bytes.Buffer
		if code := realMain(context.Background(), tt.args, &out, &errOut); code != tt.code {
			t.Errorf("%v: exit %d, want %d (%s)", tt.args, code, tt.code, errOut.String())
		}
	}
}

func TestRunWithoutClusterSupport(t *testing.T) {
	// The embedded corpus may have no cases yet; the run still writes a report.
	var out, errOut bytes.Buffer
	code := realMain(context.Background(), []string{"run", "-minor", "2.5"}, &out, &errOut)
	if !strings.Contains(out.String(), "totals:") {
		t.Errorf("exit %d, no report: %s %s", code, out.String(), errOut.String())
	}
}

func TestChartOverrides(t *testing.T) {
	pins, err := versions.For("2.5")
	if err != nil {
		t.Fatal(err)
	}
	c, err := chartOverrides(pins.Charts, "", "oci://example.test/charts/kgateway@v2.5.2-build.1")
	if err != nil {
		t.Fatal(err)
	}
	if c.Kgateway.Ref != "oci://example.test/charts/kgateway" || c.Kgateway.Version != "v2.5.2-build.1" || c.CRDs != pins.Charts.CRDs {
		t.Errorf("charts %+v", c)
	}
	if c, _ := chartOverrides(pins.Charts, "", ""); c != nil {
		t.Errorf("no overrides gave %+v", c)
	}
}
