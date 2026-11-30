package gate

import (
	"strings"
	"testing"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
)

func TestListenerConsistent(t *testing.T) {
	s := recorded(t)
	tests := []struct {
		route    rc.ObjectRef
		listener string
		port     int
		want     string
	}{
		{rc.ObjectRef{Namespace: "infra", Name: "parent"}, "http", 8080, ""},
		// A delegated child counts through its Accepted parent.
		{rc.ObjectRef{Namespace: "team-a", Name: "child"}, "http", 8080, ""},
		{rc.ObjectRef{Namespace: "team-a", Name: "child"}, "http", 8099, "the request on port 8099"},
		{rc.ObjectRef{Namespace: "team-a", Name: "child"}, "other", 8080, "no listener other"},
		// The excluded child has no status from the parent.
		{rc.ObjectRef{Namespace: "team-a", Name: "excluded"}, "http", 8080, "is not Accepted"},
	}
	for _, tt := range tests {
		got := ListenerConsistent(s, tt.route, tt.listener, tt.port, DefaultController)
		if (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) {
			t.Errorf("%s on %s:%d: %q, want %q", tt.route, tt.listener, tt.port, got, tt.want)
		}
	}

	// A parent that is not Accepted breaks the child's chain.
	for _, r := range s.Routes {
		if objRef(r) == "infra/parent" {
			for _, ps := range list(r, "status", "parents") {
				for _, c := range list(ps.(map[string]any), "conditions") {
					if cm := c.(map[string]any); cm["type"] == "Accepted" {
						cm["status"] = "False"
					}
				}
			}
		}
	}
	if got := ListenerConsistent(s, rc.ObjectRef{Namespace: "team-a", Name: "child"}, "http", 8080, DefaultController); got == "" {
		t.Error("child consistent through a parent that is not Accepted")
	}
}
