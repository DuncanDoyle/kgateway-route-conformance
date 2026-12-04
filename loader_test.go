package routeconformance

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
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
			name:        "minor with a leading zero",
			edit:        func(s string) string { return strings.Replace(s, `min: "2.3"`, `min: "2.03"`, 1) },
			wantInvalid: "kgateway.min",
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

// TestUnknownSchemaVersionSkipsWholeCase checks D-029: a newer schemaVersion skips
// the case even with an independent error elsewhere.
func TestUnknownSchemaVersionSkipsWholeCase(t *testing.T) {
	fsys := fixtureFS(t, "base.txtar")
	f := "cases/base/case.yaml"
	data := strings.Replace(string(fsys[f].Data), "schemaVersion: v1alpha1", "schemaVersion: v1alpha2", 1)
	data = strings.Replace(data, "{port: 8080, host: example.com, path: /zzz}", "{port: 0, host: example.com, path: /zzz}", 1)
	fsys[f].Data = []byte(data)
	c, err := LoadFS(fsys)
	if err != nil {
		t.Fatal(err)
	}
	want := []Skip{{Case: "base", Fields: []string{`schemaVersion: "v1alpha2"`}}}
	if !reflect.DeepEqual(c.Skipped(), want) {
		t.Fatalf("skipped = %+v", c.Skipped())
	}
}

// TestNewerVersionWithNonJSONValueSkipped checks D-029 for a newer case whose new
// field holds a value with no JSON form: an unquoted date. It is skipped, not a
// load error, and v1alpha1 with the same value is still rejected.
func TestNewerVersionWithNonJSONValueSkipped(t *testing.T) {
	fsys := fixtureFS(t, "base.txtar")
	f := "cases/base/case.yaml"
	orig := string(fsys[f].Data)
	fsys[f].Data = []byte(strings.Replace(orig, "schemaVersion: v1alpha1", "schemaVersion: v1alpha2\nvalidFrom: 2026-12-01", 1))
	c, err := LoadFS(fsys)
	if err != nil {
		t.Fatal(err)
	}
	want := []Skip{{Case: "base", Fields: []string{`schemaVersion: "v1alpha2"`}}}
	if !reflect.DeepEqual(c.Skipped(), want) {
		t.Fatalf("skipped = %+v", c.Skipped())
	}
	fsys[f].Data = []byte(strings.Replace(orig, "schemaVersion: v1alpha1", "schemaVersion: v1alpha1\nvalidFrom: 2026-12-01", 1))
	if _, err := LoadFS(fsys); err == nil {
		t.Error("v1alpha1 with an unquoted date loaded")
	}
	// A forbidden value still rejects a newer case whose date stops the schema.
	data := strings.Replace(orig, "schemaVersion: v1alpha1", "schemaVersion: v1alpha2\nvalidFrom: 2026-12-01", 1)
	fsys[f].Data = []byte(strings.Replace(data, "{port: 8080, host: example.com, path: /zzz}", "{method: HEAD, port: 8080, host: example.com, path: /zzz}", 1))
	_, err = LoadFS(fsys)
	if err == nil || !strings.Contains(err.Error(), `case "base": requests[1].request.method: value "HEAD" is not allowed`) {
		t.Errorf("v1alpha2 with HEAD and a date: err = %v", err)
	}
	// Only the request's method field is checked: a header named method is fine.
	fsys[f].Data = []byte(strings.Replace(data, "{port: 8080, host: example.com, path: /zzz}",
		"{method: GET, headers: {method: HEAD}, port: 8080, host: example.com, path: /zzz}", 1))
	if c, err := LoadFS(fsys); err != nil || len(c.Skipped()) != 1 {
		t.Errorf("v1alpha2 with a header named method: err = %v", err)
	}
	// A non-string key in the request mapping does not hide the method.
	fsys[f].Data = []byte(strings.Replace(data, "{port: 8080, host: example.com, path: /zzz}",
		"{1: x, method: HEAD, port: 8080, host: example.com, path: /zzz}", 1))
	_, err = LoadFS(fsys)
	if err == nil || !strings.Contains(err.Error(), `case "base": requests[1].request.method: value "HEAD" is not allowed`) {
		t.Errorf("v1alpha2 with HEAD next to a numeric key: err = %v", err)
	}
	// An alias or a merge key does not hide the method either.
	for name, c := range map[string]struct{ anchor, request string }{
		"alias": {"verbs: {head: &verb HEAD}", "{method: *verb, port: 8080, host: example.com, path: /zzz}"},
		"merge": {"shared: &req {method: HEAD}", "{<<: *req, port: 8080, host: example.com, path: /zzz}"},
	} {
		d := strings.Replace(data, "validFrom: 2026-12-01", "validFrom: 2026-12-01\n"+c.anchor, 1)
		fsys[f].Data = []byte(strings.Replace(d, "{port: 8080, host: example.com, path: /zzz}", c.request, 1))
		_, err = LoadFS(fsys)
		if err == nil || !strings.Contains(err.Error(), `case "base": requests[1].request.method: value "HEAD" is not allowed`) {
			t.Errorf("v1alpha2 with HEAD by %s: err = %v", name, err)
		}
	}
}

