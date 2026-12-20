// Package report holds the runner's report per (minor, profile) (design §9.6)
// and writes it as YAML.
package report

import (
	"fmt"
	"io"
	"regexp"
	"strings"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/classify"
	"go.yaml.in/yaml/v3"
)

// Result is the result of one request.
type Result string

const (
	// Pass: every checked field holds.
	Pass Result = "pass"
	// Fail: a checked field does not hold, or the gate timed out.
	Fail Result = "fail"
	// UnprovableDeclared: the outcome holds; the rest is declared unprovable by the case.
	UnprovableDeclared Result = "unprovable-declared"
	// Unstable: the result never settled, or the gate was invalidated too often.
	Unstable Result = "unstable"
	// SetupFailed: the runner could not set up or reach the case.
	SetupFailed Result = "setup-failed"
	// Skipped: out of range, another profile, or a case that needs a newer loader.
	Skipped Result = "skipped"
)

// Report is the report of one run on one minor and profile.
type Report struct {
	Header   Header  `yaml:"header"`
	Requests []Entry `yaml:"requests"`
	Totals   Totals  `yaml:"totals"`
}

// Header records what the run used.
type Header struct {
	// CorpusVersion is the root module version, or "devel" plus the commit in a source build.
	CorpusVersion string `yaml:"corpusVersion"`
	// CorpusDigest identifies the cases and the minor's expectations the run used (see [CorpusDigest]).
	CorpusDigest  string `yaml:"corpusDigest,omitempty"`
	RunnerVersion string `yaml:"runnerVersion"`
	Minor         string `yaml:"minor"`
	// Kgateway is the pinned patch, or the kgateway chart version when ChartOverrides is set.
	Kgateway string `yaml:"kgateway"`
	// ChartOverrides is true when the run installed charts other than the pinned ones.
	ChartOverrides bool `yaml:"chartOverrides,omitempty"`
	// Charts are "ref@version" for the CRD chart and the kgateway chart.
	Charts     []string `yaml:"charts"`
	GatewayAPI string   `yaml:"gatewayAPI"`
	Kind       string   `yaml:"kind"`
	NodeImage  string   `yaml:"nodeImage"`
	Echo       string   `yaml:"echo"`
	// Envoy is the version from /server_info; empty until a proxy answered.
	Envoy    string            `yaml:"envoy,omitempty"`
	Profile  string            `yaml:"profile"`
	Settings map[string]string `yaml:"settings,omitempty"`
	// Shard and Shards say which part of the (minor, profile) cell the run
	// covers: the cases that matrix.ShardOf puts in shard Shard of Shards.
	Shard  int `yaml:"shard"`
	Shards int `yaml:"shards"`
}

// Entry is the result of one request, or of a whole case that was skipped or
// could not be set up before its requests were known.
type Entry struct {
	Case    string `yaml:"case"`
	Request string `yaml:"request,omitempty"`
	Minor   string `yaml:"minor"`
	Result  Result `yaml:"result"`
	Reason  string `yaml:"reason,omitempty"`
	// Expected is the effective expectation for the minor.
	Expected *Expected `yaml:"expected,omitempty"`
	Observed *Observed `yaml:"observed,omitempty"`
	// Evidence maps each expectation field to its evidence class.
	Evidence     map[string]string `yaml:"evidence,omitempty"`
	Attempts     int               `yaml:"attempts,omitempty"`
	GateRestarts int               `yaml:"gateRestarts,omitempty"`
}

// Expected is an expectation in report form.
type Expected struct {
	Outcome    string   `yaml:"outcome"`
	Route      string   `yaml:"route,omitempty"`
	Rule       *int     `yaml:"rule,omitempty"`
	Backends   []string `yaml:"backends,omitempty"`
	Listener   string   `yaml:"listener,omitempty"`
	Chain      []string `yaml:"chain,omitempty"`
	Unprovable string   `yaml:"unprovable,omitempty"`
}

// Observed is a classified response in report form.
type Observed struct {
	Class  string `yaml:"class"`
	Status int    `yaml:"status,omitempty"`
	// Marker is "namespace/name:port" for an echo response.
	Marker string `yaml:"marker,omitempty"`
	// Signature is "namespace/name#rule" for a signature match.
	Signature string   `yaml:"signature,omitempty"`
	Matched   []string `yaml:"matched,omitempty"`
}

