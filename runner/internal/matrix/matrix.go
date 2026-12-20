// Package matrix reads the CI runner matrix (.github/runner-matrix.json),
// checks it against the pinned minors and the corpus (Phase 2 design §3.3) and
// splits a cell into shards (design §4.1).
package matrix

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"regexp"
	"slices"
	"strconv"
	"strings"

	routeconformance "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/report"
)

var minorPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)

// Cell is one (minor, profile) of the matrix, run as Shards runner jobs.
type Cell struct {
	Minor, Profile string
	Shards         int
}

// String names the cell as minor/profile, such as 2.5/default.
func (c Cell) String() string { return c.Minor + "/" + c.Profile }

// ShardOf returns the shard of case name in a cell of n shards: the 32-bit
// FNV-1a hash of the name, mod n. It depends only on the name.
func ShardOf(name string, n int) int {
	h := fnv.New32a()
	h.Write([]byte(name))
	return int(h.Sum32() % uint32(n))
}

// Parse decodes the matrix file: a JSON array of {"minor", "profile", "shards"},
// where shards is optional and defaults to 1.
func Parse(data []byte) ([]Cell, error) {
	var raw []struct {
		Minor   string `json:"minor"`
		Profile string `json:"profile"`
		Shards  *int   `json:"shards"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("runner matrix: %w", err)
	}
	cells := make([]Cell, 0, len(raw))
	for _, r := range raw {
		c := Cell{Minor: r.Minor, Profile: r.Profile, Shards: 1}
		if r.Shards != nil {
			c.Shards = *r.Shards
		}
		if err := c.validate(); err != nil {
			return nil, fmt.Errorf("runner matrix: %w", err)
		}
		cells = append(cells, c)
	}
	return cells, nil
}

// ParseCell parses minor/profile or minor/profile/shards, such as 2.5/default/2.
// Shards defaults to 1.
func ParseCell(s string) (Cell, error) {
	parts := strings.Split(s, "/")
	if len(parts) != 2 && len(parts) != 3 {
		return Cell{}, fmt.Errorf("want minor/profile[/shards] such as 2.5/default, got %q", s)
	}
	c := Cell{Minor: parts[0], Profile: parts[1], Shards: 1}
	if len(parts) == 3 {
		n, err := strconv.Atoi(parts[2])
		if err != nil {
			return Cell{}, fmt.Errorf("cell %q: shards %q is not a number", s, parts[2])
		}
		c.Shards = n
	}
	return c, c.validate()
}

func (c Cell) validate() error {
	if !minorPattern.MatchString(c.Minor) {
		return fmt.Errorf("cell %s: want a minor such as 2.5, got %q", c, c.Minor)
	}
	if !report.ProfilePattern.MatchString(c.Profile) {
		return fmt.Errorf("cell %s: profile %q: want letters, digits and _.,=- only", c, c.Profile)
	}
	if c.Shards < 1 {
		return fmt.Errorf("cell %s: shards %d, want at least 1", c, c.Shards)
	}
	return nil
}

// Check returns one error per guard violation:
//   - a cell appears twice;
//   - a pinned minor has no default cell;
//   - a cell names a minor that is not pinned;
//   - a case in range on a pinned minor uses a profile with no cell for that minor.
func Check(cells []Cell, pinned []string, cases []*routeconformance.Case) []error {
	var errs []error
	have := map[string]bool{}
	for _, c := range cells {
		if have[c.String()] {
			errs = append(errs, fmt.Errorf("cell %s appears twice", c))
		}
		have[c.String()] = true
		if !slices.Contains(pinned, c.Minor) {
			errs = append(errs, fmt.Errorf("cell %s: minor %s is not pinned in versions.yaml", c, c.Minor))
		}
	}
	for _, m := range pinned {
		if !have[m+"/"+routeconformance.DefaultProfile] {
			errs = append(errs, fmt.Errorf("pinned minor %s has no %s cell", m, routeconformance.DefaultProfile))
		}
		for _, cs := range cases {
			if cs.AppliesTo(m) && !have[m+"/"+cs.Profile] {
				errs = append(errs, fmt.Errorf("case %s needs cell %s/%s, which the matrix lacks", cs.Name, m, cs.Profile))
			}
		}
	}
	return errs
}
