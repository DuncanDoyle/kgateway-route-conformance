// Package coverage rebuilds coverage.yaml from runner reports (design §11.3,
// Phase 2 design §4.2). The expected results come from the corpus and the
// matrix, not from the reports: per cell and shard, every request of every
// case in range with the cell's profile. A case is proven on a cell when each
// of its expected requests passed or was unprovable-declared.
package coverage

import (
	"cmp"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/matrix"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/report"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/versions"
)

// header is the comment at the top of coverage.yaml.
const header = `# Verified coverage: per case, the kgateway patches and profiles on which every
# request passed. CI rebuilds this file from the runner reports; do not edit it by hand.
`

var patchPattern = regexp.MustCompile(`^v([0-9]+)\.([0-9]+)\.([0-9]+)$`)

// Verification is one patch and profile a case was proven on.
type Verification struct {
	Patch, Profile string
}

// result identifies one request's result in one cell.
type result struct {
	cell, kase, request string
}

// Build returns, per case, the patches and profiles on which it was proven.
// cells are the matrix cells; each shard of each cell needs exactly one report.
// Every report must come from corpus (same digest), the pinned patch of its
// minor and the pinned charts, and hold exactly the expected results of its shard.
func Build(corpus *rc.Corpus, reports []*report.Report, cells []matrix.Cell) (map[string][]Verification, error) {
	if len(cells) == 0 {
		return nil, fmt.Errorf("no matrix cells")
	}
	byName := map[string]matrix.Cell{}
	for _, c := range cells {
		if _, dup := byName[c.String()]; dup {
			return nil, fmt.Errorf("matrix cell %s given twice", c)
		}
		byName[c.String()] = c
	}
	type shard struct {
		cell string
		i    int
	}
	seen := map[shard]bool{}
	results := map[result]report.Result{}
	for i, r := range reports {
		h := r.Header
		if err := checkHeader(corpus, h); err != nil {
			return nil, fmt.Errorf("report %d: %w", i, err)
		}
		c, ok := byName[h.Minor+"/"+h.Profile]
		if !ok {
			return nil, fmt.Errorf("report %d: %s/%s is not a matrix cell", i, h.Minor, h.Profile)
		}
		if h.Shards != c.Shards {
			return nil, fmt.Errorf("report %d: cell %s has %d shards in the matrix, the report says %d", i, c, c.Shards, h.Shards)
		}
		if h.Shard < 0 || h.Shard >= h.Shards {
			return nil, fmt.Errorf("report %d: shard %d of %d", i, h.Shard, h.Shards)
		}
		sk := shard{c.String(), h.Shard}
		if seen[sk] {
			return nil, fmt.Errorf("report %d: a second report for shard %d of %d of cell %s", i, h.Shard, h.Shards, c)
		}
		seen[sk] = true
		for _, e := range r.Requests {
			if err := addResult(corpus, c, h.Shard, e, results); err != nil {
				return nil, fmt.Errorf("report %d: %w", i, err)
			}
		}
	}
	out := map[string][]Verification{}
	for _, c := range cells {
		for i := range c.Shards {
			if !seen[shard{c.String(), i}] {
				return nil, fmt.Errorf("no report for shard %d of %d of cell %s", i, c.Shards, c)
			}
		}
		pins, err := versions.For(c.Minor)
		if err != nil {
			return nil, err
		}
		for _, cs := range corpus.Cases() {
			if !inCell(cs, c) {
				continue
			}
			proven := true
			for _, q := range cs.Requests {
				if _, ok := q.Expectation(c.Minor); !ok {
					continue
				}
				res, ok := results[result{c.String(), cs.Name, q.Name}]
				if !ok {
					return nil, fmt.Errorf("cell %s: no result for case %s request %s", c, cs.Name, q.Name)
				}
				proven = proven && (res == report.Pass || res == report.UnprovableDeclared)
			}
			if proven {
				out[cs.Name] = append(out[cs.Name], Verification{Patch: pins.Kgateway, Profile: c.Profile})
			}
		}
	}
	for _, vs := range out {
		slices.SortFunc(vs, compare)
	}
	return out, nil
}

