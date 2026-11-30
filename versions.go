package routeconformance

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
)

var (
	minorPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	patchPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
)

// pinnedPatches reads versions.yaml from the embedded corpus.
var pinnedPatches = sync.OnceValues(func() (map[string]string, error) {
	data, err := embedded.ReadFile("versions.yaml")
	if err != nil {
		return nil, err
	}
	var f struct {
		Minors map[string]string `yaml:"minors"`
	}
	if err := decodeStrict(data, &f); err != nil {
		return nil, fmt.Errorf("versions.yaml: %w", err)
	}
	for minor, patch := range f.Minors {
		if !minorPattern.MatchString(minor) || !patchPattern.MatchString(patch) || patchMinor(patch) != minor {
			return nil, fmt.Errorf("versions.yaml: minors.%s: %q is not a patch of that minor", minor, patch)
		}
	}
	return f.Minors, nil
})

// PinnedPatch returns the kgateway patch this corpus pins for minor, such as
// "v2.5.2" for "2.5". Default selection counts coverage on this patch only.
func PinnedPatch(minor string) (string, bool) {
	m, err := pinnedPatches()
	if err != nil {
		return "", false
	}
	p, ok := m[minor]
	return p, ok
}

// Minors returns the minors this corpus pins a patch for, in version order.
func Minors() []string {
	m, _ := pinnedPatches()
	return slices.SortedFunc(maps.Keys(m), compareMinors)
}

// patchMinor returns the minor of a patch such as "v2.5.2".
func patchMinor(patch string) string {
	parts := strings.SplitN(strings.TrimPrefix(patch, "v"), ".", 3)
	if len(parts) < 2 {
		return ""
	}
	return parts[0] + "." + parts[1]
}
