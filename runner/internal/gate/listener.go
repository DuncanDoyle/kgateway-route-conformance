package gate

import (
	"fmt"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
)

// ListenerConsistent checks a declared listener (design §5.1): the Gateway has
// the listener on the request's port, and route is Accepted on a parentRef that
// resolves to it. A delegated child counts through an Accepted parent HTTPRoute
// that is itself consistent. It returns "" when the check holds, else the reason.
func ListenerConsistent(s Snapshot, route rc.ObjectRef, listener string, port int, controller string) string {
	if s.Gateway == nil {
		return "Gateway not found"
	}
	lport := int64(-1)
	for _, l := range list(s.Gateway, "spec", "listeners") {
		lm, _ := l.(map[string]any)
		if str(lm, "name") == listener {
			lport = num(lm, "port")
		}
	}
	switch {
	case lport < 0:
		return fmt.Sprintf("Gateway has no listener %s", listener)
	case lport != int64(port):
		return fmt.Sprintf("listener %s is on port %d, the request on port %d", listener, lport, port)
	}
	gw := parentRef{Group: gatewayGroup, Kind: "Gateway",
		Namespace: str(s.Gateway, "metadata", "namespace"), Name: str(s.Gateway, "metadata", "name")}
	routes := map[string]map[string]any{}
	for _, r := range s.Routes {
		routes[objRef(r)] = r
	}
	visited := map[string]bool{}
	var accepted func(ref string) bool
	accepted = func(ref string) bool {
		r, ok := routes[ref]
		if !ok || visited[ref] {
			return false
		}
		visited[ref] = true
		ns := str(r, "metadata", "namespace")
		for _, ps := range list(r, "status", "parents") {
			psm, _ := ps.(map[string]any)
			if str(psm, "controllerName") != controller || !hasTrue(list(psm, "conditions"), "Accepted") {
				continue
			}
			pm, _ := psm["parentRef"].(map[string]any)
			p := normalise(pm, ns)
			switch {
			case p.Kind == "Gateway" && p.Group == gw.Group && p.Namespace == gw.Namespace && p.Name == gw.Name:
				if (p.SectionName == "" || p.SectionName == listener) && (p.Port == 0 || p.Port == lport) {
					return true
				}
			case p.Kind == "HTTPRoute" && p.Group == gatewayGroup:
				if accepted(p.Namespace + "/" + p.Name) {
					return true
				}
			}
		}
		return false
	}
	if !accepted(route.String()) {
		return fmt.Sprintf("HTTPRoute %s is not Accepted on a parentRef that resolves to listener %s on port %d", route, listener, port)
	}
	return ""
}

func hasTrue(conds []any, typ string) bool {
	for _, c := range conds {
		cm, _ := c.(map[string]any)
		if str(cm, "type") == typ {
			return str(cm, "status") == "True"
		}
	}
	return false
}
