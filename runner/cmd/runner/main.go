// Command runner is the reference runner of the kgateway route conformance corpus.
//
//	runner version
//	runner run -minor 2.5 [-profile default] [-case a,b] [-shard i -shards n] [-out report.yaml]
//	           [-diagnostics dir] [-chart-crds ref@version] [-chart-kgateway ref@version]
//	           [-workdir dir] [-cluster-name name] [-keep-cluster]
//	runner admission -minor 2.5 [-case a,b] [-chart-crds ref@version]
//	           [-workdir dir] [-cluster-name name] [-keep-cluster]
//	runner coverage -reports dir -expect 2.5/default[/shards] [-expect ...] [-out coverage.yaml]
//
// "run" creates a kind cluster for the minor with its own kubeconfig file in
// the work directory, runs the cases and deletes the cluster.
//
// "admission" creates a kind cluster with only the pinned CRDs and sends every
// case in the minor's range through a server-side dry-run apply (design §4.5).
//
// "coverage" rebuilds coverage.yaml from the reports in a directory (design §11.3).
// At least one -expect cell is required; each must have a report.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/kind"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/report"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/run"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/versions"
)

// newInstaller makes the cluster installer; tests replace it so they never start kind.
var newInstaller = func(workDir, name string, log io.Writer, keep bool) run.Installer {
	return &kind.Installer{WorkDir: workDir, Name: name, Log: log, KeepCluster: keep}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := realMain(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func realMain(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: runner version | runner run -minor <minor> [flags] | runner admission -minor <minor> [flags]"+
			" | runner coverage -reports <dir> -expect <minor>/<profile>[/<shards>] [-expect ...] [-out file]")
		return 2
	}
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		fmt.Fprintln(stderr, "no build info")
		return 1
	}
	switch args[0] {
	case "version":
		if len(args) != 1 {
			fmt.Fprintln(stderr, "usage: runner version")
			return 2
		}
		fmt.Fprintf(stdout, "runner %s\ncorpus %s\n", report.RunnerVersion(bi), report.CorpusVersion(bi))
		return 0
	case "run":
		return runCmd(ctx, args[1:], bi, stdout, stderr)
	case "admission":
		return admissionCmd(ctx, args[1:], stdout, stderr)
	case "coverage":
		return coverageCmd(args[1:], stdout, stderr)
	}
	fmt.Fprintf(stderr, "unknown command %q\n", args[0])
	return 2
}

func runCmd(ctx context.Context, args []string, bi *debug.BuildInfo, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("run", flag.ContinueOnError)
	fl.SetOutput(stderr)
	minor := fl.String("minor", "", "kgateway minor to run, such as 2.5 (required)")
	profile := fl.String("profile", rc.DefaultProfile, "profile to run")
	cases := fl.String("case", "", "comma-separated case names; empty runs all")
	shard := fl.Int("shard", 0, "run only the cases in this shard, from 0")
	shards := fl.Int("shards", 1, "number of shards of the cell")
	out := fl.String("out", "", "report file; empty writes to stdout")
	diag := fl.String("diagnostics", "diagnostics", "directory for the diagnostics of failed cases; empty saves none")
	crds := fl.String("chart-crds", "", "override the kgateway-crds chart as ref@version")
	kgw := fl.String("chart-kgateway", "", "override the kgateway chart as ref@version")
	work := fl.String("workdir", "", "directory for the cluster kubeconfig and chart values; empty makes a temporary one")
	name := fl.String("cluster-name", "", "kind cluster name; empty uses krc-<minor>-<profile>")
	keep := fl.Bool("keep-cluster", false, "keep the kind cluster after the run")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if *minor == "" || fl.NArg() != 0 {
		fmt.Fprintln(stderr, "run: -minor is required and takes no arguments")
		return 2
	}
	if *shards < 1 || *shard < 0 || *shard >= *shards {
		fmt.Fprintf(stderr, "run: -shard %d -shards %d: want 0 <= shard < shards\n", *shard, *shards)
		return 2
	}
	if !report.ProfilePattern.MatchString(*profile) {
		fmt.Fprintf(stderr, "run: -profile %q: want letters, digits and _.,=- only\n", *profile)
		return 2
	}
	pins, err := versions.For(*minor)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	charts, err := chartOverrides(pins.Charts, *crds, *kgw)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	corpus, err := rc.Load()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	digest, err := report.CorpusDigest(corpus, *minor)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	e := &run.Engine{
		Corpus: corpus, Minor: *minor, Profile: *profile, Pins: pins, Charts: charts,
		Installer:      newInstaller(*work, *name, stderr, *keep),
		DiagnosticsDir: *diag,
		Shard:          *shard, Shards: *shards,
		Header: report.Header{CorpusVersion: report.CorpusVersion(bi), CorpusDigest: digest,
			RunnerVersion: report.RunnerVersion(bi)},
	}
	if *cases != "" {
		e.Cases = strings.Split(*cases, ",")
	}
	r, runErr := e.Run(ctx)
	if err := writeReport(r, *out, stdout); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if runErr != nil {
		fmt.Fprintln(stderr, runErr)
		return 1
	}
	if !r.OK() {
		return 1
	}
	return 0
}

// chartOverrides returns the pinned charts with any "ref@version" overrides applied.
func chartOverrides(pinned versions.Charts, crds, kgw string) (*versions.Charts, error) {
	if crds == "" && kgw == "" {
		return nil, nil
	}
	c := pinned
	for _, o := range []struct {
		flag, value string
		chart       *versions.Chart
	}{{"chart-crds", crds, &c.CRDs}, {"chart-kgateway", kgw, &c.Kgateway}} {
		if o.value == "" {
			continue
		}
		i := strings.LastIndex(o.value, "@")
		if i <= 0 || i == len(o.value)-1 {
			return nil, fmt.Errorf("-%s: want ref@version, got %q", o.flag, o.value)
		}
		*o.chart = versions.Chart{Ref: o.value[:i], Version: o.value[i+1:]}
	}
	return &c, nil
}

func writeReport(r *report.Report, path string, stdout io.Writer) (err error) {
	if r == nil {
		return errors.New("no report")
	}
	if path == "" {
		return report.Write(stdout, r)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	return report.Write(f, r)
}
