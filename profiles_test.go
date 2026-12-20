package routeconformance

import (
	"regexp"
	"testing"
)

// profilePattern is the runner's report.ProfilePattern. The runner module cannot be
// imported here, so its test TestProfilePatternMatchesRoot keeps the two equal.
var profilePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.,=-]*$`)

// badProfileNames returns the profile names that allowed settings produce and
// that the runner would reject.
func badProfileNames(allow map[string][]string) []string {
	var bad []string
	for k, values := range allow {
		for _, v := range values {
			if name := profileName(map[string]string{k: v}); !profilePattern.MatchString(name) {
				bad = append(bad, name)
			}
		}
	}
	return bad
}

func TestAllowListedSettingsGiveValidProfiles(t *testing.T) {
	if bad := badProfileNames(settingsAllowList); len(bad) > 0 {
		t.Errorf("profile names the runner rejects: %q", bad)
	}
	broken := map[string][]string{"KGW SPACED": {"true"}}
	if bad := badProfileNames(broken); len(bad) != 1 {
		t.Errorf("broken allow-list gave %q, want one bad name", bad)
	}
}
