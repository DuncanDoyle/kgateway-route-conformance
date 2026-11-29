package routeconformance

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
)

// ModulePath is the import path of this module.
const ModulePath = "github.com/DuncanDoyle/kgateway-route-conformance"

// DefaultProfile is the profile of a case without settings.
const DefaultProfile = "default"

// Corpus is a loaded set of cases with their verified coverage.
type Corpus struct {
	cases    []*Case
	skipped  []Skip
	coverage map[string][]Verification
}

// Skip is a case this loader cannot read because it uses fields or values that
// only a newer loader knows.
type Skip struct {
	Case string
	// Fields names each unknown field or value, such as `requests[0].request.scheme: "https"`.
	Fields []string
}

// Error returns the skip as "case x: needs a newer loader: fields".
func (s Skip) Error() string {
	return fmt.Sprintf("case %q: needs a newer loader: %s", s.Case, strings.Join(s.Fields, "; "))
}

// CaseError reports a case the loader rejects.
type CaseError struct {
	Case string
	// Field is the path of the offending field in case.yaml, or a resource file and object path.
	Field string
	// Check is the number of the loader check in design §4.5; 0 for the schema and other checks.
	Check   int
	Message string
}

// Error returns `case "x": field: message (check n)`.
func (e *CaseError) Error() string {
	s := fmt.Sprintf("case %q: %s: %s", e.Case, e.Field, e.Message)
	if e.Check > 0 {
		s += fmt.Sprintf(" (check %d)", e.Check)
	}
	return s
}

// Verification records that every request of a case passed on a patch and profile.
type Verification struct {
	// Patch is the exact kgateway version, such as "v2.5.2".
	Patch   string `yaml:"patch"`
	Profile string `yaml:"profile"`
}

// Minor returns the patch's minor, such as "2.5".
func (v Verification) Minor() string {
	parts := strings.SplitN(strings.TrimPrefix(v.Patch, "v"), ".", 3)
	if len(parts) < 2 {
		return ""
	}
	return parts[0] + "." + parts[1]
}

// Listing is one case of [Corpus.List], marked verified or not.
type Listing struct {
	Case *Case
	// Verified is true when CI proved the case on the minor and the case's profile.
	Verified bool
}

// Load reads the corpus embedded in this module.
func Load() (*Corpus, error) {
	return LoadFS(embedded)
}

// LoadFS reads a corpus from fsys, laid out like the repository root: cases/<name>/
// and an optional coverage.yaml (absent means nothing is verified). Cases are
// validated against the schema embedded in this module. Every rejected case is
// returned as a [*CaseError] in one joined error; skipped cases are not errors.
func LoadFS(fsys fs.FS) (*Corpus, error) {
	entries, err := fs.ReadDir(fsys, "cases")
	if err != nil {
		return nil, fmt.Errorf("read cases: %w", err)
	}
	c := &Corpus{}
	var errs []error
	dirs := map[string]bool{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dirs[e.Name()] = true
		cs, skip, err := loadCase(fsys, path.Join("cases", e.Name()), e.Name())
		switch {
		case err != nil:
			errs = append(errs, err)
		case skip != nil:
			c.skipped = append(c.skipped, *skip)
		default:
			c.cases = append(c.cases, cs)
		}
	}
	cov, err := loadCoverage(fsys, dirs)
	if err != nil {
		errs = append(errs, err)
	}
	c.coverage = cov
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return c, nil
}

// Cases returns every loaded case, in name order.
func (c *Corpus) Cases() []*Case { return c.cases }

// Skipped returns the cases that need a newer loader.
func (c *Corpus) Skipped() []Skip { return c.skipped }

// Case returns the case with the given name.
func (c *Corpus) Case(name string) (*Case, bool) {
	i := slices.IndexFunc(c.cases, func(cs *Case) bool { return cs.Name == name })
	if i < 0 {
		return nil, false
	}
	return c.cases[i], true
}

// Select returns the cases verified on minor and profile: the default selection for
// a consumer. An empty profile means [DefaultProfile].
func (c *Corpus) Select(minor, profile string) []*Case {
	if profile == "" {
		profile = DefaultProfile
	}
	var out []*Case
	for _, cs := range c.cases {
		if cs.Profile == profile && cs.AppliesTo(minor) && c.verified(cs, minor) {
			out = append(out, cs)
		}
	}
	return out
}

// List returns every case in range for minor, of any profile, each marked verified
// or not. It is meant for authors and diagnostics, not for consumers' default runs.
func (c *Corpus) List(minor string) []Listing {
	var out []Listing
	for _, cs := range c.cases {
		if cs.AppliesTo(minor) {
			out = append(out, Listing{Case: cs, Verified: c.verified(cs, minor)})
		}
	}
	return out
}

// Coverage returns the verifications recorded for a case in coverage.yaml.
func (c *Corpus) Coverage(name string) []Verification { return c.coverage[name] }

func (c *Corpus) verified(cs *Case, minor string) bool {
	return slices.ContainsFunc(c.coverage[cs.Name], func(v Verification) bool {
		return v.Minor() == minor && v.Profile == cs.Profile
	})
}

// parseMinor splits "2.5" into numbers; ok is false for anything else.
func parseMinor(s string) (major, minor int, ok bool) {
	a, b, found := strings.Cut(s, ".")
	if !found {
		return 0, 0, false
	}
	x, err1 := strconv.Atoi(a)
	y, err2 := strconv.Atoi(b)
	return x, y, err1 == nil && err2 == nil
}

// compareMinors orders two well-formed minors.
func compareMinors(a, b string) int {
	am, an, _ := parseMinor(a)
	bm, bn, _ := parseMinor(b)
	if am != bm {
		return am - bm
	}
	return an - bn
}

func (r MinorRange) contains(minor string) bool {
	if _, _, ok := parseMinor(minor); !ok {
		return false
	}
	if compareMinors(minor, r.Min) < 0 {
		return false
	}
	return r.Max == "" || compareMinors(minor, r.Max) <= 0
}