// TestEmptyEnumValueIsUnknown checks that an empty string in a closed enum without
// a forbidden value reads as unknown, not forbidden.
func TestEmptyEnumValueIsUnknown(t *testing.T) {
	fsys := fixtureFS(t, "base.txtar")
	f := "cases/base/case.yaml"
	fsys[f].Data = []byte(strings.Replace(string(fsys[f].Data),
		"{port: 8080, host: example.com, path: /zzz}", `{port: 8080, host: example.com, path: /zzz, scheme: ""}`, 1))
	c, err := LoadFS(fsys)
	if err != nil {
		t.Fatal(err)
	}
	want := []Skip{{Case: "base", Fields: []string{`requests[1].request.scheme: ""`}}}
	if !reflect.DeepEqual(c.Skipped(), want) {
		t.Fatalf("skipped = %+v", c.Skipped())
	}
}

// TestMixedErrorRejected checks that an unknown field does not hide an error in
// a known field elsewhere.
func TestMixedErrorRejected(t *testing.T) {
	fsys := fixtureFS(t, "base.txtar")
	fsys["cases/base/case.yaml"].Data = []byte(strings.Replace(string(fsys["cases/base/case.yaml"].Data),
		"{port: 8080, host: example.com, path: /zzz}", "{port: 0, host: example.com, path: /zzz, sni: example.com}", 1))
	c, err := LoadFS(fsys)
	if err == nil || !strings.Contains(err.Error(), `case "base": requests[1].request.port:`) {
		t.Fatalf("corpus %v, err = %v", c, err)
	}
}

