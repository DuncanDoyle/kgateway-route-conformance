package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/kind"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/versions"
)

// admissionCluster is a cluster with only the CRDs installed.
type admissionCluster interface {
	Admit(ctx context.Context, c *rc.Case) []error
	Close(ctx context.Context) error
}

// newAdmissionCluster makes the CRD-only cluster; tests replace it so they never start kind.
var newAdmissionCluster = func(ctx context.Context, workDir, name string, log io.Writer, keep bool,
	pins versions.Pins, crds versions.Chart) (admissionCluster, error) {
	in := &kind.Installer{WorkDir: workDir, Name: name, Log: log, KeepCluster: keep}
	cl, err := in.InstallCRDs(ctx, pins, crds)
	if err != nil {
		return nil, err
	}
	return cl, nil
}

// admissionCmd checks every case in the minor's range against the pinned CRDs.
// It prints one line per case and exits 1 when any object is rejected.
func admissionCmd(ctx context.Context, args []string, stdout, stderr io.Writer) (code int) {
	fl := flag.NewFlagSet("admission", flag.ContinueOnError)
	fl.SetOutput(stderr)
	minor := fl.String("minor", "", "kgateway minor whose CRDs to use, such as 2.5 (required)")
	cases := fl.String("case", "", "comma-separated case names; empty checks every case in range")
	crds := fl.String("chart-crds", "", "override the kgateway-crds chart as ref@version")
	work := fl.String("workdir", "", "directory for the cluster kubeconfig; empty makes a temporary one")
	name := fl.String("cluster-name", "", "kind cluster name; empty uses krc-<minor>-admission")
	keep := fl.Bool("keep-cluster", false, "keep the kind cluster after the check")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if *minor == "" || fl.NArg() != 0 {
		fmt.Fprintln(stderr, "admission: -minor is required and takes no arguments")
		return 2
	}
	pins, err := versions.For(*minor)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	charts, err := chartOverrides(pins.Charts, *crds, "")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if charts == nil {
		charts = &pins.Charts
	}
	corpus, err := rc.Load()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	selected, err := admissionCases(corpus, *minor, *cases)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if len(selected) == 0 {
		fmt.Fprintf(stdout, "no cases in range for %s\n", *minor)
		return 0
	}
	cl, err := newAdmissionCluster(ctx, *work, *name, stderr, *keep, pins, charts.CRDs)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer func() {
		if err := cl.Close(ctx); err != nil {
			fmt.Fprintln(stderr, err)
			code = 1
		}
	}()
	failed := 0
	for _, c := range selected {
		errs := cl.Admit(ctx, c)
		if len(errs) == 0 {
			fmt.Fprintf(stdout, "ok   %s\n", c.Name)
			continue
		}
		failed++
		fmt.Fprintf(stdout, "FAIL %s\n", c.Name)
		for _, e := range errs {
			fmt.Fprintf(stdout, "     %v\n", e)
		}
	}
	fmt.Fprintf(stdout, "%d of %d cases admitted on the %s CRDs\n", len(selected)-failed, len(selected), *minor)
	if failed > 0 || ctx.Err() != nil {
		return 1
	}
	return 0
}

// admissionCases returns the cases in range for minor, or the named ones.
// Skipped cases count as failures: admission must see every case.
func admissionCases(corpus *rc.Corpus, minor, names string) ([]*rc.Case, error) {
	if s := corpus.Skipped(); len(s) > 0 {
		return nil, fmt.Errorf("the loader skipped %d case(s), such as %s", len(s), s[0].Error())
	}
	var want []string
	if names != "" {
		want = strings.Split(names, ",")
	}
	var out []*rc.Case
	for _, c := range corpus.Cases() {
		if c.AppliesTo(minor) && (want == nil || slices.Contains(want, c.Name)) {
			out = append(out, c)
		}
	}
	for _, n := range want {
		if !slices.ContainsFunc(out, func(c *rc.Case) bool { return c.Name == n }) {
			return nil, errors.New("no case " + n + " in range for " + minor)
		}
	}
	return out, nil
}
