package routeconformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"go.yaml.in/yaml/v3"
)

// fixtureFS reads txtar-style fixtures ("-- path --" headers) from testdata and
// overlays them in order, so a check fixture only holds the files it changes.
func fixtureFS(t *testing.T, names ...string) fstest.MapFS {
	t.Helper()
	fsys := fstest.MapFS{}
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		var cur string
		var body strings.Builder
		flush := func() {
			if cur != "" {
				fsys[cur] = &fstest.MapFile{Data: []byte(body.String())}
			}
			body.Reset()
		}
		for _, line := range strings.SplitAfter(string(data), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "-- ") && strings.HasSuffix(trimmed, " --") {
				flush()
				cur = strings.TrimSuffix(strings.TrimPrefix(trimmed, "-- "), " --")
				continue
			}
			if cur != "" {
				body.WriteString(line)
			}
		}
		flush()
	}
	return fsys
}

// decodeYAML turns YAML text into the value the schema validator takes.
func decodeYAML(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := yaml.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	v, err := jsonValue(v)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func mustLoad(t *testing.T, names ...string) *Corpus {
	t.Helper()
	c, err := LoadFS(fixtureFS(t, names...))
	if err != nil {
		t.Fatalf("load %v: %v", names, err)
	}
	return c
}

func mustCase(t *testing.T, c *Corpus, name string) *Case {
	t.Helper()
	cs, ok := c.Case(name)
	if !ok {
		t.Fatalf("case %s not loaded", name)
	}
	return cs
}