// TestSettingsErrorJoinsOthers checks that a check 9 rejection without unknown
// keys is reported together with the case's other rejections.
func TestSettingsErrorJoinsOthers(t *testing.T) {
	fsys := fixtureFS(t, "base.txtar")
	data := string(fsys["cases/base/case.yaml"].Data)
	data = strings.Replace(data, "resources: [", "settings: {KGW_WEIGHTED_ROUTE_PRECEDENCE: \"yes\"}\nresources: [", 1)
	data = strings.Replace(data, "path: /zzz}", "path: /status/zzz}", 1)
	fsys["cases/base/case.yaml"].Data = []byte(data)
	_, err := LoadFS(fsys)
	if err == nil || !strings.Contains(err.Error(), "settings.KGW_WEIGHTED_ROUTE_PRECEDENCE") || !strings.Contains(err.Error(), "requests[1].request.path") {
		t.Fatalf("want check 9 and check 10 errors together, got %v", err)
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
		check   int // -1: a schema failure, not checked
		field   string
		message string
	}{
		{"01-cluster-scoped.txtar", 1, "gateway.yaml: GatewayClass kgateway", "kind GatewayClass of apiVersion gateway.networking.k8s.io/v1 is not supported"},
		{"01-unknown-kind.txtar", 1, "gateway.yaml: APIService infra/v1.example.com", "kind APIService of apiVersion apiregistration.k8s.io/v1 is not supported"},
		{"01-decode-error.txtar", 1, "gateway.yaml: Gateway infra/gw", "does not decode as a Gateway"},
		{"01-route-decode-error.txtar", 1, "routes.yaml: HTTPRoute infra/prefix", "does not decode as an HTTPRoute"},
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
		{"06-substring.txtar", 6, "nonForwarding[1].signature", "overlaps the signature of nonForwarding[0]"},
		{"06-signature-header-case.txtar", 0, "nonForwarding[0].signature.headers.location", "differ only by case"},
		{"07-rule-out-of-range.txtar", 7, "requests[0].expect.rule.index", "route infra/prefix has 1 rules"},
		{"07-backend-not-on-rule.txtar", 7, "requests[0].expect.backend", "infra/exact-r0 port 8000 is not referenced by the expected rule"},
		{"08-creation-order-missing.txtar", 8, "creationOrder", "HTTPRoute/infra/exact is missing"},
		{"08-order-kind-malformed-sibling.txtar", -1, "creationOrder[1][0]", "does not match pattern"},
		{"09-settings.txtar", 9, "settings.KGW_ENABLE_ROUTE_SOURCE_METADATA", "the runner sets this key"},
		{"09-bad-value.txtar", 9, "settings.KGW_WEIGHTED_ROUTE_PRECEDENCE", `value "yes" is not one of true, false`},
		{"09-runner-key-with-unknown.txtar", 9, "settings.KGW_ENABLE_ROUTE_SOURCE_METADATA", "the runner sets this key"},
		{"09-runner-key-with-unknown-scheme.txtar", 9, "settings.KGW_ENABLE_ROUTE_SOURCE_METADATA", "the runner sets this key"},
		{"09-runner-key-with-version-like-key.txtar", 9, "settings.KGW_ENABLE_ROUTE_SOURCE_METADATA", "the runner sets this key"},
		{"09-runner-key-with-decode-error.txtar", 9, "settings.KGW_ENABLE_ROUTE_SOURCE_METADATA", "the runner sets this key"},
		{"09-runner-key-with-unknown-order-kind.txtar", 9, "settings.KGW_ENABLE_ROUTE_SOURCE_METADATA", "the runner sets this key"},
		{"09-bad-value-with-unknown.txtar", 9, "settings.KGW_WEIGHTED_ROUTE_PRECEDENCE", `value "yes" is not one of true, false`},
		{"10-reserved-path.txtar", 10, "requests[0].request.path", "/status/"},
		{"10-retry-path.txtar", 10, "requests[0].request.path", "/retry/"},
		{"10-double-slash.txtar", 10, "requests[0].request.path", "/health"},
		{"10-bare-root.txtar", 10, "requests[0].request.path", "/status/"},
		{"11-override-overlap.txtar", 11, "requests[0].overrides[1].minors", "minor 2.5 is also named by overrides[0]"},
		{"11-override-out-of-range.txtar", 11, "requests[0].overrides[0].minors", "minor 2.3 is outside the case's range"},
		{"11-override-no-reason.txtar", -1, "requests[0].overrides[0]", "missing property 'reason'"},
		{"11-override-minor-alias.txtar", -1, "requests[0].overrides[0].minors[0]", "does not match pattern"},
		{"12-control-missing.txtar", 12, "requests[1].control", "needs a control"},
		{"00-header-case.txtar", 0, "requests[0].request.headers.x-team", "differ only by case"},
		{"00-reserved-header.txtar", 0, "requests[0].request.headers.x-rc-via-infra.root.0", "reserved for chain evidence"},
		{"00-trailing-document.txtar", 0, "case.yaml", "more than one YAML document"},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			_, err := LoadFS(fixtureFS(t, "base.txtar", "checks/"+tt.fixture))
			assertRejected(t, err, "base", tt.check, tt.field, tt.message)
		})
	}
}

