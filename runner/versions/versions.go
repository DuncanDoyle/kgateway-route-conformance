// Package versions holds the versions the runner pins per kgateway minor: the
// kgateway patch and charts, the Gateway API CRDs, the echo image and the kind
// node image. There is one file per minor, named "<minor>.yaml".
package versions

import (
	"bytes"
	"embed"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed *.yaml
var files embed.FS

var (
	patchPattern  = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
	digestPattern = regexp.MustCompile(`@sha256:[0-9a-f]{64}$`)
)

// Pins are the versions for one minor.
type Pins struct {
	// Minor is the kgateway minor, such as "2.5".
	Minor string `yaml:"minor"`
	// Kgateway is the exact kgateway patch, such as "v2.5.2".
	Kgateway   string     `yaml:"kgateway"`
	Charts     Charts     `yaml:"charts"`
	GatewayAPI GatewayAPI `yaml:"gatewayAPI"`
	// Echo is the echo image, pinned by its index digest.
	Echo string `yaml:"echo"`
	Kind Kind   `yaml:"kind"`
}

// Charts are the two kgateway Helm charts.
type Charts struct {
	CRDs     Chart `yaml:"crds"`
	Kgateway Chart `yaml:"kgateway"`
}

// Chart is a Helm chart reference and version.
type Chart struct {
	Ref     string `yaml:"ref"`
	Version string `yaml:"version"`
}

// GatewayAPI is the Gateway API release whose standard CRDs the runner installs.
type GatewayAPI struct {
	Version string `yaml:"version"`
	// Manifest is the URL of the standard-channel install manifest.
	Manifest string `yaml:"manifest"`
}

// Kind is the kind release and its node image, pinned by digest.
type Kind struct {
	Version   string `yaml:"version"`
	NodeImage string `yaml:"nodeImage"`
}

// For returns the pins for minor, such as "2.5".
func For(minor string) (Pins, error) {
	data, err := files.ReadFile(minor + ".yaml")
	if err != nil {
		return Pins{}, fmt.Errorf("no version file for minor %q", minor)
	}
	var p Pins
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil {
		return Pins{}, fmt.Errorf("%s.yaml: %w", minor, err)
	}
	if err := p.validate(minor); err != nil {
		return Pins{}, fmt.Errorf("%s.yaml: %w", minor, err)
	}
	return p, nil
}

// Minors returns the minors that have a version file, in name order.
func Minors() []string {
	entries, _ := files.ReadDir(".")
	set := map[string]bool{}
	for _, e := range entries {
		set[strings.TrimSuffix(e.Name(), ".yaml")] = true
	}
	return slices.Sorted(maps.Keys(set))
}

func (p Pins) validate(minor string) error {
	switch {
	case p.Minor != minor:
		return fmt.Errorf("minor %q does not match the file name", p.Minor)
	case !patchPattern.MatchString(p.Kgateway) || !strings.HasPrefix(p.Kgateway, "v"+minor+"."):
		return fmt.Errorf("kgateway %q is not a patch of %s", p.Kgateway, minor)
	case p.Charts.CRDs.Version != p.Kgateway || p.Charts.Kgateway.Version != p.Kgateway:
		return fmt.Errorf("chart versions must equal the kgateway patch %s", p.Kgateway)
	case p.Charts.CRDs.Ref == "" || p.Charts.Kgateway.Ref == "":
		return fmt.Errorf("chart refs must be set")
	case !patchPattern.MatchString(p.GatewayAPI.Version) || p.GatewayAPI.Manifest == "":
		return fmt.Errorf("gatewayAPI needs a version and a manifest")
	case !digestPattern.MatchString(p.Echo):
		return fmt.Errorf("echo image %q is not pinned by digest", p.Echo)
	case !patchPattern.MatchString(p.Kind.Version) || !digestPattern.MatchString(p.Kind.NodeImage):
		return fmt.Errorf("kind needs a version and a node image pinned by digest")
	}
	return nil
}
