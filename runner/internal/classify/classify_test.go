package classify

import (
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/corpustest"
)

func echoBody(t *testing.T, service, namespace string, via ...string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/echo-a.json")
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(data), `"service": "echo-a"`, `"service": "`+service+`"`, 1)
	s = strings.Replace(s, `"namespace": "team-a"`, `"namespace": "`+namespace+`"`, 1)
	if via != nil {
		s = strings.Replace(s, `"X-Rc-Via-Infra.parent.0": ["1"]`, `"`+strings.Join(via, `": ["1"], "`)+`": ["1"]`, 1)
	}
	return []byte(s)
}

func redirect() Response {
	return Response{Status: 302, Header: http.Header{"Location": {"http://example.com/new"}}}
}

func TestClassify(t *testing.T) {
	c := corpustest.Case(t, "sample")
	tests := []struct {
		name string
		resp Response
		want Class
	}{
		{"echo", Response{Status: 200, Body: echoBody(t, "echo-a", "team-a")}, ClassEcho},
		{"echo with unknown marker", Response{Status: 200, Body: echoBody(t, "other", "team-a")}, ClassUnclassified},
		{"echo in another namespace", Response{Status: 200, Body: echoBody(t, "echo-a", "infra")}, ClassUnclassified},
		{"signature", redirect(), ClassSignature},
		{"signature header name in another case", Response{Status: 302, Header: http.Header{"LOCATION": {"http://example.com/new"}}}, ClassSignature},
		{"signature header value differs", Response{Status: 302, Header: http.Header{"Location": {"http://example.com/other"}}}, ClassUnclassified},
		{"replaced", Response{Status: 500, Body: []byte(ReplacedBody)}, ClassReplaced},
		{"500 with another body", Response{Status: 500, Body: []byte("upstream connect error")}, ClassUnclassified},
		{"not found", Response{Status: 404}, ClassNotFound},
		{"404 with echo body", Response{Status: 404, Body: echoBody(t, "echo-a", "team-a")}, ClassEcho},
		{"503", Response{Status: 503, Body: []byte("no healthy upstream")}, ClassUnclassified},
		{"301 is not followed", Response{Status: 301, Header: http.Header{"Location": {"http://example.com/new"}}}, ClassUnclassified},
	}
	for _, tt := range tests {
		if got := Classify(c, tt.resp); got.Class != tt.want {
			t.Errorf("%s: class %s, want %s (matched %v)", tt.name, got.Class, tt.want, got.Matched)
		}
	}
}

func TestClassifyMarkerOwners(t *testing.T) {
	c := corpustest.Case(t, "sample")
	got := Classify(c, Response{Status: 200, Body: echoBody(t, "echo-b", "team-a")})
	want := rc.RuleID{Route: rc.ObjectRef{Namespace: "team-a", Name: "child"}, Rule: rc.RuleRef{Index: 1}}
	if got.Marker == nil || len(got.Marker.Owners) != 1 || got.Marker.Owners[0] != want {
		t.Errorf("marker %+v, want one owner %v", got.Marker, want)
	}
}

func TestClassifyOverlap(t *testing.T) {
	c := corpustest.Case(t, "sample")

	// A signature whose conditions an echo response also meets.
	echoSig := *c
	echoSig.NonForwarding = []rc.NonForwarding{{
		Route:     rc.ObjectRef{Namespace: "infra", Name: "parent"},
		Rule:      rc.RuleRef{Index: 2},
		Signature: rc.Signature{Status: 200, BodyContains: `"service"`},
	}}
	got := Classify(&echoSig, Response{Status: 200, Body: echoBody(t, "echo-a", "team-a")})
	if got.Class != ClassAmbiguous || len(got.Matched) != 2 {
		t.Errorf("echo and signature: %s %v", got.Class, got.Matched)
	}

	// A signature on the replacement response.
	replSig := *c
	replSig.NonForwarding = []rc.NonForwarding{{
		Route:     rc.ObjectRef{Namespace: "infra", Name: "parent"},
		Rule:      rc.RuleRef{Index: 2},
		Signature: rc.Signature{Status: 500, BodyContains: "replaced"},
	}}
	if got := Classify(&replSig, Response{Status: 500, Body: []byte(ReplacedBody)}); got.Class != ClassAmbiguous {
		t.Errorf("replaced and signature: %s", got.Class)
	}

	// Two signatures that both match.
	twoSig := *c
	twoSig.NonForwarding = append(slices.Clone(c.NonForwarding), rc.NonForwarding{
		Route:     rc.ObjectRef{Namespace: "infra", Name: "other"},
		Rule:      rc.RuleRef{Index: 0},
		Signature: rc.Signature{Status: 302},
	})
	if got := Classify(&twoSig, redirect()); got.Class != ClassAmbiguous || len(got.Matched) != 2 {
		t.Errorf("two signatures: %s %v", got.Class, got.Matched)
	}
}

func TestEvaluate(t *testing.T) {
	c := corpustest.Case(t, "sample")
	exp := func(name string) rc.Expectation {
		e, ok := corpustest.Request(t, c, name).Expectation("2.5")
		if !ok {
			t.Fatalf("%s: no expectation on 2.5", name)
		}
		return e
	}
	echo := func(service string, via ...string) Result {
		return Classify(c, Response{Status: 200, Body: echoBody(t, service, "team-a", via...)})
	}
	tests := []struct {
		name       string
		exp        rc.Expectation
		res        Result
		pass, unpr bool
	}{
		{"via-a passes", exp("via-a"), echo("echo-a", "X-Rc-Via-Infra.parent.0"), true, false},
		{"via-a wrong marker", exp("via-a"), echo("echo-b", "X-Rc-Via-Infra.parent.0"), false, false},
		{"via-a wrong chain header", exp("via-a"), echo("echo-a", "X-Rc-Via-Infra.parent.1"), false, false},
		{"via-a both chain headers", exp("via-a"), echo("echo-a", "X-Rc-Via-Infra.parent.0", "X-Rc-Via-Infra.parent.1"), false, false},
		{"redirect passes", exp("redirect"), Classify(c, redirect()), true, false},
		{"redirect gets 404", exp("redirect"), Classify(c, Response{Status: 404}), false, false},
		{"miss passes", exp("miss"), Classify(c, Response{Status: 404}), true, false},
		{"miss gets echo", exp("miss"), echo("echo-a"), false, false},
		{"shared is unprovable", exp("shared"), Classify(c, Response{Status: 200, Body: echoBody(t, "shared", "infra")}), true, true},
		{"shared with wrong outcome", exp("shared"), Classify(c, Response{Status: 404}), false, false},
		{"closed refused", exp("closed"), Refused(), true, false},
		{"closed answered", exp("closed"), Classify(c, Response{Status: 404}), false, false},
		{"ambiguous fails", exp("miss"), Result{Class: ClassAmbiguous}, false, false},
	}
	for _, tt := range tests {
		v := Evaluate(tt.exp, tt.res)
		if v.Pass != tt.pass || v.Unprovable != tt.unpr {
			t.Errorf("%s: %+v, want pass=%v unprovable=%v", tt.name, v, tt.pass, tt.unpr)
		}
		if !v.Pass && v.Reason == "" {
			t.Errorf("%s: failure without a reason", tt.name)
		}
	}
}
