package classify

import (
	"fmt"
	"slices"
	"strings"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
)

// ViaHeaderPrefix starts every chain evidence header (design §6.5).
const ViaHeaderPrefix = "x-rc-via-"

// Verdict is the check of one classified response against an expectation.
type Verdict struct {
	// Pass is true when every checked field holds.
	Pass bool
	// Unprovable is true when the expectation is unprovable, so only the outcome was checked.
	Unprovable bool
	// Reason says which field failed; empty on a pass.
	Reason string
}

// Evaluate checks res against exp. It checks the outcome, the rule a marker or
// signature proves, the backend, and a chain proven by header. The listener and
// declared fields are not checked here.
func Evaluate(exp rc.Expectation, res Result) Verdict {
	got, ok := res.Class.Outcome()
	if !ok {
		reason := fmt.Sprintf("response is %s", res.Class)
		if len(res.Matched) > 0 {
			reason += " (" + strings.Join(res.Matched, ", ") + ")"
		}
		return fail(reason)
	}
	if got != exp.Outcome {
		return fail(fmt.Sprintf("outcome %s, want %s", got, exp.Outcome))
	}
	if exp.Unprovable != "" {
		return Verdict{Pass: true, Unprovable: true}
	}
	switch res.Class {
	case ClassEcho:
		return evaluateEcho(exp, res)
	case ClassSignature:
		if exp.Route != nil && !sameRule(rc.RuleID{Route: res.Signature.Route, Rule: res.Signature.Rule}, *exp.Route, exp.Rule) {
			return fail(fmt.Sprintf("signature of %s#%d, want %s", res.Signature.Route, res.Signature.Rule.Index, ruleString(*exp.Route, exp.Rule)))
		}
	}
	return Verdict{Pass: true}
}

func evaluateEcho(exp rc.Expectation, res Result) Verdict {
	m := res.Marker
	if exp.Route != nil {
		if len(m.Owners) != 1 {
			return fail(fmt.Sprintf("marker %s/%s is shared by %d rules", m.Namespace, m.Name, len(m.Owners)))
		}
		if !sameRule(m.Owners[0], *exp.Route, exp.Rule) {
			return fail(fmt.Sprintf("marker of %s#%d, want %s", m.Owners[0].Route, m.Owners[0].Rule.Index, ruleString(*exp.Route, exp.Rule)))
		}
	}
	if len(exp.Backends) > 0 {
		got := rc.ServicePort{Namespace: m.Namespace, Name: m.Name, Port: m.Port}
		if !slices.Contains(exp.Backends, got) {
			return fail(fmt.Sprintf("backend %s/%s:%d not in the expected set", got.Namespace, got.Name, got.Port))
		}
	}
	if want := chainHeaders(exp.Chain); want != nil {
		got := res.Echo.HeaderNames(ViaHeaderPrefix)
		if !slices.Equal(got, want) {
			return fail(fmt.Sprintf("chain headers %v, want %v", got, want))
		}
	}
	return Verdict{Pass: true}
}

// chainHeaders returns the sorted evidence headers of a chain; nil when the chain is declared only.
func chainHeaders(chain []rc.ChainEntry) []string {
	var out []string
	for _, c := range chain {
		if c.Header != "" {
			out = append(out, strings.ToLower(c.Header))
		}
	}
	slices.Sort(out)
	return out
}

func sameRule(got rc.RuleID, route rc.ObjectRef, rule *rc.RuleRef) bool {
	return got.Route == route && (rule == nil || got.Rule.Index == rule.Index)
}

func ruleString(route rc.ObjectRef, rule *rc.RuleRef) string {
	if rule == nil {
		return route.String()
	}
	return fmt.Sprintf("%s#%d", route, rule.Index)
}

func fail(reason string) Verdict { return Verdict{Reason: reason} }
