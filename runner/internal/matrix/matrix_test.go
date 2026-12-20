package matrix

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	routeconformance "github.com/DuncanDoyle/kgateway-route-conformance"
)

// The committed matrix must cover every pinned minor and every profile the corpus uses.
func TestCommittedMatrix(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", ".github", "runner-matrix.json"))
	if err != nil {
		t.Fatal(err)
	}
	cells, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	corpus, err := routeconformance.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range Check(cells, routeconformance.Minors(), corpus.Cases()) {
		t.Error(e)
	}
}

func TestCheck(t *testing.T) {
	pinned := []string{"2.3", "2.4"}
	weighted := &routeconformance.Case{Name: "w", Profile: "weighted", Range: routeconformance.MinorRange{Min: "2.4"}}
	plain := &routeconformance.Case{Name: "p", Profile: "default", Range: routeconformance.MinorRange{Min: "2.3"}}
	full := []Cell{{"2.3", "default"}, {"2.4", "default"}, {"2.4", "weighted"}}
	tests := []struct {
		name  string
		cells []Cell
		want  []string // substrings, one per expected error
	}{
		{"complete", full, nil},
		{"pinned minor without default cell", []Cell{{"2.4", "default"}, {"2.4", "weighted"}}, []string{"pinned minor 2.3 has no default cell", "case p needs cell 2.3/default"}},
		{"cell for unpinned minor", append(full, Cell{"2.9", "default"}), []string{"cell 2.9/default: minor 2.9 is not pinned"}},
		{"profile without cell", []Cell{{"2.3", "default"}, {"2.4", "default"}}, []string{"case w needs cell 2.4/weighted"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			errs := Check(tc.cells, pinned, []*routeconformance.Case{weighted, plain})
			if len(errs) != len(tc.want) {
				t.Fatalf("got %d errors %v, want %d", len(errs), errs, len(tc.want))
			}
			for i, w := range tc.want {
				if !strings.Contains(errs[i].Error(), w) {
					t.Errorf("error %d = %q, want it to contain %q", i, errs[i], w)
				}
			}
		})
	}
}
