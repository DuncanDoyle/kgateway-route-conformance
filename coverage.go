package routeconformance

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"

	"go.yaml.in/yaml/v3"
)

// coverageFile is coverage.yaml: per case, where CI proved it. CI rebuilds it from
// the runner reports, so it holds the pinned patches only.
type coverageFile struct {
	Cases map[string][]Verification `yaml:"cases"`
}

var patchPattern = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// loadCoverage reads coverage.yaml; a missing file means nothing is verified.
// Every case it names must have a directory under cases/.
func loadCoverage(fsys fs.FS, dirs map[string]bool) (map[string][]Verification, error) {
	data, err := fs.ReadFile(fsys, "coverage.yaml")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("coverage.yaml: %w", err)
	}
	var f coverageFile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("coverage.yaml: %w", err)
	}
	for name, vs := range f.Cases {
		if !dirs[name] {
			return nil, fmt.Errorf("coverage.yaml: cases.%s: no such case", name)
		}
		for i, v := range vs {
			if !patchPattern.MatchString(v.Patch) || v.Profile == "" {
				return nil, fmt.Errorf("coverage.yaml: cases.%s[%d]: want a patch like v2.5.2 and a profile", name, i)
			}
		}
	}
	return f.Cases, nil
}
