package routeconformance

import (
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// builder turns a schema-valid case into a [Case] and applies the loader checks
// of design §4.5. Check numbers in errors follow that list.
type builder struct {
	fsys fs.FS
	dir  string
	raw  *rawCase
	errs *caseErrors

	objects    []*object
	gateways   []*gateway
	routes     map[ObjectRef]*route
	routeOrder []ObjectRef
	markers    []Marker
	// ambiguous holds forwarding rules that share a marker with another rule (§6.4).
	ambiguous map[ruleKey]string
	out       *Case
}

type ruleKey struct {
	route ObjectRef
	index int
}

// settingsAllowList holds the allowed settings keys and their values (design §7).
var settingsAllowList = map[string][]string{
	"KGW_WEIGHTED_ROUTE_PRECEDENCE": {"true", "false"},
}

// runnerSetting is set by the runner on every install, never by a case.
const runnerSetting = "KGW_ENABLE_ROUTE_SOURCE_METADATA"

// chainHeaderPrefix starts every chain evidence header; requests may not set it.
const chainHeaderPrefix = "x-rc-via-"

// namedProfiles maps settings to the profile names the design uses.
var namedProfiles = map[string]map[string]string{
	"weighted": {"KGW_WEIGHTED_ROUTE_PRECEDENCE": "true"},
}

// reservedPathPrefixes are answered by the echo image itself (echo-basic v0.1.0).
// A new echo image in the runner's version files means checking this list again.
var reservedPathPrefixes = []string{"/health", "/status/", "/retry/", "/ws"}

// echoPath returns the path the echo's router sees: it replaces "//" with "/".
func echoPath(p string) string {
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	return p
}

// maxMarkersPerNamespace caps the echo containers of one Pod (design §6.2).
const maxMarkersPerNamespace = 30

// markerPortBase is the first echo container port of a namespace.
const markerPortBase = 3000

// syntheticT0 is the creation time of the first creationOrder group.
var syntheticT0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func (b *builder) build() *Case {
	raw := b.raw
	cs := &Case{
		Name: raw.Name, Description: raw.Description, Source: raw.Source,
		Range: raw.Kgateway, Features: raw.Features, Settings: raw.Settings,
	}
	b.out = cs
	if raw.Kgateway.Max != "" && compareMinors(raw.Kgateway.Min, raw.Kgateway.Max) > 0 {
		b.errs.add(0, "kgateway", "min is above max")
	}
	b.parseResources()
	b.model()
	b.checkEvidenceHeaders()
	b.checkGateways()
	b.deriveMarkers()
	b.checkNonForwarding()
	b.checkCreationOrder()
	cs.Profile = profileName(raw.Settings)
	b.buildRequests()
	b.checkControls()
	b.buildObjects()
	return cs
}

// checkGateways applies check 2: exactly one Gateway in Phase 1.
func (b *builder) checkGateways() {
	if len(b.gateways) != 1 {
		b.errs.add(2, "resources", fmt.Sprintf("want exactly one Gateway, found %d", len(b.gateways)))
	}
}

// deriveMarkers collects marker Services and applies the rest of check 3, the
// marker cap and the ambiguity scan of §6.4.
func (b *builder) deriveMarkers() {
	ports := map[ObjectRef]int{}
	users := map[ObjectRef][]ruleKey{}
	for _, ref := range b.routeOrder {
		rt := b.routes[ref]
		for _, ru := range rt.rules {
			key := ruleKey{ref, ru.index}
			for _, sp := range ru.services {
				m := ObjectRef{Namespace: sp.Namespace, Name: sp.Name}
				if p, ok := ports[m]; ok && p != sp.Port {
					b.errs.add(3, fmt.Sprintf("%s spec.rules[%d].backendRefs", rt.obj.field, ru.index),
						fmt.Sprintf("marker Service %s is used with ports %d and %d", m, p, sp.Port))
					continue
				}
				ports[m] = sp.Port
				if !slices.Contains(users[m], key) {
					users[m] = append(users[m], key)
				}
			}
		}
	}
	for _, o := range b.objects {
		if o.kind == "Service" && o.apiVersion == "v1" {
			if _, ok := ports[o.ref]; ok {
				b.errs.add(3, o.field, "marker Services are derived by the loader; the case must not define them")
			}
		}
	}
	refs := slices.SortedFunc(maps.Keys(ports), func(a, c ObjectRef) int {
		return strings.Compare(a.String(), c.String())
	})
	perNS := map[string]int{}
	for _, m := range refs {
		i := perNS[m.Namespace]
		perNS[m.Namespace]++
		b.markers = append(b.markers, Marker{Namespace: m.Namespace, Name: m.Name, Port: ports[m], TargetPort: markerPortBase + i})
	}
	for ns, n := range perNS {
		if n > maxMarkersPerNamespace {
			b.errs.add(3, "resources", fmt.Sprintf("namespace %s has %d marker Services, more than %d", ns, n, maxMarkersPerNamespace))
		}
	}
	b.ambiguous = map[ruleKey]string{}
	for m, keys := range users {
		if len(keys) < 2 {
			continue
		}
		for _, k := range keys {
			b.ambiguous[k] = fmt.Sprintf("marker %s is shared by %d rules", m, len(keys))
		}
	}
	for i, m := range b.markers {
		for _, k := range users[ObjectRef{Namespace: m.Namespace, Name: m.Name}] {
			name := b.routes[k.route].rules[k.index].name
			b.markers[i].Owners = append(b.markers[i].Owners, RuleID{Route: k.route, Rule: RuleRef{Index: k.index, Name: name}})
		}
	}
	b.out.Markers = b.markers
}

// resolveRule finds a rule by index or name; field is the ruleRef's path.
func (b *builder) resolveRule(check int, field string, rt *route, rr rawRuleRef) (*rule, bool) {
	if rr.Index != nil {
		if *rr.Index >= len(rt.rules) {
			b.errs.add(check, field+".index", fmt.Sprintf("route %s has %d rules", rt.obj.ref, len(rt.rules)))
			return nil, false
		}
		return rt.rules[*rr.Index], true
	}
	for _, ru := range rt.rules {
		if ru.name == rr.Name {
			return ru, true
		}
	}
	b.errs.add(check, field+".name", fmt.Sprintf("route %s has no rule named %q", rt.obj.ref, rr.Name))
	return nil, false
}

func (b *builder) route(check int, field string, r rawRef) (*route, bool) {
	ref := ObjectRef(r)
	rt, ok := b.routes[ref]
	if !ok {
		b.errs.add(check, field, fmt.Sprintf("HTTPRoute %s is not in the case", ref))
	}
	return rt, ok
}

// checkNonForwarding applies check 4 (every non-forwarding rule is listed, and
// only those) and check 6 (signatures do not overlap).
func (b *builder) checkNonForwarding() {
	listed := map[ruleKey]bool{}
	var sigs []Signature
	var sigFields []string
	for i, nf := range b.raw.NonForwarding {
		field := fmt.Sprintf("nonForwarding[%d]", i)
		rt, ok := b.route(4, field+".route", nf.Route)
		if !ok {
			continue
		}
		ru, ok := b.resolveRule(4, field+".rule", rt, nf.Rule)
		if !ok {
			continue
		}
		key := ruleKey{rt.obj.ref, ru.index}
		switch {
		case listed[key]:
			b.errs.add(4, field, "rule listed twice")
		case ru.kind != ruleNonForwarding:
			b.errs.add(4, field+".rule", "the rule forwards or delegates, so it is not non-forwarding")
		}
		listed[key] = true
		sig := Signature{Status: nf.Signature.Status, BodyContains: nf.Signature.BodyContains,
			Headers: b.lowerHeaders(field+".signature.headers", nf.Signature.Headers)}
		if msg := sig.checkAgainstDefaults(); msg != "" {
			b.errs.add(6, field+".signature", msg)
		}
		for j, other := range sigs {
			if sig.overlaps(other) {
				b.errs.add(6, field+".signature", fmt.Sprintf("overlaps the signature of %s", sigFields[j]))
			}
		}
		sigs = append(sigs, sig)
		sigFields = append(sigFields, field)
		b.out.NonForwarding = append(b.out.NonForwarding, NonForwarding{
			Route: rt.obj.ref, Rule: RuleRef{Index: ru.index, Name: ru.name}, Signature: sig,
		})
	}
	for _, ref := range b.routeOrder {
		rt := b.routes[ref]
		for _, ru := range rt.rules {
			if ru.kind == ruleNonForwarding && !listed[ruleKey{ref, ru.index}] {
				b.errs.add(4, fmt.Sprintf("%s spec.rules[%d]", rt.obj.field, ru.index),
					"the rule neither forwards to a Service nor delegates, and is missing from nonForwarding")
			}
		}
	}
}

// replacementBody is kgateway's body for a replaced rule (design §5.2).
const replacementBody = "invalid route configuration detected and replaced with a direct response."

// defaultHeaders are headers a bare 404 or the replacement response may carry.
var defaultHeaders = map[string]bool{"date": true, "server": true, "content-length": true, "content-type": true}

// implies reports whether every response that meets s also meets o.
func (s Signature) implies(o Signature) bool {
	if s.Status != o.Status {
		return false
	}
	for k, v := range o.Headers {
		if sv, ok := s.Headers[k]; !ok || sv != v {
			return false
		}
	}
	return strings.Contains(s.BodyContains, o.BodyContains)
}

// overlaps reports whether one signature implies the other, so a response can meet both.
func (s Signature) overlaps(o Signature) bool {
	return s.implies(o) || o.implies(s)
}

// checkAgainstDefaults rejects a 404 or 500 signature that a bare 404 or kgateway's
// replacement response could also meet.
func (s Signature) checkAgainstDefaults() string {
	if s.Status != 404 && s.Status != 500 {
		return ""
	}
	if s.BodyContains != "" && !strings.Contains(replacementBody, s.BodyContains) {
		return ""
	}
	for k := range s.Headers {
		if !defaultHeaders[k] {
			return ""
		}
	}
	return fmt.Sprintf("status %d needs a header or body condition that a bare 404 and the replacement response do not meet", s.Status)
}

// orderedKinds are the kinds creationOrder accepts in v1alpha1.
var orderedKinds = []string{"HTTPRoute"}

// unknownOrderKinds returns the creationOrder entries whose kind this loader
// does not order, as field paths. A newer loader may order them, so the case
// is skipped, not rejected (D-023, D-034).
func unknownOrderKinds(groups [][]string) []string {
	var out []string
	for i, g := range groups {
		for j, s := range g {
			if kind, _, _ := strings.Cut(s, "/"); !slices.Contains(orderedKinds, kind) {
				out = append(out, fmt.Sprintf("creationOrder[%d][%d]: %q", i, j, kind))
			}
		}
	}
	return out
}

// checkCreationOrder applies check 8. Entries are "Kind/namespace/name"; the
// schema checks their form, and a case with a kind outside [orderedKinds] is
// skipped before this runs.
func (b *builder) checkCreationOrder() {
	if b.raw.CreationOrder == nil {
		return
	}
	seen := map[KindRef]bool{}
	for i, group := range b.raw.CreationOrder {
		var refs []KindRef
		for j, s := range group {
			field := fmt.Sprintf("creationOrder[%d][%d]", i, j)
			kind, rest, _ := strings.Cut(s, "/")
			ns, name, _ := strings.Cut(rest, "/")
			ref := KindRef{Kind: kind, ObjectRef: ObjectRef{Namespace: ns, Name: name}}
			switch {
			case b.routes[ref.ObjectRef] == nil:
				b.errs.add(8, field, fmt.Sprintf("%s is not in the case", s))
			case seen[ref]:
				b.errs.add(8, field, fmt.Sprintf("%s is named twice", s))
			}
			seen[ref] = true
			refs = append(refs, ref)
		}
		b.out.CreationOrder = append(b.out.CreationOrder, refs)
	}
	for _, ref := range b.routeOrder {
		if r := (KindRef{Kind: "HTTPRoute", ObjectRef: ref}); !seen[r] {
			b.errs.add(8, "creationOrder", fmt.Sprintf("%s is missing; a case with creationOrder lists every HTTPRoute", r))
		}
	}
}

// checkSettings applies check 9. It runs before the unknown-key skip, so those
// rejections are never masked.
func checkSettings(errs *caseErrors, s map[string]string) {
	for _, k := range slices.Sorted(maps.Keys(s)) {
		if k == runnerSetting {
			errs.add(9, "settings."+k, "the runner sets this key; a case must not")
			continue
		}
		allowed, ok := settingsAllowList[k]
		if ok && !slices.Contains(allowed, s[k]) {
			errs.add(9, "settings."+k, fmt.Sprintf("value %q is not one of %s", s[k], strings.Join(allowed, ", ")))
		}
	}
}

// unknownSettings returns the KGW_* keys this loader does not know, as field paths.
// A newer loader may know them, so the case is skipped, not rejected.
func unknownSettings(s map[string]string) []string {
	var out []string
	for _, k := range slices.Sorted(maps.Keys(s)) {
		if _, ok := settingsAllowList[k]; !ok && k != runnerSetting {
			out = append(out, "settings."+k)
		}
	}
	return out
}

// lowerHeaders lower-cases header names and rejects names that differ only by case.
func (b *builder) lowerHeaders(field string, h map[string]string) map[string]string {
	out := map[string]string{}
	for _, k := range slices.Sorted(maps.Keys(h)) {
		lk := strings.ToLower(k)
		if _, dup := out[lk]; dup {
			b.errs.add(0, field+"."+k, "header names differ only by case")
		}
		out[lk] = h[k]
	}
	return out
}

// profileName names the install a settings map needs: "default" when empty, a
// design name such as "weighted" when one fits, else the sorted KEY=value pairs.
func profileName(s map[string]string) string {
	if len(s) == 0 {
		return DefaultProfile
	}
	for name, p := range namedProfiles {
		if maps.Equal(p, s) {
			return name
		}
	}
	var parts []string
	for _, k := range slices.Sorted(maps.Keys(s)) {
		parts = append(parts, k+"="+s[k])
	}
	return strings.Join(parts, ",")
}

// buildRequests applies checks 2, 5, 7, 10 and 11 to each request.
func (b *builder) buildRequests() {
	names := map[string]bool{}
	for i, rr := range b.raw.Requests {
		field := fmt.Sprintf("requests[%d]", i)
		if names[rr.Name] {
			b.errs.add(0, field+".name", fmt.Sprintf("request %q is defined twice", rr.Name))
		}
		names[rr.Name] = true
		q := rr.Request
		req := &Request{
			Name: rr.Name, Port: q.Port, Host: q.Host, Method: q.Method, Path: q.Path,
			Headers: q.Headers, Scheme: q.Scheme, Control: rr.Control, rng: b.raw.Kgateway,
		}
		if req.Method == "" {
			req.Method = "GET"
		}
		if req.Scheme == "" {
			req.Scheme = "http"
		}
		for k := range b.lowerHeaders(field+".request.headers", q.Headers) {
			if strings.HasPrefix(k, chainHeaderPrefix) {
				b.errs.add(0, field+".request.headers."+k, "headers starting with x-rc-via- are reserved for chain evidence")
			}
		}
		gw := b.requestGateway(field, q.Gateway)
		if gw != nil {
			req.Gateway = gw.obj.ref
		}
		ep, _, _ := strings.Cut(echoPath(q.Path), "?")
		for _, p := range reservedPathPrefixes {
			// A bare subtree root ("/status") gets a redirect to "/status/" from the echo.
			if strings.HasPrefix(ep, p) || ep == strings.TrimSuffix(p, "/") {
				b.errs.add(10, field+".request.path", fmt.Sprintf("paths starting with %s are answered by the echo image", p))
			}
		}
		req.expect = b.expectation(field+".expect", req, gw, rr.Expect)
		seen := map[string]int{}
		for j, o := range rr.Overrides {
			of := fmt.Sprintf("%s.overrides[%d]", field, j)
			for _, m := range o.Minors {
				if prev, dup := seen[m]; dup {
					b.errs.add(11, of+".minors", fmt.Sprintf("minor %s is also named by overrides[%d]", m, prev))
				}
				seen[m] = j
				if !b.raw.Kgateway.contains(m) {
					b.errs.add(11, of+".minors", fmt.Sprintf("minor %s is outside the case's range", m))
				}
			}
			e := b.expectation(of+".expect", req, gw, o.Expect)
			e.Minors, e.Reason = o.Minors, o.Reason
			req.overrides = append(req.overrides, e)
		}
		b.out.Requests = append(b.out.Requests, req)
	}
}

// requestGateway resolves the request's Gateway, part of check 2.
func (b *builder) requestGateway(field string, r *rawRef) *gateway {
	if r == nil {
		if len(b.gateways) == 1 {
			return b.gateways[0]
		}
		return nil
	}
	for _, gw := range b.gateways {
		if gw.obj.ref == ObjectRef(*r) {
			return gw
		}
	}
	b.errs.add(2, field+".request.gateway", fmt.Sprintf("Gateway %s is not in the case", ObjectRef(*r)))
	return nil
}

// expectation resolves one expectation, applies checks 5 and 7, and sets the evidence.
func (b *builder) expectation(field string, req *Request, gw *gateway, re rawExpect) Expectation {
	e := Expectation{Outcome: Outcome(re.Outcome), Note: re.Note, Evidence: Evidence{Outcome: EvidenceProven}}
	if re.Unprovable != nil {
		e.Unprovable = re.Unprovable.Reason
	}
	var ru *rule
	var rt *route
	if re.Route != nil {
		var ok bool
		if rt, ok = b.route(7, field+".route", *re.Route); ok {
			e.Route = &rt.obj.ref
			if re.Rule != nil {
				if ru, ok = b.resolveRule(7, field+".rule", rt, *re.Rule); ok {
					e.Rule = &RuleRef{Index: ru.index, Name: ru.name}
				}
			}
		}
	}
	if ru != nil && e.Outcome == OutcomeMatch && ru.kind == ruleDelegating {
		b.errs.add(7, field+".rule", "the rule delegates and emits no route of its own")
	}

	// Check 5: unprovable exactly where the loader finds a shared marker.
	needs := ""
	if ru != nil && e.Outcome == OutcomeMatch && ru.kind == ruleForwarding {
		needs = b.ambiguous[ruleKey{rt.obj.ref, ru.index}]
	}
	switch {
	case needs != "" && e.Unprovable == "":
		b.errs.add(5, field+".unprovable", fmt.Sprintf("evidence is ambiguous (%s); declare unprovable", needs))
	case needs == "" && e.Unprovable != "":
		b.errs.add(5, field+".unprovable", "evidence is unique; unprovable is not allowed")
	}

	backends := re.Backends
	if re.Backend != nil {
		backends = []rawBackend{*re.Backend}
	}
	for k, bk := range backends {
		sp := ServicePort(bk)
		bf := field + ".backend"
		if re.Backend == nil {
			bf = fmt.Sprintf("%s.backends[%d]", field, k)
		}
		if ru != nil && !slices.Contains(ru.services, sp) {
			b.errs.add(7, bf, fmt.Sprintf("Service %s/%s port %d is not referenced by the expected rule", sp.Namespace, sp.Name, sp.Port))
		}
		e.Backends = append(e.Backends, sp)
	}
	if re.Listener != nil {
		e.Listener = re.Listener.Name
		if gw != nil {
			i := slices.IndexFunc(gw.listeners, func(l listener) bool { return l.name == e.Listener })
			switch {
			case i < 0:
				b.errs.add(7, field+".listener.name", fmt.Sprintf("Gateway %s has no listener %q", gw.obj.ref, e.Listener))
			case gw.listeners[i].port != req.Port:
				b.errs.add(7, field+".listener.name", fmt.Sprintf("listener %q is on port %d, not the request's port %d", e.Listener, gw.listeners[i].port, req.Port))
			}
		}
	}
	if len(re.Chain) > 0 {
		e.Chain = b.chain(field+".chain", re.Chain, e.Route)
	}

	switch {
	case e.Unprovable != "":
		// The runner checks only the outcome of an unprovable request (§6.4).
		e.Evidence = Evidence{Outcome: EvidenceProven}
		if e.Route != nil {
			e.Evidence.Route, e.Evidence.Rule = EvidenceDeclared, EvidenceDeclared
		}
		if len(e.Backends) > 0 {
			e.Evidence.Backend = EvidenceDeclared
		}
		if e.Listener != "" {
			e.Evidence.Listener = EvidenceDeclared
		}
		if len(e.Chain) > 0 {
			e.Evidence.Chain = EvidenceDeclared
		}
		return e
	case e.Outcome == OutcomeMatch && ru != nil && ru.kind == ruleNonForwarding:
		e.Evidence.Route, e.Evidence.Rule = EvidenceIdentifiedByResponse, EvidenceIdentifiedByResponse
	case e.Outcome == OutcomeMatch:
		e.Evidence.Route, e.Evidence.Rule = EvidenceProven, EvidenceProven
	case e.Route != nil:
		e.Evidence.Route, e.Evidence.Rule = EvidenceDeclared, EvidenceDeclared
	}
	if len(e.Backends) > 0 {
		e.Evidence.Backend = EvidenceProven
	}
	if e.Listener != "" {
		e.Evidence.Listener = EvidenceDeclared
	}
	if len(e.Chain) > 0 {
		e.Evidence.Chain = EvidenceDeclared
		if b.out.HasFeature(featureChainEvidence) {
			e.Evidence.Chain = EvidenceProvenByHeader
			// Only an echo reflects the parent rules' headers.
			if e.Outcome != OutcomeMatch || ru == nil || ru.kind != ruleForwarding {
				b.errs.add(0, field+".chain", "with chain-evidence the expected rule must forward to an echo backend, which reflects the evidence headers")
			}
		}
	}
	return e
}

const featureChainEvidence = "chain-evidence"

// chain resolves a delegation chain (check 7). With the chain-evidence feature it
// also needs an eligible chain whose parent entries name rules that add their
// x-rc-via header (§6.5, D-028).
func (b *builder) chain(field string, chain []string, leaf *ObjectRef) []ChainEntry {
	evidence := b.out.HasFeature(featureChainEvidence)
	out := make([]ChainEntry, len(chain))
	routes := make([]*route, len(chain))
	for i, s := range chain {
		ef := fmt.Sprintf("%s[%d]", field, i)
		ns, rest, _ := strings.Cut(s, "/")
		name, idx, named := strings.Cut(rest, "#")
		out[i].Route = ObjectRef{Namespace: ns, Name: name}
		rt, ok := b.routes[out[i].Route]
		if !ok {
			b.errs.add(7, ef, fmt.Sprintf("HTTPRoute %s/%s is not in the case", ns, name))
			continue
		}
		routes[i] = rt
		last := i == len(chain)-1
		switch {
		case named && last:
			b.errs.add(7, ef, "the last entry is the matched route; name its rule in rule, not here")
		case named:
			n, _ := strconv.Atoi(idx)
			if n >= len(rt.rules) {
				b.errs.add(7, ef, fmt.Sprintf("route %s has %d rules", rt.obj.ref, len(rt.rules)))
				continue
			}
			out[i].Rule = &RuleRef{Index: n, Name: rt.rules[n].name}
		case !last && evidence:
			b.errs.add(7, ef, "with chain-evidence every parent entry names its rule as namespace/name#index")
		}
	}
	for i := 0; i+1 < len(chain); i++ {
		if routes[i] != nil && routes[i+1] != nil {
			b.checkLink(fmt.Sprintf("%s[%d]", field, i), routes[i], out[i].Rule, routes[i+1], &out[i])
		}
	}
	if leaf != nil && out[len(out)-1].Route != *leaf {
		b.errs.add(7, field, fmt.Sprintf("the chain ends at %s, not at the expected route %s", out[len(out)-1].Route, *leaf))
	}
	if evidence && !b.chainEligible(routes) {
		b.errs.add(0, field, "chain-evidence needs more than one delegation level, or a child that several parent rules select")
	}
	return out
}

// checkLink checks that the parent (or its named rule) delegates to the child and,
// with chain-evidence, that the named rule adds its evidence header.
func (b *builder) checkLink(field string, parent *route, named *RuleRef, child *route, entry *ChainEntry) {
	if named != nil {
		ru := parent.rules[named.Index]
		if ru.kind != ruleDelegating || !ru.delegatesTo(child) {
			b.errs.add(7, field, fmt.Sprintf("rule %d of %s does not delegate to %s", named.Index, parent.obj.ref, child.obj.ref))
			return
		}
		if b.out.HasFeature(featureChainEvidence) {
			h := chainHeader(parent.obj.ref, ru.index)
			entry.Header = h
			if ru.headers[h] != "1" {
				b.errs.add(0, fmt.Sprintf("%s spec.rules[%d]", parent.obj.field, ru.index),
					fmt.Sprintf("chain-evidence needs a RequestHeaderModifier that adds %s: \"1\"", h))
			}
		}
		return
	}
	if !slices.ContainsFunc(parent.rules, func(ru *rule) bool { return ru.kind == ruleDelegating && ru.delegatesTo(child) }) {
		b.errs.add(7, field, fmt.Sprintf("no rule of %s delegates to %s", parent.obj.ref, child.obj.ref))
	}
}

// chainEligible reports whether a chain may use chain evidence (D-027, D-028): more
// than one delegation level, or a child that more than one parent rule selects.
func (b *builder) chainEligible(chain []*route) bool {
	if len(chain) > 2 {
		return true
	}
	for _, child := range chain[1:] {
		if child == nil {
			continue
		}
		n := 0
		for _, ref := range b.routeOrder {
			for _, ru := range b.routes[ref].rules {
				if ru.kind == ruleDelegating && ru.delegatesTo(child) {
					n++
				}
			}
		}
		if n > 1 {
			return true
		}
	}
	return false
}

// checkEvidenceHeaders rejects, in a chain-evidence case, any rule that adds an
// x-rc-via-* header other than its own, so the header proves which rule ran.
func (b *builder) checkEvidenceHeaders() {
	if !b.out.HasFeature(featureChainEvidence) {
		return
	}
	for _, ref := range b.routeOrder {
		rt := b.routes[ref]
		for _, ru := range rt.rules {
			own := chainHeader(ref, ru.index)
			for _, h := range slices.Sorted(maps.Keys(ru.headers)) {
				if strings.HasPrefix(h, chainHeaderPrefix) && h != own {
					b.errs.add(0, fmt.Sprintf("%s spec.rules[%d]", rt.obj.field, ru.index),
						fmt.Sprintf("adds %s, but a rule may add only its own evidence header %s", h, own))
				}
			}
		}
	}
}

// chainHeader is the header a delegating parent rule adds for chain evidence (§6.5).
// Namespaces have no dots, so two rules never share a header.
func chainHeader(route ObjectRef, index int) string {
	return fmt.Sprintf("%s%s.%s.%d", chainHeaderPrefix, route.Namespace, route.Name, index)
}

// checkControls applies check 12 per minor: wherever a request expects no-match,
// its control must expect match on the same minor.
func (b *builder) checkControls() {
	byName := map[string]*Request{}
	for _, r := range b.out.Requests {
		byName[r.Name] = r
	}
	noFallthrough := b.out.HasFeature("no-fallthrough")
	for i, r := range b.out.Requests {
		field := fmt.Sprintf("requests[%d].control", i)
		c, ok := byName[r.Control]
		if r.Control != "" && (!ok || c == r) {
			b.errs.add(12, field, fmt.Sprintf("control %q is not another request in this case", r.Control))
			continue
		}
		for _, m := range b.representativeMinors(r, c) {
			e, _ := r.Expectation(m)
			if e.Outcome != OutcomeNoMatch {
				continue
			}
			if c == nil {
				if noFallthrough {
					b.errs.add(12, field, fmt.Sprintf("a no-match request in a no-fallthrough case needs a control (minor %s)", m))
					break
				}
				continue
			}
			if ce, _ := c.Expectation(m); ce.Outcome != OutcomeMatch {
				b.errs.add(12, field, fmt.Sprintf("control %q is not a match request on minor %s", r.Control, m))
				break
			}
		}
	}
}

// representativeMinors returns one minor per distinct pair of effective
// expectations of r and c: the case's min, each override minor, and the minor
// after each override minor, all within range.
func (b *builder) representativeMinors(r, c *Request) []string {
	rng := b.raw.Kgateway
	cands := []string{rng.Min}
	for _, req := range []*Request{r, c} {
		if req == nil {
			continue
		}
		for _, o := range req.overrides {
			for _, m := range o.Minors {
				major, minor, _ := parseMinor(m)
				cands = append(cands, m, fmt.Sprintf("%d.%d", major, minor+1))
			}
		}
	}
	var out []string
	for _, m := range cands {
		if rng.contains(m) && !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	return out
}

// buildObjects assembles the object set with synthetic timestamps (§4.4, §6.1).
func (b *builder) buildObjects() {
	before := syntheticT0.Add(-time.Second)
	routeTime := map[ObjectRef]time.Time{}
	for _, ref := range b.routeOrder {
		routeTime[ref] = syntheticT0
	}
	for i, group := range b.out.CreationOrder {
		for _, ref := range group {
			routeTime[ref.ObjectRef] = syntheticT0.Add(time.Duration(i) * time.Second)
		}
	}

	namespaces := map[string]bool{}
	defined := map[string]bool{}
	for _, o := range b.objects {
		if o.kind == "Namespace" {
			defined[o.ref.Name] = true
		} else {
			namespaces[o.ref.Namespace] = true
		}
	}
	for _, m := range b.markers {
		namespaces[m.Namespace] = true
	}
	var objs []Object
	for _, ns := range slices.Sorted(maps.Keys(namespaces)) {
		if defined[ns] {
			continue
		}
		objs = append(objs, newObject("v1", "Namespace", ObjectRef{Name: ns}, OriginNamespace, before, nil))
	}
	for _, o := range b.objects {
		ts := before
		if t, ok := routeTime[o.ref]; ok && o.kind == "HTTPRoute" && o.group() == gatewayAPIGroup {
			ts = t
		}
		obj := newObject(o.apiVersion, o.kind, o.ref, OriginResource, ts, o.content)
		obj.File = o.file
		objs = append(objs, obj)
	}
	for _, m := range b.markers {
		obj := newObject("v1", "Service", ObjectRef{Namespace: m.Namespace, Name: m.Name}, OriginMarker, before, map[string]any{
			"spec": map[string]any{
				"selector": map[string]any{EchoLabelKey: EchoLabelValue},
				"ports": []any{map[string]any{
					"name": "http", "protocol": "TCP", "port": int64(m.Port), "targetPort": int64(m.TargetPort),
				}},
			},
		})
		objs = append(objs, obj)
	}
	b.out.Objects = objs
}

// newObject builds an Object and writes apiVersion, kind and metadata into its content.
func newObject(apiVersion, kind string, ref ObjectRef, origin Origin, ts time.Time, content map[string]any) Object {
	if content == nil {
		content = map[string]any{}
	}
	content["apiVersion"], content["kind"] = apiVersion, kind
	meta, _ := content["metadata"].(map[string]any)
	if meta == nil {
		meta = map[string]any{"name": ref.Name}
		if ref.Namespace != "" {
			meta["namespace"] = ref.Namespace
		}
		content["metadata"] = meta
	}
	meta["creationTimestamp"] = ts.Format(time.RFC3339)
	return Object{
		APIVersion: apiVersion, Kind: kind, Namespace: ref.Namespace, Name: ref.Name,
		Origin: origin, CreationTimestamp: ts, Content: content,
	}
}
