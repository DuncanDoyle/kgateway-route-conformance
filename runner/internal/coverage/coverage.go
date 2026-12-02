// Package coverage rebuilds coverage.yaml from runner reports (design §11.3).
// A case is proven on a (patch, profile) when every request the corpus defines
// for that minor has exactly one result in the reports of that patch and
// profile, and every result passed or was unprovable-declared.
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

// Cell is one (minor, profile) of the CI matrix, written "2.5/default".
type Cell struct {
	Minor, Profile string
}

func (c Cell) String() string { return c.Minor + "/" + c.Profile }

// ParseCell parses "minor/profile"; the profile must match [report.ProfilePattern].
func ParseCell(s string) (Cell, error) {
	m, p, ok := strings.Cut(s, "/")
	if !ok || m == "" || !report.ProfilePattern.MatchString(p) {
		return Cell{}, fmt.Errorf("want minor/profile such as 2.5/default, got %q", s)
	}
	return Cell{m, p}, nil
}

// Build returns, per case, the patches and profiles on which it was proven.
// Every report must come from corpus (same digest), the pinned patch of its
// minor and the pinned charts. When expect is not empty, the reports must
// cover exactly those cells.
func Build(corpus *rc.Corpus, reports []*report.Report, expect []Cell) (map[string][]Verification, error) {
	type key struct {
		name string
		v    Verification
	}
	// counts holds the results per request; bad marks a key with any result that is not a pass.
	counts := map[key]map[string]int{}
	bad := map[key]bool{}
	minorOf := map[Verification]string{}
	seen := map[Cell]bool{}
	for i, r := range reports {
		h := r.Header
		if err := checkHeader(corpus, h); err != nil {
			return nil, fmt.Errorf("report %d: %w", i, err)
		}
		v := Verification{Patch: h.Kgateway, Profile: h.Profile}
		minorOf[v] = h.Minor
		seen[Cell{h.Minor, h.Profile}] = true
		for _, e := range r.Requests {
			c, ok := corpus.Case(e.Case)
			// A case the loader skipped ("needs a newer loader") is reported as
			// skipped and is never listed (design §11.3).
			if !ok && loaderSkipped(corpus, e.Case) {
				if e.Request == "" && e.Result == report.Skipped {
					continue
				}
				return nil, fmt.Errorf("report %d: case %s was skipped by the loader but has result %s", i, e.Case, e.Result)
			}
			if !ok {
				return nil, fmt.Errorf("report %d: case %s is not in the corpus", i, e.Case)
			}
			if e.Request != "" && !slices.ContainsFunc(c.Requests, func(q *rc.Request) bool { return q.Name == e.Request }) {
				return nil, fmt.Errorf("report %d: case %s has no request %s", i, e.Case, e.Request)
			}
			k := key{e.Case, v}
			if counts[k] == nil {
				counts[k] = map[string]int{}
			}
			counts[k][e.Request]++
			// A case-level entry (no request) means the case was skipped or not set up.
			if e.Request == "" || (e.Result != report.Pass && e.Result != report.UnprovableDeclared) {
				bad[k] = true
			}
		}
	}
	if len(expect) > 0 {
		for _, c := range expect {
			if !seen[c] {
				return nil, fmt.Errorf("no report for matrix cell %s", c)
			}
		}
		for c := range seen {
			if !slices.Contains(expect, c) {
				return nil, fmt.Errorf("report for %s, which is not a matrix cell", c)
			}
		}
	}
	out := map[string][]Verification{}
	for k, n := range counts {
		c, _ := corpus.Case(k.name)
		if !bad[k] && complete(c, minorOf[k.v], n) {
			out[k.name] = append(out[k.name], k.v)
		}
	}
	for _, vs := range out {
		slices.SortFunc(vs, compare)
	}
	return out, nil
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

// complete reports whether every request of c that applies to minor has
// exactly one result, and no other request has one.
func complete(c *rc.Case, minor string, counts map[string]int) bool {
	n := 0
	for _, r := range c.Requests {
		if _, ok := r.Expectation(minor); !ok {
			continue
		}
		if counts[r.Name] != 1 {
			return false
		}
		n++
	}
	return n > 0 && n == len(counts)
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