// TestChainChecks loads the negative chain fixtures, which overlay chain.txtar.
func TestChainChecks(t *testing.T) {
	tests := []struct {
		fixture        string
		check          int
		field, message string
	}{
		{"00-chain-ineligible.txtar", 0, "requests[0].expect.chain", "chain-evidence needs more than one delegation level"},
		{"07-chain-unnamed.txtar", 7, "requests[0].expect.chain[0]", "every parent entry names its rule"},
		{"07-chain-rule.txtar", 7, "requests[0].expect.chain[0]", "rule 2 of infra/root does not delegate to apps/leaf"},
		{"00-chain-foreign-header.txtar", 0, "routes.yaml: HTTPRoute infra/root spec.rules[1]", "adds x-rc-via-infra.root.0, but a rule may add only its own evidence header x-rc-via-infra.root.1"},
		{"00-chain-non-forwarding.txtar", 0, "requests[0].expect.chain", "the expected rule must forward to an echo backend"},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			_, err := LoadFS(fixtureFS(t, "chain.txtar", "checks/"+tt.fixture))
			assertRejected(t, err, "chain", tt.check, tt.field, tt.message)
		})
	}
}

// assertRejected checks that err holds a CaseError for the case, check and field.
func assertRejected(t *testing.T, err error, caseName string, check int, field, message string) {
	t.Helper()
	if err == nil {
		t.Fatal("load succeeded, want a rejection")
	}
	for _, ce := range caseErrorList(err) {
		if ce.Case == caseName && (check < 0 || ce.Check == check) && ce.Field == field && strings.Contains(ce.Message, message) {
			if !strings.Contains(ce.Error(), `case "`+caseName+`"`) || !strings.Contains(ce.Error(), field) {
				t.Fatalf("message %q does not name the case and field", ce)
			}
			return
		}
	}
	t.Fatalf("no rejection with check %d, field %q, message containing %q in:\n%v", check, field, message, err)
}

// caseErrorList flattens a joined load error into its CaseErrors.
func caseErrorList(err error) []*CaseError {
	var ce *CaseError
	if errors.As(err, &ce) && err == error(ce) {
		return []*CaseError{ce}
	}
	var out []*CaseError
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		for _, e := range j.Unwrap() {
			out = append(out, caseErrorList(e)...)
		}
	}
	return out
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
	assertRejected(t, err, "base", 3, "resources", "namespace infra has 31 marker Services, more than 30")
}

