package routeconformance

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// designExample is the example of design §4.3, unchanged.
const designExample = `
schemaVersion: v1alpha1
name: delegation-matcher-inheritance
description: A child rule inherits the parent's path prefix and header match when inheritance is on.
source: {repo: kgateway-dev/kgateway, path: test/e2e/features/route_delegation/testdata/matcher_inheritance.yaml, ref: v2.5.2}
kgateway: {min: "2.3"}
features: [delegation, matcher-inheritance]
resources: [gateway.yaml, routes.yaml]
requests:
  - name: inherited-header
    request: {port: 8080, host: example.com, path: /anything/team1/foo, headers: {x-team: one}}
    expect:
      outcome: match
      route: {namespace: team1, name: svc1}
      rule: {index: 0}
      backend: {namespace: team1, name: svc1-r0, port: 8000}
      chain: [infra/root, team1/svc1]
  - name: header-missing
    request: {port: 8080, host: example.com, path: /anything/team1/foo}
    expect: {outcome: no-match}
`

func TestSchema(t *testing.T) {
	tests := []struct {
		name        string
		edit        func(string) string
		wantUnknown []string
		wantInvalid string // substring of the first invalid error
		wantForbid  bool
	}{
		{name: "design example", edit: func(s string) string { return s }},
		{
			name:        "unknown field next to a missing one",
			edit:        func(s string) string { return strings.Replace(s, "description: A child", "note: A child", 1) },
			wantUnknown: []string{"note"},
			wantInvalid: "missing property 'description'",
		},
		{
			name: "missing required field only",
			edit: func(s string) string {
				return strings.Replace(s, "description: A child rule inherits the parent's path prefix and header match when inheritance is on.\n", "", 1)
			},
			wantInvalid: `(case): missing property 'description'`,
		},
		{
			name: "unknown field",
			edit: func(s string) string {
				return strings.Replace(s, "host: example.com, path: /anything/team1/foo}", "host: example.com, path: /anything/team1/foo, sni: x}", 1)
			},
			wantUnknown: []string{"requests[1].request.sni"},
		},
		{
			name: "method HEAD",
			edit: func(s string) string {
				return strings.Replace(s, "{port: 8080, host", "{method: HEAD, port: 8080, host", 1)
			},
			wantInvalid: `requests[0].request.method: value "HEAD" is not allowed in v1alpha1`,
			wantForbid:  true,
		},
		{
			name: "unknown enum value",
			edit: func(s string) string {
				return strings.Replace(s, "{port: 8080, host", "{scheme: https, port: 8080, host", 1)
			},
			wantUnknown: []string{`requests[0].request.scheme: "https"`},
		},
		{
			name:        "enum value of the wrong type",
			edit:        func(s string) string { return strings.Replace(s, "outcome: no-match", "outcome: 3", 1) },
			wantInvalid: "requests[1].expect.outcome",
		},
		{
			name: "newer schemaVersion",
			edit: func(s string) string {
				return strings.Replace(s, "schemaVersion: v1alpha1", "schemaVersion: v1alpha2", 1)
			},
			wantUnknown: []string{`schemaVersion: "v1alpha2"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := validateSchema("c", decodeYAML(t, tt.edit(designExample)))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(res.unknown, tt.wantUnknown) {
				t.Errorf("unknown = %q, want %q", res.unknown, tt.wantUnknown)
			}
			if res.forbidden != tt.wantForbid {
				t.Errorf("forbidden = %v, want %v", res.forbidden, tt.wantForbid)
			}
			switch {
			case tt.wantInvalid == "" && len(res.invalid) > 0:
				t.Errorf("unexpected invalid: %v", res.invalid)
			case tt.wantInvalid != "" && (len(res.invalid) == 0 || !strings.Contains(res.invalid[0].Error(), tt.wantInvalid)):
				t.Errorf("invalid = %v, want one containing %q", res.invalid, tt.wantInvalid)
			}
		})
	}
}

// TestSchemaRejectsHEADCase checks that a HEAD request fails the load rather than
// being skipped, even next to an unknown field.
func TestSchemaRejectsHEADCase(t *testing.T) {
	fsys := fixtureFS(t, "base.txtar")
	fsys["cases/base/case.yaml"].Data = []byte(strings.Replace(string(fsys["cases/base/case.yaml"].Data),
		"{port: 8080, host: example.com, path: /zzz}", "{method: HEAD, port: 8080, host: example.com, path: /zzz, sni: x}", 1))
	_, err := LoadFS(fsys)
	if err == nil || !strings.Contains(err.Error(), `case "base": requests[1].request.method: value "HEAD" is not allowed`) {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadEmbedded(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Skipped()) != 0 {
		t.Errorf("the embedded corpus has skipped cases: %v", c.Skipped())
	}
}

func TestBaseFixtureLoads(t *testing.T) {
	c := mustLoad(t, "base.txtar")
	if got := len(c.Cases()); got != 1 {
		t.Fatalf("cases = %d, want 1", got)
	}
}

// TestChecks loads one negative fixture per loader check of design §4.5.
func TestChecks(t *testing.T) {
	tests := []struct {
		fixture string
		check   int
		field   string
		message string
	}{
		{"01-cluster-scoped.txtar", 1, "gateway.yaml: GatewayClass kgateway", "cluster-scoped"},
		{"01-gateway-class.txtar", 1, "gateway.yaml: Gateway infra/gw spec.gatewayClassName", `"example-gateway-class" is not "kgateway"`},
		{"02-two-gateways.txtar", 2, "resources", "want exactly one Gateway, found 2"},
		{"02-unknown-gateway.txtar", 2, "requests[0].request.gateway", "Gateway infra/other is not in the case"},
		{"03-backend-port.txtar", 3, "routes.yaml: HTTPRoute infra/exact spec.rules[0].backendRefs[0].port", "needs a port"},
		{"03-marker-two-ports.txtar", 3, "routes.yaml: HTTPRoute infra/exact spec.rules[0].backendRefs", "infra/prefix-r0 is used with ports 8000 and 9000"},
		{"04-non-forwarding-missing.txtar", 4, "routes.yaml: HTTPRoute infra/exact spec.rules[1]", "missing from nonForwarding"},
		{"05-unprovable-missing.txtar", 5, "requests[0].expect.unprovable", "declare unprovable"},
		{"05-unprovable-unique.txtar", 5, "requests[0].expect.unprovable", "evidence is unique"},
		{"06-signatures-overlap.txtar", 6, "nonForwarding[1].signature", "overlaps the signature of nonForwarding[0]"},
		{"06-bare-404.txtar", 6, "nonForwarding[0].signature", "status 404 needs a header or body condition"},
		{"07-rule-out-of-range.txtar", 7, "requests[0].expect.rule.index", "route infra/prefix has 1 rules"},
		{"07-backend-not-on-rule.txtar", 7, "requests[0].expect.backend", "infra/exact-r0 port 8000 is not referenced by the expected rule"},
		{"08-create-order-missing.txtar", 8, "createOrder", "HTTPRoute infra/exact is missing"},
		{"09-settings.txtar", 9, "settings.KGW_ENABLE_ROUTE_SOURCE_METADATA", "not in the settings allow-list"},
		{"10-reserved-path.txtar", 10, "requests[0].request.path", "/status/"},
		{"11-override-overlap.txtar", 11, "requests[0].overrides[1].minors", "minor 2.5 is also named by overrides[0]"},
		{"11-override-out-of-range.txtar", 11, "requests[0].overrides[0].minors", "minor 2.3 is outside the case's range"},
		{"11-override-no-reason.txtar", 0, "requests[0].overrides[0]", "missing property 'reason'"},
		{"12-control-missing.txtar", 12, "requests[1].control", "needs a control"},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			_, err := LoadFS(fixtureFS(t, "base.txtar", "checks/"+tt.fixture))
			if err == nil {
				t.Fatal("load succeeded, want a rejection")
			}
			var ce *CaseError
			if !errors.As(err, &ce) {
				t.Fatalf("err %v is not a CaseError", err)
			}
			if ce.Case != "base" || ce.Check != tt.check || ce.Field != tt.field || !strings.Contains(ce.Message, tt.message) {
				t.Fatalf("got %+v\nwant check %d, field %q, message containing %q\nall: %v", *ce, tt.check, tt.field, tt.message, err)
			}
			if !strings.Contains(err.Error(), `case "base"`) || !strings.Contains(err.Error(), tt.field) {
				t.Fatalf("message %q does not name the case and field", err)
			}
		})
	}
}

func TestMarkerCap(t *testing.T) {
	fsys := fixtureFS(t, "base.txtar")
	var routes strings.Builder
	routes.WriteString("apiVersion: gateway.networking.k8s.io/v1\nkind: HTTPRoute\nmetadata: {name: prefix, namespace: infra}\nspec:\n  rules:\n")
	for i := range 31 {
		fmt.Fprintf(&routes, "    - backendRefs: [{name: m%d, port: 8000}]\n", i)
	}
	fsys["cases/base/routes.yaml"] = &fstest.MapFile{Data: []byte(routes.String())}
	fsys["cases/base/case.yaml"].Data = []byte(strings.Replace(string(fsys["cases/base/case.yaml"].Data),
		"name: prefix-r0", "name: m0", 1))
	_, err := LoadFS(fsys)
	if err == nil || !strings.Contains(err.Error(), "namespace infra has 31 marker Services, more than 30") {
		t.Fatalf("err = %v", err)
	}
}

func TestNewerCasesSkipped(t *testing.T) {
	c := mustLoad(t, "base.txtar", "compat.txtar")
	want := []Skip{
		{Case: "newer-field", Fields: []string{"requests[0].request.sni"}},
		{Case: "newer-value", Fields: []string{`requests[0].request.scheme: "https"`}},
	}
	if !reflect.DeepEqual(c.Skipped(), want) {
		t.Fatalf("skipped = %+v, want %+v", c.Skipped(), want)
	}
	if got := c.Skipped()[0].Error(); got != `case "newer-field": needs a newer loader: requests[0].request.sni` {
		t.Errorf("skip message = %q", got)
	}
	if len(c.Cases()) != 1 || c.Cases()[0].Name != "base" {
		t.Fatalf("cases = %v, want only base", c.Cases())
	}
}

// TestObjectSet covers the derived Namespaces, marker Services and synthetic
// timestamps of a two-group createOrder case.
func TestObjectSet(t *testing.T) {
	cs := mustCase(t, mustLoad(t, "valid.txtar"), "create-order")
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	type row struct {
		kind, ns, name string
		origin         Origin
		ts             time.Time
	}
	var got []row
	for _, o := range cs.Objects {
		got = append(got, row{o.Kind, o.Namespace, o.Name, o.Origin, o.CreationTimestamp})
	}
	want := []row{
		{"Namespace", "", "apps", OriginNamespace, t0.Add(-time.Second)},
		{"Namespace", "", "infra", OriginResource, t0.Add(-time.Second)},
		{"Gateway", "infra", "gw", OriginResource, t0.Add(-time.Second)},
		{"HTTPRoute", "infra", "b-older", OriginResource, t0},
		{"HTTPRoute", "infra", "a-newer", OriginResource, t0.Add(time.Second)},
		{"ReferenceGrant", "apps", "from-infra", OriginResource, t0.Add(-time.Second)},
		{"Service", "apps", "newer-r0", OriginMarker, t0.Add(-time.Second)},
		{"Service", "apps", "older-r0", OriginMarker, t0.Add(-time.Second)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("objects:\n got %v\nwant %v", got, want)
	}
	wantMarkers := []Marker{
		{Namespace: "apps", Name: "newer-r0", Port: 8000, TargetPort: 3000},
		{Namespace: "apps", Name: "older-r0", Port: 8000, TargetPort: 3001},
	}
	if !reflect.DeepEqual(cs.Markers, wantMarkers) {
		t.Errorf("markers = %+v", cs.Markers)
	}
	svc := cs.Objects[7].Content
	wantSvc := map[string]any{
		"apiVersion": "v1", "kind": "Service",
		"metadata": map[string]any{"name": "older-r0", "namespace": "apps", "creationTimestamp": "2025-12-31T23:59:59Z"},
		"spec": map[string]any{
			"selector": map[string]any{"app.kubernetes.io/name": "route-conformance-echo"},
			"ports":    []any{map[string]any{"name": "http", "protocol": "TCP", "port": 8000, "targetPort": 3001}},
		},
	}
	if !reflect.DeepEqual(svc, wantSvc) {
		t.Errorf("marker Service content = %#v", svc)
	}
	route := cs.Objects[4].Content["metadata"].(map[string]any)
	if route["creationTimestamp"] != "2026-01-01T00:00:01Z" {
		t.Errorf("a-newer creationTimestamp = %v", route["creationTimestamp"])
	}
	if got := fmt.Sprint(cs.CreateOrder); got != "[[infra/b-older] [infra/a-newer]]" {
		t.Errorf("createOrder = %s", got)
	}
}

func TestEffectiveExpectation(t *testing.T) {
	cs := mustCase(t, mustLoad(t, "valid.txtar"), "per-minor")
	req := cs.Requests[0]
	for _, tt := range []struct {
		minor, route, ruleName, reason string
		ruleIndex                      int
	}{
		{"2.3", "infra/wildcard-long", "", "", 0},
		{"2.4", "infra/wildcard-long", "", "", 0},
		{"2.5", "infra/exact-short", "short", "Hostname specificity comes before path on 2.5.", 0},
	} {
		e, ok := req.Expectation(tt.minor)
		if !ok {
			t.Fatalf("%s: out of range", tt.minor)
		}
		if e.Route.String() != tt.route || e.Rule.Name != tt.ruleName || e.Rule.Index != tt.ruleIndex || e.Reason != tt.reason {
			t.Errorf("%s: got %s rule %+v reason %q", tt.minor, e.Route, *e.Rule, e.Reason)
		}
	}
	for _, minor := range []string{"2.2", "2.6", "x"} {
		if _, ok := req.Expectation(minor); ok {
			t.Errorf("%s: in range, want out of range", minor)
		}
	}
	// Overlapping overrides are rejected; see the 11-override-overlap fixture in TestChecks.
}

func TestEvidence(t *testing.T) {
	c := mustLoad(t, "valid.txtar")
	tests := []struct {
		caseName, request string
		want              Evidence
	}{
		{"delegation-matcher-inheritance", "inherited-header", Evidence{
			Outcome: EvidenceProven, Route: EvidenceProven, Rule: EvidenceProven, Backend: EvidenceProven, Chain: EvidenceDeclared}},
		{"delegation-matcher-inheritance", "header-missing", Evidence{Outcome: EvidenceProven}},
		{"create-order", "tie", Evidence{
			Outcome: EvidenceProven, Route: EvidenceProven, Rule: EvidenceProven, Backend: EvidenceProven, Listener: EvidenceDeclared}},
		{"evidence", "shared", Evidence{
			Outcome: EvidenceProven, Route: EvidenceDeclared, Rule: EvidenceDeclared, Backend: EvidenceProven}},
		{"evidence", "redirect", Evidence{
			Outcome: EvidenceProven, Route: EvidenceIdentifiedByResponse, Rule: EvidenceIdentifiedByResponse}},
		{"evidence", "weighted", Evidence{
			Outcome: EvidenceProven, Route: EvidenceProven, Rule: EvidenceProven, Backend: EvidenceProven}},
	}
	for _, tt := range tests {
		cs := mustCase(t, c, tt.caseName)
		var req *Request
		for _, r := range cs.Requests {
			if r.Name == tt.request {
				req = r
			}
		}
		e, _ := req.Expectation("2.5")
		if e.Evidence != tt.want {
			t.Errorf("%s/%s: evidence = %+v, want %+v", tt.caseName, tt.request, e.Evidence, tt.want)
		}
	}
	e, _ := mustCase(t, c, "evidence").Requests[2].Expectation("2.5")
	want := []ServicePort{{"infra", "w-a", 8000}, {"infra", "w-b", 8000}}
	if !reflect.DeepEqual(e.Backends, want) {
		t.Errorf("backends = %+v", e.Backends)
	}
}

func TestDefaultSelection(t *testing.T) {
	c := mustLoad(t, "valid.txtar")
	names := func(cs []*Case) []string {
		var out []string
		for _, x := range cs {
			out = append(out, x.Name)
		}
		return out
	}
	if got := names(c.Select("2.5", "")); !reflect.DeepEqual(got, []string{"create-order", "delegation-matcher-inheritance", "evidence", "per-minor"}) {
		t.Errorf("Select(2.5) = %v", got)
	}
	if got := names(c.Select("2.4", DefaultProfile)); !reflect.DeepEqual(got, []string{"per-minor"}) {
		t.Errorf("Select(2.4) = %v", got)
	}
	if got := c.Select("2.5", "weighted"); len(got) != 0 {
		t.Errorf("Select(2.5, weighted) = %v", names(got))
	}
	var listed []string
	for _, l := range c.List("2.5") {
		listed = append(listed, fmt.Sprintf("%s=%v", l.Case.Name, l.Verified))
	}
	want := []string{"create-order=true", "delegation-matcher-inheritance=true", "evidence=true", "per-minor=true", "unverified=false"}
	if !reflect.DeepEqual(listed, want) {
		t.Errorf("List(2.5) = %v", listed)
	}
}

func TestProfileName(t *testing.T) {
	for _, tt := range []struct {
		settings map[string]string
		want     string
	}{
		{nil, "default"},
		{map[string]string{"KGW_WEIGHTED_ROUTE_PRECEDENCE": "true"}, "weighted"},
		{map[string]string{"KGW_WEIGHTED_ROUTE_PRECEDENCE": "false", "KGW_VALIDATION_MODE": "STRICT"},
			"KGW_VALIDATION_MODE=STRICT,KGW_WEIGHTED_ROUTE_PRECEDENCE=false"},
	} {
		if got := profileName(tt.settings); got != tt.want {
			t.Errorf("profileName(%v) = %q, want %q", tt.settings, got, tt.want)
		}
	}
}

func TestCoverageNamesUnknownCase(t *testing.T) {
	fsys := fixtureFS(t, "base.txtar")
	fsys["coverage.yaml"] = &fstest.MapFile{Data: []byte("cases:\n  nope:\n    - {patch: v2.5.2, profile: default}\n")}
	if _, err := LoadFS(fsys); err == nil || !strings.Contains(err.Error(), "cases.nope: no such case") {
		t.Fatalf("err = %v", err)
	}
}
