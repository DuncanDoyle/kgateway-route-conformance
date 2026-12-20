package matrix

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	routeconformance "github.com/DuncanDoyle/kgateway-route-conformance"
)

var repoRoot = filepath.Join("..", "..", "..")

// The committed matrix must cover every pinned minor and every profile the corpus uses.
func TestCommittedMatrix(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot, ".github", "runner-matrix.json"))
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
	cell := func(minor, profile string) Cell { return Cell{Minor: minor, Profile: profile, Shards: 1} }
	full := []Cell{cell("2.3", "default"), cell("2.4", "default"), cell("2.4", "weighted")}
	tests := []struct {
		name  string
		cells []Cell
		want  []string // substrings, one per expected error
	}{
		{"complete", full, nil},
		{"pinned minor without default cell", []Cell{cell("2.4", "default"), cell("2.4", "weighted")}, []string{"pinned minor 2.3 has no default cell", "case p needs cell 2.3/default"}},
		{"cell for unpinned minor", append(slices.Clone(full), cell("2.9", "default")), []string{"cell 2.9/default: minor 2.9 is not pinned"}},
		{"profile without cell", []Cell{cell("2.3", "default"), cell("2.4", "default")}, []string{"case w needs cell 2.4/weighted"}},
		{"cell twice", append(slices.Clone(full), Cell{Minor: "2.4", Profile: "default", Shards: 2}), []string{"cell 2.4/default appears twice"}},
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

// Shard values are literals from an independent FNV-1a computation, so a change
// of hash or of its input moves cases between shards and fails here.
func TestShardOf(t *testing.T) {
	for _, tt := range []struct {
		name    string
		n, want int
	}{
		{"delegation-basic", 1, 0},
		{"delegation-basic", 3, 2},
		{"path-longest-prefix", 3, 1},
		{"tie-creation-time", 2, 1},
		{"same-port-wildcard-listener", 4, 1},
	} {
		if got := ShardOf(tt.name, tt.n); got != tt.want {
			t.Errorf("ShardOf(%q, %d) = %d, want %d", tt.name, tt.n, got, tt.want)
		}
	}
}

// Every case of the corpus lands in exactly one shard, for any shard count.
func TestShardsTotal(t *testing.T) {
	corpus, err := routeconformance.Load()
	if err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= 5; n++ {
		count := 0
		for i := range n {
			for _, c := range corpus.Cases() {
				if ShardOf(c.Name, n) == i {
					count++
				}
			}
		}
		if count != len(corpus.Cases()) {
			t.Errorf("%d shards hold %d cases, want %d", n, count, len(corpus.Cases()))
		}
	}
}

func TestParse(t *testing.T) {
	cells, err := Parse([]byte(`[{"minor": "2.5", "profile": "default"}, {"minor": "2.5", "profile": "weighted", "shards": 3}]`))
	if err != nil {
		t.Fatal(err)
	}
	want := []Cell{{"2.5", "default", 1}, {"2.5", "weighted", 3}}
	if !slices.Equal(cells, want) {
		t.Errorf("got %v, want %v", cells, want)
	}
	for _, bad := range []string{
		`[{"minor": "2.5", "profile": "default", "shards": 0}]`,
		`[{"minor": "2.5", "profile": "default", "shards": "2"}]`,
		`[{"minor": "2.5", "profile": "default", "salt": "x"}]`,
		`[{"minor": "2.5", "profile": "my profile"}]`,
		`[{"minor": "v2.5", "profile": "default"}]`,
	} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("Parse accepted %s", bad)
		}
	}
}

func TestParseCell(t *testing.T) {
	for s, want := range map[string]Cell{
		"2.5/default":    {"2.5", "default", 1},
		"2.4/weighted/3": {"2.4", "weighted", 3},
	} {
		got, err := ParseCell(s)
		if err != nil || got != want {
			t.Errorf("ParseCell(%q) = %v, %v; want %v", s, got, err, want)
		}
	}
	for _, s := range []string{"2.5", "2.5/", "/default", "2.5/my profile", "2.5/default/0", "2.5/default/x", "2.5/default/2/1"} {
		if _, err := ParseCell(s); err == nil {
			t.Errorf("ParseCell accepted %q", s)
		}
	}
}

// script runs .github/scripts/matrix-cells.sh in mode on a fixture matrix.
func script(t *testing.T, matrix, mode string) (string, error) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "matrix.json")
	if err := os.WriteFile(file, []byte(matrix), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", filepath.Join(repoRoot, ".github", "scripts", "matrix-cells.sh"), mode)
	cmd.Env = append(os.Environ(), "MATRIX_FILE="+file)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// TestWorkflowFixture checks what the workflow gets from the script (design §4.3):
// a multi-shard cell, an unsharded weighted cell and a second minor give unique
// job ids (the artifact names), the exact cells and shard counts for coverage,
// and one admission job per minor. Every shard gets a job, empty or not; the
// coverage tests cover empty and failed shards.
func TestWorkflowFixture(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq not installed")
	}
	const fixture = `[{"minor": "2.5", "profile": "default", "shards": 3},
		{"minor": "2.5", "profile": "weighted"},
		{"minor": "2.4", "profile": "default", "shards": 2}]`
	jobs, err := script(t, fixture, "jobs")
	if err != nil {
		t.Fatalf("jobs: %v: %s", err, jobs)
	}
	const wantJobs = `[{"minor":"2.5","profile":"default","shard":0,"shards":3,"id":"2.5-default-0of3"},` +
		`{"minor":"2.5","profile":"default","shard":1,"shards":3,"id":"2.5-default-1of3"},` +
		`{"minor":"2.5","profile":"default","shard":2,"shards":3,"id":"2.5-default-2of3"},` +
		`{"minor":"2.5","profile":"weighted","shard":0,"shards":1,"id":"2.5-weighted-0of1"},` +
		`{"minor":"2.4","profile":"default","shard":0,"shards":2,"id":"2.4-default-0of2"},` +
		`{"minor":"2.4","profile":"default","shard":1,"shards":2,"id":"2.4-default-1of2"}]` + "\n"
	if jobs != wantJobs {
		t.Errorf("jobs:\n%s\nwant:\n%s", jobs, wantJobs)
	}
	cells, err := script(t, fixture, "cells")
	if want := "2.5/default/3\n2.5/weighted/1\n2.4/default/2\n"; err != nil || cells != want {
		t.Errorf("cells: %v\n%s\nwant:\n%s", err, cells, want)
	}
	// Each line is a valid -expect for runner coverage.
	for l := range strings.FieldsSeq(cells) {
		if _, err := ParseCell(l); err != nil {
			t.Error(err)
		}
	}
	minors, err := script(t, fixture, "minors")
	if want := `["2.4","2.5"]` + "\n"; err != nil || minors != want {
		t.Errorf("minors: %v %s, want %s", err, minors, want)
	}
	for _, bad := range []string{
		`[]`,
		`[{"minor": "2.5", "profile": "default", "shards": 0}]`,
		`[{"minor": "2.5", "profile": "default", "shards": 1.5}]`,
		`[{"minor": "2.5", "profile": "default", "shards": "2"}]`,
		`[{"minor": "2.5", "profile": "default", "salt": "x"}]`,
		`[{"minor": "2.5", "profile": "default"}, {"minor": "2.5", "profile": "default", "shards": 2}]`,
		`[{"minor": "2.5", "profile": "default"}] [1]`,
	} {
		if out, err := script(t, bad, "cells"); err == nil {
			t.Errorf("script accepted %s: %s", bad, out)
		}
	}
}
