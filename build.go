package routeconformance

import (
	"fmt"
	"io/fs"
	"maps"
	"slices"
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
	"KGW_VALIDATION_MODE":           {"STANDARD", "STRICT"},
}

// namedProfiles maps settings to the profile names the design uses.
var namedProfiles = map[string]map[string]string{
	"weighted": {"KGW_WEIGHTED_ROUTE_PRECEDENCE": "true"},
}

// reservedPathPrefixes are answered by the echo image itself.
var reservedPathPrefixes = []string{"/health", "/status/", "/ws"}

// maxMarkersPerNamespace caps the echo containers of one Pod (design §6.2).
const maxMarkersPerNamespace = 30

// markerPortBase is the first echo container port of a namespace.
const markerPortBase = 3000

// syntheticT0 is the creation time of the first createOrder group.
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
	b.checkGateways()
	b.deriveMarkers()
	b.checkNonForwarding()
	b.checkCreateOrder()
	cs.Profile = b.checkSettings()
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
		sig := Signature{Status: nf.Signature.Status, BodyContains: nf.Signature.BodyContains, Headers: map[string]string{}}
		for k, v := range nf.Signature.Headers {
			sig.Headers[strings.ToLower(k)] = v
		}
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

// conditions returns the signature as a set of conditions.
func (s Signature) conditions() map[string]bool {
	c := map[string]bool{fmt.Sprintf("status=%d", s.Status): true}
	for k, v := range s.Headers {
		c["header:"+k+"="+v] = true
	}
	if s.BodyContains != "" {
		c["body~"+s.BodyContains] = true
	}
	return c
}

