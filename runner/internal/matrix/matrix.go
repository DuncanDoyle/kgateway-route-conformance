// Package matrix reads the CI runner matrix (.github/runner-matrix.json) and
// checks it against the pinned minors and the corpus (Phase 2 design §3.3).
package matrix

import (
	"encoding/json"
	"fmt"
	"slices"

	routeconformance "github.com/DuncanDoyle/kgateway-route-conformance"
)

// Cell is one runner job: a kgateway minor and an install profile.
type Cell struct {
	Minor   string `json:"minor"`
	Profile string `json:"profile"`
}

func (c Cell) String() string { return c.Minor + "/" + c.Profile }

// Parse decodes the matrix file: a JSON array of cells.
func Parse(data []byte) ([]Cell, error) {
	var cells []Cell
	if err := json.Unmarshal(data, &cells); err != nil {
		return nil, fmt.Errorf("runner matrix: %w", err)
	}
	return cells, nil
}

// Check returns one error per guard violation:
//   - a pinned minor has no default cell;
//   - a cell names a minor that is not pinned;
//   - a case in range on a pinned minor uses a profile with no cell for that minor.
func Check(cells []Cell, pinned []string, cases []*routeconformance.Case) []error {
	var errs []error
	have := map[Cell]bool{}
	for _, c := range cells {
		have[c] = true
		if !slices.Contains(pinned, c.Minor) {
			errs = append(errs, fmt.Errorf("cell %s: minor %s is not pinned in versions.yaml", c, c.Minor))
		}
	}
	for _, m := range pinned {
		if !have[Cell{m, routeconformance.DefaultProfile}] {
			errs = append(errs, fmt.Errorf("pinned minor %s has no %s cell", m, routeconformance.DefaultProfile))
		}
		for _, cs := range cases {
			if cs.AppliesTo(m) && !have[Cell{m, cs.Profile}] {
				errs = append(errs, fmt.Errorf("case %s needs cell %s/%s, which the matrix lacks", cs.Name, m, cs.Profile))
			}
		}
	}
	return errs
}
