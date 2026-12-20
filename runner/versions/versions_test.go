package versions

import (
	"testing"

	routeconformance "github.com/DuncanDoyle/kgateway-route-conformance"
)

func TestPatchMatchesRootModule(t *testing.T) {
	minors := Minors()
	if len(minors) == 0 {
		t.Fatal("no version files")
	}
	for _, minor := range minors {
		p, err := For(minor)
		if err != nil {
			t.Fatal(err)
		}
		want, ok := routeconformance.PinnedPatch(minor)
		if !ok {
			t.Errorf("%s: the root module pins no patch", minor)
			continue
		}
		if p.Kgateway != want {
			t.Errorf("%s: kgateway %s, root module pins %s", minor, p.Kgateway, want)
		}
	}
}

// Every minor the root module pins needs a runner file.
func TestEveryRootMinorHasFile(t *testing.T) {
	for _, minor := range routeconformance.Minors() {
		if _, err := For(minor); err != nil {
			t.Errorf("%s: %v", minor, err)
		}
	}
}

func TestPins(t *testing.T) {
	want := map[string][2]string{
		"2.3": {"v2.3.11", "v1.5.1"},
		"2.4": {"v2.4.9", "v1.6.1"},
		"2.5": {"v2.5.3", "v1.7.0"},
	}
	for minor, w := range want {
		p, err := For(minor)
		if err != nil {
			t.Fatal(err)
		}
		if p.Kgateway != w[0] || p.GatewayAPI.Version != w[1] || p.Kind.Version != "v0.33.0" {
			t.Errorf("%s: unexpected pins: %+v", minor, p)
		}
	}
}

func TestUnknownMinor(t *testing.T) {
	if _, err := For("9.9"); err == nil {
		t.Error("For(9.9) succeeded")
	}
}

func TestValidate(t *testing.T) {
	good, err := For("2.5")
	if err != nil {
		t.Fatal(err)
	}
	bad := good
	bad.Echo = "registry.k8s.io/gateway-api/conformance/echo-basic:v0.1.0"
	if bad.validate("2.5") == nil {
		t.Error("echo without digest accepted")
	}
	bad = good
	bad.Charts.Kgateway.Version = "v2.5.1"
	if bad.validate("2.5") == nil {
		t.Error("chart version different from patch accepted")
	}
}
