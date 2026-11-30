package gate

import (
	"fmt"
)

const gatewayGroup = "gateway.networking.k8s.io"

// parentRef is a normalised Gateway API parentRef.
type parentRef struct {
	Group, Kind, Namespace, Name, SectionName string
	Port                                      int64
}

func (p parentRef) String() string {
	s := fmt.Sprintf("%s %s/%s", p.Kind, p.Namespace, p.Name)
	if p.SectionName != "" {
		s += "/" + p.SectionName
	}
	return s
}

// checkStatus checks the Gateway's Programmed condition and that every route
// kgateway writes status for has a current parent status from the controller.
func checkStatus(p Plan, s Snapshot) string {
	if s.Gateway == nil {
		return "Gateway not found"
	}
	gen := num(s.Gateway, "metadata", "generation")
	if !conditionTrue(list(s.Gateway, "status", "conditions"), "Programmed", gen) {
		return fmt.Sprintf("Gateway is not Programmed=True at generation %d", gen)
	}
	expected := expectedParents(s)
	for _, r := range s.Routes {
		ref := objRef(r)
		gen := num(r, "metadata", "generation")
		for _, want := range expected[ref] {
			if reason := checkParentStatus(r, want, gen, p.Controller); reason != "" {
				return fmt.Sprintf("HTTPRoute %s: %s", ref, reason)
			}
		}
	}
	return ""
}

func checkParentStatus(route map[string]any, want parentRef, gen int64, controller string) string {
	ns := str(route, "metadata", "namespace")
	for _, ps := range list(route, "status", "parents") {
		psm, _ := ps.(map[string]any)
		if str(psm, "controllerName") != controller {
			continue
		}
		ref, _ := psm["parentRef"].(map[string]any)
		if normalise(ref, ns) != want {
			continue
		}
		conds := list(psm, "conditions")
		if len(conds) == 0 {
			return fmt.Sprintf("parent status for %s has no conditions", want)
		}
		for _, c := range conds {
			cm, _ := c.(map[string]any)
			if og := num(cm, "observedGeneration"); og != gen {
				return fmt.Sprintf("parent status for %s is at generation %d, want %d", want, og, gen)
			}
		}
		return ""
	}
	return fmt.Sprintf("no parent status from %s for %s", controller, want)
}

// expectedParents returns, per route, the parents kgateway writes status for:
// its parentRefs to the case's Gateway, and each HTTPRoute that delegates to it
// and that its parentRefs allow (no parentRefs allow every parent). Delegation
// counts only from routes the Gateway reaches.
func expectedParents(s Snapshot) map[string][]parentRef {
	gw := parentRef{Group: gatewayGroup, Kind: "Gateway",
		Namespace: str(s.Gateway, "metadata", "namespace"), Name: str(s.Gateway, "metadata", "name")}
	out := map[string][]parentRef{}
	reached := map[string]bool{}
	var queue []map[string]any

	for _, r := range s.Routes {
		ns := str(r, "metadata", "namespace")
		for _, pr := range list(r, "spec", "parentRefs") {
			prm, _ := pr.(map[string]any)
			ref := normalise(prm, ns)
			if ref.Kind == gw.Kind && ref.Group == gw.Group && ref.Namespace == gw.Namespace && ref.Name == gw.Name {
				out[objRef(r)] = append(out[objRef(r)], ref)
				if !reached[objRef(r)] {
					reached[objRef(r)] = true
					queue = append(queue, r)
				}
			}
		}
	}
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]
		pref := parentRef{Group: gatewayGroup, Kind: "HTTPRoute",
			Namespace: str(parent, "metadata", "namespace"), Name: str(parent, "metadata", "name")}
		for _, child := range s.Routes {
			if !delegatesTo(parent, child) || !allowsParent(child, pref) {
				continue
			}
			cref := objRef(child)
			if !containsRef(out[cref], pref) {
				out[cref] = append(out[cref], pref)
			}
			if !reached[cref] {
				reached[cref] = true
				queue = append(queue, child)
			}
		}
	}
	return out
}

// delegatesTo reports whether a rule of parent has an HTTPRoute backendRef that
// selects child by name, or by "*" for every route in the namespace.
func delegatesTo(parent, child map[string]any) bool {
	pns := str(parent, "metadata", "namespace")
	cns, cname := str(child, "metadata", "namespace"), str(child, "metadata", "name")
	for _, rule := range list(parent, "spec", "rules") {
		rm, _ := rule.(map[string]any)
		for _, br := range list(rm, "backendRefs") {
			bm, _ := br.(map[string]any)
			if str(bm, "kind") != "HTTPRoute" {
				continue
			}
			ns := str(bm, "namespace")
			if ns == "" {
				ns = pns
			}
			if ns == cns && (str(bm, "name") == cname || str(bm, "name") == "*") {
				return true
			}
		}
	}
	return false
}

func allowsParent(child map[string]any, parent parentRef) bool {
	refs := list(child, "spec", "parentRefs")
	if len(refs) == 0 {
		return true
	}
	ns := str(child, "metadata", "namespace")
	for _, pr := range refs {
		if prm, _ := pr.(map[string]any); normalise(prm, ns) == parent {
			return true
		}
	}
	return false
}

func containsRef(refs []parentRef, r parentRef) bool {
	for _, x := range refs {
		if x == r {
			return true
		}
	}
	return false
}

// normalise fills the defaults of a parentRef: group, kind Gateway, and the route's namespace.
func normalise(ref map[string]any, routeNS string) parentRef {
	p := parentRef{
		Group: str(ref, "group"), Kind: str(ref, "kind"), Namespace: str(ref, "namespace"),
		Name: str(ref, "name"), SectionName: str(ref, "sectionName"), Port: num(ref, "port"),
	}
	if p.Group == "" {
		p.Group = gatewayGroup
	}
	if p.Kind == "" {
		p.Kind = "Gateway"
	}
	if p.Namespace == "" {
		p.Namespace = routeNS
	}
	return p
}

func conditionTrue(conds []any, typ string, gen int64) bool {
	for _, c := range conds {
		cm, _ := c.(map[string]any)
		if str(cm, "type") == typ {
			return str(cm, "status") == "True" && num(cm, "observedGeneration") == gen
		}
	}
	return false
}

func objRef(o map[string]any) string {
	return str(o, "metadata", "namespace") + "/" + str(o, "metadata", "name")
}

func get(o map[string]any, path ...string) any {
	var v any = o
	for _, k := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[k]
	}
	return v
}

func str(o map[string]any, path ...string) string {
	s, _ := get(o, path...).(string)
	return s
}

func list(o map[string]any, path ...string) []any {
	l, _ := get(o, path...).([]any)
	return l
}

// num reads an integer that JSON decoding gave as float64.
func num(o map[string]any, path ...string) int64 {
	switch v := get(o, path...).(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	}
	return 0
}
