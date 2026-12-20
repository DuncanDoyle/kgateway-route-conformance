package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/coverage"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/matrix"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/report"
)

// coverageCmd rebuilds coverage.yaml from every .yaml report under a directory.
// Each shard of each -expect cell (at least one) must have exactly one report,
// and no report may be outside them.
func coverageCmd(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("coverage", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("reports", "", "directory with the runner reports (*.yaml, searched recursively; required)")
	out := fl.String("out", "", "file to write; empty writes to stdout")
	var expect []matrix.Cell
	fl.Func("expect", "a matrix cell minor/profile[/shards], such as 2.5/default or 2.5/default/2 (shards default to 1); required, repeatable", func(s string) error {
		c, err := matrix.ParseCell(s)
		expect = append(expect, c)
		return err
	})
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if *dir == "" || len(expect) == 0 || fl.NArg() != 0 {
		fmt.Fprintln(stderr, "coverage: -reports and at least one -expect are required; no arguments")
		return 2
	}
	reports, err := readReports(*dir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	corpus, err := rc.Load()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	cov, err := coverage.Build(corpus, reports, expect)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	var b bytes.Buffer
	if err := coverage.Write(&b, cov); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if *out == "" {
		_, err = stdout.Write(b.Bytes())
	} else {
		err = os.WriteFile(*out, b.Bytes(), 0o644)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// readReports reads every .yaml file under dir as a report; there must be at least one.
func readReports(dir string) ([]*report.Report, error) {
	var reports []*report.Report
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".yaml") {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		r, err := report.Read(f)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		reports = append(reports, r)
		return nil
	})
	if err == nil && len(reports) == 0 {
		err = errors.New("no reports in " + dir)
	}
	return reports, err
}