// Totals count the entries per result.
type Totals struct {
	Total              int `yaml:"total"`
	Passed             int `yaml:"passed"`
	Failed             int `yaml:"failed"`
	UnprovableDeclared int `yaml:"unprovableDeclared"`
	Unstable           int `yaml:"unstable"`
	SetupFailed        int `yaml:"setupFailed"`
	Skipped            int `yaml:"skipped"`
}

// Add appends e and counts it in the totals.
func (r *Report) Add(e Entry) {
	r.Requests = append(r.Requests, e)
	r.Totals.Total++
	switch e.Result {
	case Pass:
		r.Totals.Passed++
	case Fail:
		r.Totals.Failed++
	case UnprovableDeclared:
		r.Totals.UnprovableDeclared++
	case Unstable:
		r.Totals.Unstable++
	case SetupFailed:
		r.Totals.SetupFailed++
	case Skipped:
		r.Totals.Skipped++
	}
}

// OK reports whether no entry failed: every entry passed, was unprovable-declared or skipped.
func (r *Report) OK() bool {
	return r.Totals.Failed == 0 && r.Totals.Unstable == 0 && r.Totals.SetupFailed == 0
}

// Write writes r as YAML.
func Write(w io.Writer, r *Report) error {
	enc := yaml.NewEncoder(w)
	enc.SetIndent(2)
	if err := enc.Encode(r); err != nil {
		return err
	}
	return enc.Close()
}

// Read reads a report that [Write] wrote. Unknown fields are an error.
func Read(rd io.Reader) (*Report, error) {
	dec := yaml.NewDecoder(rd)
	dec.KnownFields(true)
	var r Report
	if err := dec.Decode(&r); err != nil {
		return nil, err
	}
	return &r, nil
}

// ExpectedFrom converts an effective expectation.
func ExpectedFrom(e rc.Expectation) *Expected {
	x := &Expected{Outcome: string(e.Outcome), Listener: e.Listener, Unprovable: e.Unprovable}
	if e.Route != nil {
		x.Route = e.Route.String()
	}
	if e.Rule != nil {
		i := e.Rule.Index
		x.Rule = &i
	}
	for _, b := range e.Backends {
		x.Backends = append(x.Backends, fmt.Sprintf("%s/%s:%d", b.Namespace, b.Name, b.Port))
	}
	for _, c := range e.Chain {
		s := c.Route.String()
		if c.Rule != nil {
			s += fmt.Sprintf("#%d", c.Rule.Index)
		}
		x.Chain = append(x.Chain, s)
	}
	return x
}

// EvidenceFrom returns the evidence class per set field.
func EvidenceFrom(e rc.Evidence) map[string]string {
	m := map[string]string{}
	for k, v := range map[string]rc.EvidenceClass{
		"outcome": e.Outcome, "route": e.Route, "rule": e.Rule,
		"backend": e.Backend, "listener": e.Listener, "chain": e.Chain,
	} {
		if v != "" {
			m[k] = string(v)
		}
	}
	return m
}

// ObservedFrom converts a classified response.
func ObservedFrom(r classify.Result) *Observed {
	o := &Observed{Class: string(r.Class), Status: r.Status, Matched: r.Matched}
	if r.Marker != nil {
		o.Marker = fmt.Sprintf("%s/%s:%d", r.Marker.Namespace, r.Marker.Name, r.Marker.Port)
	}
	if r.Signature != nil {
		o.Signature = fmt.Sprintf("%s#%d", r.Signature.Route, r.Signature.Rule.Index)
	}
	return o
}

// ChartString formats a chart as "ref@version".
func ChartString(ref, version string) string {
	return strings.TrimSuffix(ref, "/") + "@" + version
}

// ProfilePattern is the form of a profile name: a design name such as "weighted",
// or KEY=value pairs joined by commas. No spaces or "/", so a profile is one
// command-line argument and "minor/profile" splits cleanly.
// .github/scripts/matrix-cells.sh uses the same expression.
var ProfilePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.,=-]*$`)
