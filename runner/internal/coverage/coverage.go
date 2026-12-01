// Package coverage rebuilds coverage.yaml from runner reports (design §11.3).
// A case is proven on a (patch, profile) when every entry for it in the
// reports of that patch and profile passed or was unprovable-declared.
package coverage

import (
	"cmp"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/report"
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

// Build returns, per case, the patches and profiles on which it was proven.
// Reports from overridden charts are an error: they do not prove the pinned patch.
func Build(reports []*report.Report) (map[string][]Verification, error) {
	type key struct {
		name string
		v    Verification
	}
	proven := map[key]bool{}
	for i, r := range reports {
		h := r.Header
		if h.ChartOverrides {
			return nil, fmt.Errorf("report %d: ran with chart overrides; coverage counts pinned charts only", i)
		}
		if !patchPattern.MatchString(h.Kgateway) || h.Profile == "" {
			return nil, fmt.Errorf("report %d: want a patch like v2.5.2 and a profile, got %q and %q", i, h.Kgateway, h.Profile)
		}
		v := Verification{Patch: h.Kgateway, Profile: h.Profile}
		for _, e := range r.Requests {
			k := key{e.Case, v}
			ok := e.Result == report.Pass || e.Result == report.UnprovableDeclared
			// One entry that is not a pass removes the case, also across reruns.
			if prev, seen := proven[k]; seen {
				ok = ok && prev
			}
			proven[k] = ok
		}
	}
	out := map[string][]Verification{}
	for k, ok := range proven {
		if ok {
			out[k.name] = append(out[k.name], k.v)
		}
	}
	for _, vs := range out {
		slices.SortFunc(vs, compare)
	}
	return out, nil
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