func TestNewerCasesSkipped(t *testing.T) {
	c := mustLoad(t, "base.txtar", "compat.txtar")
	want := []Skip{
		{Case: "newer-field", Fields: []string{"requests[0].request.sni"}},
		{Case: "newer-order-kind", Fields: []string{`creationOrder[0][0]: "ListenerSet"`}},
		{Case: "newer-setting", Fields: []string{"settings.KGW_SOMETHING_NEW"}},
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
// timestamps of a two-group creationOrder case.
func TestObjectSet(t *testing.T) {
	cs := mustCase(t, mustLoad(t, "valid.txtar"), "creation-order")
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
		{Namespace: "apps", Name: "newer-r0", Port: 8000, TargetPort: 3000,
			Owners: []RuleID{{Route: ObjectRef{"infra", "a-newer"}, Rule: RuleRef{Index: 0}}}},
		{Namespace: "apps", Name: "older-r0", Port: 8000, TargetPort: 3001,
			Owners: []RuleID{{Route: ObjectRef{"infra", "b-older"}, Rule: RuleRef{Index: 0}}}},
	}
	if !reflect.DeepEqual(cs.Markers, wantMarkers) {
		t.Errorf("markers = %+v", cs.Markers)
	}
	// Numbers are int64, as in decoded JSON, so the content works as unstructured data.
	svc := cs.Objects[7].Content
	wantSvc := map[string]any{
		"apiVersion": "v1", "kind": "Service",
		"metadata": map[string]any{"name": "older-r0", "namespace": "apps", "creationTimestamp": "2025-12-31T23:59:59Z"},
		"spec": map[string]any{
			"selector": map[string]any{"app.kubernetes.io/name": "route-conformance-echo"},
			"ports":    []any{map[string]any{"name": "http", "protocol": "TCP", "port": int64(8000), "targetPort": int64(3001)}},
		},
	}
	if !reflect.DeepEqual(svc, wantSvc) {
		t.Errorf("marker Service content = %#v", svc)
	}
	gw := cs.Objects[2].Content["spec"].(map[string]any)["listeners"].([]any)[0].(map[string]any)
	if gw["port"] != int64(8080) {
		t.Errorf("Gateway listener port = %#v, want int64(8080)", gw["port"])
	}
	route := cs.Objects[4].Content["metadata"].(map[string]any)
	if route["creationTimestamp"] != "2026-01-01T00:00:01Z" {
		t.Errorf("a-newer creationTimestamp = %v", route["creationTimestamp"])
	}
	if got := fmt.Sprint(cs.CreationOrder); got != "[[HTTPRoute/infra/b-older] [HTTPRoute/infra/a-newer]]" {
		t.Errorf("creationOrder = %s", got)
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
	for _, minor := range []string{"2.2", "2.6", "2.05", "x"} {
		if _, ok := req.Expectation(minor); ok {
			t.Errorf("%s: in range, want out of range", minor)
		}
	}
	// Overlapping overrides are rejected; see the 11-override-overlap fixture in TestChecks.
}

// TestControlPerMinor loads a no-fallthrough case whose control is a match
// request only on the minor where the request expects no-match.
func TestControlPerMinor(t *testing.T) {
	cs := mustCase(t, mustLoad(t, "valid.txtar"), "control-per-minor")
	e24, _ := cs.Requests[0].Expectation("2.4")
	c24, _ := cs.Requests[1].Expectation("2.4")
	if e24.Outcome != OutcomeNoMatch || c24.Outcome != OutcomeMatch {
		t.Fatalf("2.4: request %s, control %s", e24.Outcome, c24.Outcome)
	}
	// The same control fails where it misses on the same minor as the request.
	fsys := fixtureFS(t, "valid.txtar")
	f := "cases/control-per-minor/case.yaml"
	fsys[f].Data = []byte(strings.Replace(string(fsys[f].Data), `      - minors: ["2.5"]
        expect: {outcome: no-match}`, `      - minors: ["2.4"]
        expect: {outcome: no-match}`, 1))
	_, err := LoadFS(fsys)
	assertRejected(t, err, "control-per-minor", 12, "requests[0].control", `control "live" is not a match request on minor 2.4`)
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
		{"creation-order", "tie", Evidence{
			Outcome: EvidenceProven, Route: EvidenceProven, Rule: EvidenceProven, Backend: EvidenceProven, Listener: EvidenceDeclared}},
		{"evidence", "shared", Evidence{
			Outcome: EvidenceProven, Route: EvidenceDeclared, Rule: EvidenceDeclared, Backend: EvidenceDeclared}},
		{"evidence", "redirect", Evidence{
			Outcome: EvidenceProven, Route: EvidenceIdentifiedByResponse, Rule: EvidenceIdentifiedByResponse}},
		{"evidence", "weighted", Evidence{
			Outcome: EvidenceProven, Route: EvidenceProven, Rule: EvidenceProven, Backend: EvidenceProven}},
	}
	for _, tt := range tests {
		e, _ := request(t, mustCase(t, c, tt.caseName), tt.request).Expectation("2.5")
		if e.Evidence != tt.want {
			t.Errorf("%s/%s: evidence = %+v, want %+v", tt.caseName, tt.request, e.Evidence, tt.want)
		}
	}
	e, _ := request(t, mustCase(t, c, "evidence"), "weighted").Expectation("2.5")
	want := []ServicePort{{"infra", "w-a", 8000}, {"infra", "w-b", 8000}}
	if !reflect.DeepEqual(e.Backends, want) {
		t.Errorf("backends = %+v", e.Backends)
	}
	m := mustCase(t, c, "evidence").Markers
	shared := m[slices.IndexFunc(m, func(x Marker) bool { return x.Name == "shared" })]
	wantOwners := []RuleID{{Route: ObjectRef{"infra", "one"}, Rule: RuleRef{}}, {Route: ObjectRef{"infra", "two"}, Rule: RuleRef{}}}
	if !reflect.DeepEqual(shared.Owners, wantOwners) {
		t.Errorf("shared marker owners = %+v", shared.Owners)
	}
}

// TestChainEvidence covers a chain-evidence case: parent rules per link, their
// headers, and the proven-by-header class.
func TestChainEvidence(t *testing.T) {
	cs := mustCase(t, mustLoad(t, "chain.txtar"), "chain")
	for _, tt := range []struct {
		request string
		index   int
		header  string
	}{
		{"via-a", 0, "x-rc-via-infra.root.0"},
		{"via-b", 1, "x-rc-via-infra.root.1"},
	} {
		e, _ := request(t, cs, tt.request).Expectation("2.5")
		want := []ChainEntry{
			{Route: ObjectRef{"infra", "root"}, Rule: &RuleRef{Index: tt.index}, Header: tt.header},
			{Route: ObjectRef{"apps", "leaf"}},
		}
		if !reflect.DeepEqual(e.Chain, want) {
			t.Errorf("%s: chain = %+v", tt.request, e.Chain)
		}
		if e.Evidence.Chain != EvidenceProvenByHeader {
			t.Errorf("%s: chain evidence = %s", tt.request, e.Evidence.Chain)
		}
	}
	// A missing header on the named parent rule rejects the case.
	fsys := fixtureFS(t, "chain.txtar")
	f := "cases/chain/routes.yaml"
	fsys[f].Data = []byte(strings.Replace(string(fsys[f].Data), "x-rc-via-infra.root.1", "x-other", 1))
	_, err := LoadFS(fsys)
	assertRejected(t, err, "chain", 0, "routes.yaml: HTTPRoute infra/root spec.rules[1]", `adds x-rc-via-infra.root.1: "1"`)
}

// TestLabelDelegation covers label delegation in the route's namespace, a named
// namespace and the wildcard namespace "all".
func TestLabelDelegation(t *testing.T) {
	cs := mustCase(t, mustLoad(t, "label.txtar"), "label-based")
	for _, tt := range []struct{ request, parent, child string }{
		{"infra", "infra/example-route", "infra/infra-child"},
		{"named-namespace", "infra/example-route", "a/route-a"},
		{"all-namespaces", "infra/example-route", "b/route-b"},
	} {
		e, _ := request(t, cs, tt.request).Expectation("2.5")
		if got := e.Chain[0].Route.String() + " " + e.Chain[1].Route.String(); got != tt.parent+" "+tt.child {
			t.Errorf("%s: chain = %s", tt.request, got)
		}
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
	if got := names(c.Select("2.5", "")); !reflect.DeepEqual(got, []string{"creation-order", "delegation-matcher-inheritance", "evidence", "per-minor"}) {
		t.Errorf("Select(2.5) = %v", got)
	}
	if got := names(c.Select("2.4", DefaultProfile)); !reflect.DeepEqual(got, []string{"per-minor"}) {
		t.Errorf("Select(2.4) = %v", got)
	}
	if got := names(c.Select("2.5", "weighted")); !reflect.DeepEqual(got, []string{"weighted"}) {
		t.Errorf("Select(2.5, weighted) = %v", got)
	}
	var listed []string
	for _, l := range c.List("2.5") {
		listed = append(listed, fmt.Sprintf("%s=%v", l.Case.Name, l.Verified))
	}
	// unverified has coverage on v2.5.1 only, which is not the pinned patch.
	want := []string{"control-per-minor=false", "creation-order=true", "delegation-matcher-inheritance=true",
		"evidence=true", "per-minor=true", "unverified=false", "weighted=true"}
	if !reflect.DeepEqual(listed, want) {
		t.Errorf("List(2.5) = %v", listed)
	}
}

func TestPinnedPatch(t *testing.T) {
	for minor, want := range map[string]string{"2.3": "v2.3.11", "2.4": "v2.4.8", "2.5": "v2.5.2"} {
		if got, ok := PinnedPatch(minor); !ok || got != want {
			t.Errorf("PinnedPatch(%s) = %q, %v", minor, got, ok)
		}
	}
	if !reflect.DeepEqual(Minors(), []string{"2.3", "2.4", "2.5"}) {
		t.Errorf("Minors() = %v", Minors())
	}
}

// TestReturnedDataIsCopied checks that callers cannot change coverage or
// expectations through returned values.
func TestReturnedDataIsCopied(t *testing.T) {
	c := mustLoad(t, "valid.txtar")
	c.Coverage("creation-order")[0].Patch = "v9.9.9"
	if c.Coverage("creation-order")[0].Patch != "v2.5.2" {
		t.Error("Coverage returned shared data")
	}
	req := request(t, mustCase(t, c, "delegation-matcher-inheritance"), "inherited-header")
	e, _ := req.Expectation("2.5")
	e.Route.Name, e.Rule.Index, e.Backends[0].Port, e.Chain[0].Route.Name = "x", 9, 1, "x"
	again, _ := req.Expectation("2.5")
	if again.Route.Name != "svc1" || again.Rule.Index != 0 || again.Backends[0].Port != 8000 || again.Chain[0].Route.Name != "root" {
		t.Errorf("Expectation returned shared data: %+v", again)
	}
}

func TestCoverageFile(t *testing.T) {
	for _, tt := range []struct{ name, data, want string }{
		{"unknown case", "cases:\n  nope:\n    - {patch: v2.5.2, profile: default}\n", "cases.nope: no such case"},
		{"trailing document", "cases: {}\n---\ncases:\n  base:\n    - {patch: v2.5.2, profile: default}\n", "more than one YAML document"},
		{"unknown field", "cases: {}\nextra: 1\n", "field extra not found"},
		{"minor alias in a patch", "cases:\n  base:\n    - {patch: v2.05.2, profile: default}\n", "want a patch like v2.5.2"},
	} {
		fsys := fixtureFS(t, "base.txtar")
		fsys["coverage.yaml"] = &fstest.MapFile{Data: []byte(tt.data)}
		if _, err := LoadFS(fsys); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: err = %v", tt.name, err)
		}
	}
	// An empty or comment-only file means nothing is verified.
	for _, data := range []string{"", "# nothing proven yet\n"} {
		fsys := fixtureFS(t, "base.txtar")
		fsys["coverage.yaml"] = &fstest.MapFile{Data: []byte(data)}
		c, err := LoadFS(fsys)
		if err != nil {
			t.Fatalf("coverage %q: %v", data, err)
		}
		if got := c.List("2.5"); len(got) != 1 || got[0].Verified {
			t.Errorf("coverage %q: list = %+v", data, got)
		}
	}
}

func request(t *testing.T, cs *Case, name string) *Request {
	t.Helper()
	for _, r := range cs.Requests {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("case %s has no request %s", cs.Name, name)
	return nil
}