// overlaps reports whether one signature's conditions are a subset of the other's.
func (s Signature) overlaps(o Signature) bool {
	subset := func(a, c map[string]bool) bool {
		for k := range a {
			if !c[k] {
				return false
			}
		}
		return true
	}
	a, c := s.conditions(), o.conditions()
	return subset(a, c) || subset(c, a)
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

// checkCreateOrder applies check 8.
func (b *builder) checkCreateOrder() {
	if b.raw.CreateOrder == nil {
		return
	}
	seen := map[ObjectRef]bool{}
	for i, group := range b.raw.CreateOrder {
		var refs []ObjectRef
		for j, s := range group {
			field := fmt.Sprintf("createOrder[%d][%d]", i, j)
			ns, name, _ := strings.Cut(s, "/")
			ref := ObjectRef{Namespace: ns, Name: name}
			switch {
			case b.routes[ref] == nil:
				b.errs.add(8, field, fmt.Sprintf("HTTPRoute %s is not in the case", s))
			case seen[ref]:
				b.errs.add(8, field, fmt.Sprintf("HTTPRoute %s is named twice", s))
			}
			seen[ref] = true
			refs = append(refs, ref)
		}
		b.out.CreateOrder = append(b.out.CreateOrder, refs)
	}
	for _, ref := range b.routeOrder {
		if !seen[ref] {
			b.errs.add(8, "createOrder", fmt.Sprintf("HTTPRoute %s is missing; a case with createOrder lists every HTTPRoute", ref))
		}
	}
}

// checkSettings applies check 9 and returns the case's profile name.
func (b *builder) checkSettings() string {
	s := b.raw.Settings
	for _, k := range slices.Sorted(maps.Keys(s)) {
		allowed, ok := settingsAllowList[k]
		if !ok {
			b.errs.add(9, "settings."+k, "not in the settings allow-list")
			continue
		}
		if !slices.Contains(allowed, s[k]) {
			b.errs.add(9, "settings."+k, fmt.Sprintf("value %q is not one of %s", s[k], strings.Join(allowed, ", ")))
		}
	}
	return profileName(s)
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
		gw := b.requestGateway(field, q.Gateway)
		if gw != nil {
			req.Gateway = gw.obj.ref
		}
		for _, p := range reservedPathPrefixes {
			if strings.HasPrefix(q.Path, p) {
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
	case e.Outcome == OutcomeMatch && ru != nil && ru.kind == ruleNonForwarding:
		e.Evidence.Route, e.Evidence.Rule = EvidenceIdentifiedByResponse, EvidenceIdentifiedByResponse
	case e.Outcome == OutcomeMatch && e.Unprovable == "":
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
		if b.out.HasFeature("chain-evidence") {
			e.Evidence.Chain = EvidenceProvenByHeader
		}
	}
	return e
}

// chain resolves a delegation chain (check 7) and, with the chain-evidence feature,
// requires each parent rule on it to add its x-rc-via header (§6.5).
func (b *builder) chain(field string, chain []string, leaf *ObjectRef) []ObjectRef {
	var out []ObjectRef
	var prev *route
	for i, s := range chain {
		ns, name, _ := strings.Cut(s, "/")
		ref := ObjectRef{Namespace: ns, Name: name}
		out = append(out, ref)
		rt, ok := b.routes[ref]
		if !ok {
			b.errs.add(7, fmt.Sprintf("%s[%d]", field, i), fmt.Sprintf("HTTPRoute %s is not in the case", s))
			prev = nil
			continue
		}
		if prev != nil {
			b.checkLink(fmt.Sprintf("%s[%d]", field, i), prev, rt)
		}
		prev = rt
	}
	if leaf != nil && out[len(out)-1] != *leaf {
		b.errs.add(7, field, fmt.Sprintf("the chain ends at %s, not at the expected route %s", out[len(out)-1], *leaf))
	}
	return out
}

func (b *builder) checkLink(field string, parent, child *route) {
	found := false
	for _, ru := range parent.rules {
		if ru.kind != ruleDelegating || !ru.delegatesTo(child) {
			continue
		}
		found = true
		if !b.out.HasFeature("chain-evidence") {
			continue
		}
		h := chainHeader(parent.obj.ref, ru.index)
		if ru.headers[h] != "1" {
			b.errs.add(0, fmt.Sprintf("%s spec.rules[%d]", parent.obj.field, ru.index),
				fmt.Sprintf("chain-evidence needs a RequestHeaderModifier that adds %s: \"1\"", h))
		}
	}
	if !found {
		b.errs.add(7, field, fmt.Sprintf("no rule of %s delegates to %s", parent.obj.ref, child.obj.ref))
	}
}

// chainHeader is the header a delegating parent rule adds for chain evidence (§6.5).
func chainHeader(route ObjectRef, index int) string {
	return fmt.Sprintf("x-rc-via-%s-%s-%d", route.Namespace, route.Name, index)
}

// checkControls applies check 12 and checks that every control names a match request.
func (b *builder) checkControls() {
	byName := map[string]*Request{}
	for _, r := range b.out.Requests {
		byName[r.Name] = r
	}
	noFallthrough := b.out.HasFeature("no-fallthrough")
	for i, r := range b.out.Requests {
		field := fmt.Sprintf("requests[%d].control", i)
		if r.Control == "" {
			if noFallthrough && slices.ContainsFunc(r.all(), func(e Expectation) bool { return e.Outcome == OutcomeNoMatch }) {
				b.errs.add(12, field, "a no-match request in a no-fallthrough case needs a control")
			}
			continue
		}
		c, ok := byName[r.Control]
		if !ok || c == r || slices.ContainsFunc(c.all(), func(e Expectation) bool { return e.Outcome != OutcomeMatch }) {
			b.errs.add(12, field, fmt.Sprintf("control %q is not a match request in this case", r.Control))
		}
	}
}

// all returns the base expectation and every override.
func (r *Request) all() []Expectation {
	return append([]Expectation{r.expect}, r.overrides...)
}

// buildObjects assembles the object set with synthetic timestamps (§4.4, §6.1).
func (b *builder) buildObjects() {
	before := syntheticT0.Add(-time.Second)
	routeTime := map[ObjectRef]time.Time{}
	for _, ref := range b.routeOrder {
		routeTime[ref] = syntheticT0
	}
	for i, group := range b.out.CreateOrder {
		for _, ref := range group {
			routeTime[ref] = syntheticT0.Add(time.Duration(i) * time.Second)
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
					"name": "http", "protocol": "TCP", "port": m.Port, "targetPort": m.TargetPort,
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
