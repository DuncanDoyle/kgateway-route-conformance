package routeconformance

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
)

// coverageFile is coverage.yaml: per case, where CI proved it.
type coverageFile struct {
	Cases map[string][]Verification `yaml:"cases"`
}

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
	err = decodeStrict(data, &f)
	if errors.Is(err, io.EOF) {
		return nil, nil // empty or comment-only: nothing verified
	}
	if err != nil {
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