// inCell reports whether the cell runs case cs: its profile, and in range for the minor.
func inCell(cs *rc.Case, c matrix.Cell) bool {
	return cs.Profile == c.Profile && cs.AppliesTo(c.Minor)
}

// addResult checks one entry of a report for shard of cell c and records an expected result.
func addResult(corpus *rc.Corpus, c matrix.Cell, shard int, e report.Entry, results map[result]report.Result) error {
	if got := matrix.ShardOf(e.Case, c.Shards); got != shard {
		return fmt.Errorf("case %s belongs in shard %d of %d, not %d", e.Case, got, c.Shards, shard)
	}
	cs, ok := corpus.Case(e.Case)
	// A case the loader skipped ("needs a newer loader") is reported as
	// skipped and is never listed (design §11.3).
	if !ok && loaderSkipped(corpus, e.Case) {
		if e.Request == "" && e.Result == report.Skipped {
			return nil
		}
		return fmt.Errorf("case %s was skipped by the loader but has result %s", e.Case, e.Result)
	}
	if !ok {
		return fmt.Errorf("case %s is not in the corpus", e.Case)
	}
	i := slices.IndexFunc(cs.Requests, func(q *rc.Request) bool { return q.Name == e.Request })
	if i < 0 {
		return fmt.Errorf("case %s has no request %q", e.Case, e.Request)
	}
	if _, expected := cs.Requests[i].Expectation(c.Minor); !expected || !inCell(cs, c) {
		if e.Result != report.Skipped {
			return fmt.Errorf("cell %s: unexpected result %s for case %s request %s", c, e.Result, e.Case, e.Request)
		}
		return nil
	}
	k := result{c.String(), e.Case, e.Request}
	if _, dup := results[k]; dup {
		return fmt.Errorf("cell %s: two results for case %s request %s", c, e.Case, e.Request)
	}
	results[k] = e.Result
	return nil
}

// checkHeader checks that a report comes from corpus, the pinned patch and the pinned charts.
func checkHeader(corpus *rc.Corpus, h report.Header) error {
	if h.ChartOverrides {
		return fmt.Errorf("ran with chart overrides; coverage counts pinned charts only")
	}
	if !patchPattern.MatchString(h.Kgateway) || h.Profile == "" {
		return fmt.Errorf("want a patch like v2.5.2 and a profile, got %q and %q", h.Kgateway, h.Profile)
	}
	pins, err := versions.For(h.Minor)
	if err != nil {
		return err
	}
	if h.Kgateway != pins.Kgateway {
		return fmt.Errorf("ran kgateway %s, but %s is pinned for %s", h.Kgateway, pins.Kgateway, h.Minor)
	}
	want, err := report.CorpusDigest(corpus, h.Minor)
	if err != nil {
		return err
	}
	if h.CorpusDigest != want {
		return fmt.Errorf("ran another corpus (corpus %s, digest %q, want %s)", h.CorpusVersion, h.CorpusDigest, want)
	}
	return nil
}

// loaderSkipped reports whether the loader skipped the case name.
func loaderSkipped(corpus *rc.Corpus, name string) bool {
	return slices.ContainsFunc(corpus.Skipped(), func(s rc.Skip) bool { return s.Case == name })
}

// Write writes cov in the format of the committed coverage.yaml.
func Write(w io.Writer, cov map[string][]Verification) error {
	var b strings.Builder
	b.WriteString(header)
	if len(cov) == 0 {
		b.WriteString("cases: {}\n")
	} else {
		b.WriteString("cases:\n")
	}
	names := make([]string, 0, len(cov))
	for n := range cov {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		fmt.Fprintf(&b, "  %s:\n", n)
		for _, v := range cov[n] {
			fmt.Fprintf(&b, "    - {patch: %s, profile: %s}\n", v.Patch, v.Profile)
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// compare orders by patch, numerically, then by profile.
func compare(a, b Verification) int {
	pa, pb := patchPattern.FindStringSubmatch(a.Patch), patchPattern.FindStringSubmatch(b.Patch)
	for i := 1; i <= 3; i++ {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if c := cmp.Compare(x, y); c != 0 {
			return c
		}
	}
	return cmp.Compare(a.Profile, b.Profile)
}
