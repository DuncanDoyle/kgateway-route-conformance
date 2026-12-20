package run

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"time"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/classify"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/gate"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/matrix"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/nolistener"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/report"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/versions"
)

// Defaults of the engine's limits.
const (
	DefaultStepTimeout  = 60 * time.Second
	DefaultPollInterval = time.Second
	DefaultSettle       = 3
	DefaultMaxAttempts  = 10
	DefaultMaxGateRuns  = 3
)

// sourceMetadataKey is set by the runner, never by a case, on minors that have it.
const sourceMetadataKey = "KGW_ENABLE_ROUTE_SOURCE_METADATA"

var sourceMetadataMinors = []string{"2.4", "2.5"}

// Engine runs the corpus on one minor and profile.
type Engine struct {
	Corpus    *rc.Corpus
	Minor     string
	Profile   string
	Pins      versions.Pins
	Installer Installer
	// Charts override the pinned charts when set.
	Charts *versions.Charts
	// Cases limits the run to these case names; empty runs all.
	Cases []string
	// Shard and Shards limit the run to the cases with matrix.ShardOf(name, Shards) == Shard.
	// Shards 0 means 1.
	Shard, Shards int
	// Header is copied into the report; the engine fills the version fields it knows.
	Header report.Header
	// DiagnosticsDir receives the diagnostics of failed cases; empty saves none.
	DiagnosticsDir string

	Clock        Clock
	StepTimeout  time.Duration
	PollInterval time.Duration
	// Settle is how many equal results in a row a request needs.
	Settle      int
	MaxAttempts int
	MaxGateRuns int
}

func (e *Engine) defaults() {
	if e.Clock == nil {
		e.Clock = realClock{}
	}
	if e.StepTimeout == 0 {
		e.StepTimeout = DefaultStepTimeout
	}
	if e.PollInterval == 0 {
		e.PollInterval = DefaultPollInterval
	}
	if e.Settle == 0 {
		e.Settle = DefaultSettle
	}
	if e.MaxAttempts == 0 {
		e.MaxAttempts = DefaultMaxAttempts
	}
	if e.MaxGateRuns == 0 {
		e.MaxGateRuns = DefaultMaxGateRuns
	}
	if e.Profile == "" {
		e.Profile = rc.DefaultProfile
	}
	if e.Shards == 0 {
		e.Shards = 1
	}
}

// Run runs every selected case and returns the report. An error means the run
// stopped early; the report still holds every entry recorded so far.
func (e *Engine) Run(ctx context.Context) (*report.Report, error) {
	e.defaults()
	r := &report.Report{Header: e.header()}
	for _, s := range e.Corpus.Skipped() {
		if e.wanted(s.Case) {
			r.Add(report.Entry{Case: s.Case, Minor: e.Minor, Result: report.Skipped, Reason: s.Error()})
		}
	}
	var torun []*rc.Case
	for _, c := range e.Corpus.Cases() {
		switch {
		case !e.wanted(c.Name):
		case !c.AppliesTo(e.Minor):
			e.skipCase(r, c, "out of range for "+e.Minor)
		case c.Profile != e.Profile:
			e.skipCase(r, c, "profile "+c.Profile)
		default:
			torun = append(torun, c)
		}
	}
	if len(torun) == 0 {
		return r, nil
	}
	if e.Installer == nil {
		return e.abort(r, torun, errors.New("no cluster installer"))
	}
	r.Header.Settings = e.settings(torun[0])
	cl, err := e.Installer.Install(ctx, ClusterConfig{Pins: e.Pins, Profile: e.Profile, Settings: r.Header.Settings, Charts: e.charts()})
	if err != nil {
		return e.abort(r, torun, fmt.Errorf("install: %w", err))
	}
	for i, c := range torun {
		if err := e.runCase(ctx, r, cl, c); err != nil {
			_, err = e.abort(r, torun[i+1:], err)
			return r, errors.Join(err, cl.Close(context.WithoutCancel(ctx)))
		}
	}
	return r, cl.Close(context.WithoutCancel(ctx))
}

func (e *Engine) wanted(name string) bool {
	return (len(e.Cases) == 0 || slices.Contains(e.Cases, name)) && matrix.ShardOf(name, e.Shards) == e.Shard
}

func (e *Engine) header() report.Header {
	h := e.Header
	h.Minor, h.Profile = e.Minor, e.Profile
	h.Shard, h.Shards = e.Shard, e.Shards
	h.Kgateway = e.Pins.Kgateway
	if e.Charts != nil {
		// Overridden charts are not the pinned release.
		h.Kgateway, h.ChartOverrides = e.Charts.Kgateway.Version, true
	}
	ch := e.charts()
	h.Charts = []string{report.ChartString(ch.CRDs.Ref, ch.CRDs.Version), report.ChartString(ch.Kgateway.Ref, ch.Kgateway.Version)}
	h.GatewayAPI = e.Pins.GatewayAPI.Version
	h.Kind, h.NodeImage, h.Echo = e.Pins.Kind.Version, e.Pins.Kind.NodeImage, e.Pins.Echo
	return h
}

func (e *Engine) charts() versions.Charts {
	if e.Charts != nil {
		return *e.Charts
	}
	return e.Pins.Charts
}

// settings are the profile's settings (shared by its cases) plus the runner's own.
func (e *Engine) settings(c *rc.Case) map[string]string {
	s := maps.Clone(c.Settings)
	if s == nil {
		s = map[string]string{}
	}
	if slices.Contains(sourceMetadataMinors, e.Minor) {
		s[sourceMetadataKey] = "true"
	}
	return s
}

func (e *Engine) skipCase(r *report.Report, c *rc.Case, reason string) {
	for _, req := range c.Requests {
		r.Add(report.Entry{Case: c.Name, Request: req.Name, Minor: e.Minor, Result: report.Skipped, Reason: reason})
	}
}

// abort records every request of cases as setup-failed and returns err.
func (e *Engine) abort(r *report.Report, cases []*rc.Case, err error) (*report.Report, error) {
	for _, c := range cases {
		e.caseResult(r, c, report.SetupFailed, err.Error())
	}
	return r, err
}

// caseResult records the same result for every request of c that applies to the minor.
func (e *Engine) caseResult(r *report.Report, c *rc.Case, res report.Result, reason string) {
	for _, req := range c.Requests {
		ent := report.Entry{Case: c.Name, Request: req.Name, Minor: e.Minor, Result: res, Reason: reason}
		if exp, ok := req.Expectation(e.Minor); ok {
			ent.Expected, ent.Evidence = report.ExpectedFrom(exp), report.EvidenceFrom(exp.Evidence)
		} else {
			ent.Result, ent.Reason = report.Skipped, "request out of range for "+e.Minor
		}
		r.Add(ent)
	}
}

// runCase sets up, gates, probes and tears down one case. An error stops the run.
func (e *Engine) runCase(ctx context.Context, r *report.Report, cl Cluster, c *rc.Case) error {
	env, err := cl.SetupCase(ctx, c)
	if err != nil {
		e.caseResult(r, c, report.SetupFailed, "setup: "+err.Error())
		if errors.Is(err, ErrTeardown) {
			return fmt.Errorf("case %s: %w", c.Name, err)
		}
		return ctx.Err()
	}
	entries := e.probeCase(ctx, r, env, c)
	checkControls(c, entries)
	var failed []int
	for i, ent := range entries {
		if ent.Result == report.Fail || ent.Result == report.Unstable || ent.Result == report.SetupFailed {
			failed = append(failed, i)
		}
	}
	if len(failed) > 0 && e.DiagnosticsDir != "" {
		// A diagnostics failure does not change the results; the reasons say it.
		if err := env.SaveDiagnostics(ctx, filepath.Join(e.DiagnosticsDir, c.Name)); err != nil {
			for _, i := range failed {
				entries[i].Reason += " (diagnostics not saved: " + err.Error() + ")"
			}
		}
	}
	for _, ent := range entries {
		r.Add(ent)
	}
	if err := env.Teardown(ctx); err != nil {
		return fmt.Errorf("case %s: teardown: %w", c.Name, err)
	}
	return ctx.Err()
}

// checkControls fails a passing no-match request whose control did not pass with
// an identified route (design §5.2): without it, a dead competing route would pass.
func checkControls(c *rc.Case, entries []report.Entry) {
	byName := map[string]report.Entry{}
	for _, ent := range entries {
		byName[ent.Request] = ent
	}
	for i, ent := range entries {
		req := requestNamed(c, ent.Request)
		// An override can turn a no-match into a match, which needs no control.
		if req == nil || req.Control == "" || ent.Result != report.Pass || ent.Expected == nil || ent.Expected.Outcome != string(rc.OutcomeNoMatch) {
			continue
		}
		ctl, ok := byName[req.Control]
		switch {
		case !ok || ctl.Result != report.Pass:
			entries[i].Result, entries[i].Reason = report.Fail, fmt.Sprintf("control %s did not pass (%s)", req.Control, ctl.Result)
		case ctl.Expected == nil || ctl.Expected.Route == "":
			entries[i].Result, entries[i].Reason = report.Fail, fmt.Sprintf("control %s does not identify a route", req.Control)
		}
	}
}

func requestNamed(c *rc.Case, name string) *rc.Request {
	for _, r := range c.Requests {
		if r.Name == name {
			return r
		}
	}
	return nil
}

// probeCase runs the gate and every request, and runs the gate again when the
// probes are invalidated.
func (e *Engine) probeCase(ctx context.Context, r *report.Report, env CaseEnv, c *rc.Case) []report.Entry {
	plan := gate.PlanFor(c, e.Minor)
	base := env.Baseline()
	for run := 1; ; run++ {
		fp, failed := e.runGate(ctx, env, plan, &base)
		if failed != nil {
			return e.caseEntries(c, report.Fail, fmt.Sprintf("gate step %s: %s", failed.Step, failed.Reason), run-1)
		}
		if r.Header.Envoy == "" {
			r.Header.Envoy, _ = env.EnvoyVersion(ctx)
		}
		entries, invalidated := e.probeRequests(ctx, env, c, plan, fp)
		if !invalidated {
			for i := range entries {
				entries[i].GateRestarts = run - 1
			}
			return entries
		}
		if run >= e.MaxGateRuns {
			return e.caseEntries(c, report.Unstable, fmt.Sprintf("probes invalidated %d times", run), run)
		}
	}
}

func (e *Engine) caseEntries(c *rc.Case, res report.Result, reason string, restarts int) []report.Entry {
	var tmp report.Report
	e.caseResult(&tmp, c, res, reason)
	for i := range tmp.Requests {
		if tmp.Requests[i].Result != report.Skipped {
			tmp.Requests[i].GateRestarts = restarts
		}
	}
	return tmp.Requests
}

// runGate polls until the gate passes or one step stays failing past the step
// timeout. Each snapshot gets the time left of that timeout as its deadline.
func (e *Engine) runGate(ctx context.Context, env CaseEnv, plan gate.Plan, base *gate.Baseline) (gate.Fingerprint, *gate.Result) {
	var prev *gate.Snapshot
	var step gate.Step
	since := e.Clock.Now()
	for {
		left := e.StepTimeout - e.Clock.Now().Sub(since)
		sctx, cancel := context.WithTimeout(ctx, max(left, e.PollInterval))
		s, err := env.Snapshot(sctx)
		cancel()
		// A failed snapshot keeps the current step and its start, so it cannot restart the timeout.
		res := gate.Result{Step: step, Reason: fmt.Sprintf("snapshot: %v", err)}
		if step == "" {
			res.Step = gate.StepPod
		}
		if err == nil {
			rebase(base, s)
			res = gate.Check(plan, *base, prev, s)
			if res.Pass {
				return res.Fingerprint, nil
			}
			// Keep the first read of a stable state as the quiet step's earlier read.
			if res.Step != gate.StepQuiet {
				prev = nil
			} else if prev == nil || gate.FingerprintOf(plan, *prev).Changed(gate.FingerprintOf(plan, s)) {
				prev = &s
			}
		}
		if res.Step != step {
			step, since = res.Step, e.Clock.Now()
		}
		if e.Clock.Now().Sub(since) >= e.StepTimeout {
			res.Reason = "timed out: " + res.Reason
			return gate.Fingerprint{}, &res
		}
		if err := e.Clock.Sleep(ctx, e.PollInterval); err != nil {
			res.Reason = err.Error()
			return gate.Fingerprint{}, &res
		}
	}
}

// rebase moves the baseline to a new serving Pod. Envoy's counters start at zero
// in a new Pod, so the new baseline counts every update it rejected or failed.
func rebase(b *gate.Baseline, s gate.Snapshot) {
	var live []gate.Pod
	for _, p := range s.Pods {
		if !p.Deleting {
			live = append(live, p)
		}
	}
	if len(live) == 1 && live[0].Ready && live[0].UID != b.PodUID {
		b.PodUID, b.Counters = live[0].UID, nil
	}
}

// probeRequests sends every request until it settles. It reports invalidated
// when the Pod or a config version moved away from fp.
func (e *Engine) probeRequests(ctx context.Context, env CaseEnv, c *rc.Case, plan gate.Plan, fp gate.Fingerprint) ([]report.Entry, bool) {
	var out []report.Entry
	for _, req := range c.Requests {
		exp, ok := req.Expectation(e.Minor)
		if !ok {
			out = append(out, report.Entry{Case: c.Name, Request: req.Name, Minor: e.Minor, Result: report.Skipped, Reason: "request out of range for " + e.Minor})
			continue
		}
		ent := e.probe(ctx, env, c, req, exp)
		s, err := env.Snapshot(ctx)
		if err != nil || fp.Changed(gate.FingerprintOf(plan, s)) {
			return nil, true
		}
		if ent.Result == report.Pass && exp.Listener != "" && exp.Route != nil {
			if reason := gate.ListenerConsistent(s, *exp.Route, exp.Listener, req.Port, plan.Controller); reason != "" {
				ent.Result, ent.Reason = report.Fail, "listener: "+reason
			}
		}
		out = append(out, ent)
	}
	return out, false
}

// probe sends one request until Settle equal results in a row, then checks it.
func (e *Engine) probe(ctx context.Context, env CaseEnv, c *rc.Case, req *rc.Request, exp rc.Expectation) report.Entry {
	ent := report.Entry{Case: c.Name, Request: req.Name, Minor: e.Minor,
		Expected: report.ExpectedFrom(exp), Evidence: report.EvidenceFrom(exp.Evidence)}
	var last classify.Result
	streak := 0
	for ent.Attempts < e.MaxAttempts && streak < e.Settle {
		ent.Attempts++
		obs, err := env.Send(ctx, req)
		if err != nil {
			ent.Result, ent.Reason = report.SetupFailed, "send: "+err.Error()
			return ent
		}
		var res classify.Result
		switch {
		case obs.Response != nil:
			res = classify.Classify(c, *obs.Response)
		case obs.NoResponse != nil:
			d := nolistener.Decide(*obs.NoResponse)
			if !d.NoListener {
				ent.Result, ent.Reason = report.SetupFailed, d.Reason
				return ent
			}
			res = classify.Refused()
		default:
			ent.Result, ent.Reason = report.SetupFailed, "send returned no observation"
			return ent
		}
		if streak > 0 && sameResult(last, res) {
			streak++
		} else {
			streak = 1
		}
		last = res
	}
	ent.Observed = report.ObservedFrom(last)
	if streak < e.Settle {
		ent.Result, ent.Reason = report.Unstable, fmt.Sprintf("no %d equal results in %d attempts", e.Settle, ent.Attempts)
		return ent
	}
	v := classify.Evaluate(exp, last)
	switch {
	case !v.Pass:
		ent.Result, ent.Reason = report.Fail, v.Reason
	case v.Unprovable:
		ent.Result = report.UnprovableDeclared
	default:
		ent.Result = report.Pass
	}
	return ent
}

// sameResult compares the class, the marker or signature, and the reflected
// chain evidence headers of two results, so every settled response carries
// the same evidence.
func sameResult(a, b classify.Result) bool {
	x, y := report.ObservedFrom(a), report.ObservedFrom(b)
	return x.Class == y.Class && x.Marker == y.Marker && x.Signature == y.Signature &&
		slices.Equal(viaHeaders(a), viaHeaders(b))
}

// viaHeaders returns the chain evidence headers an echo reflected; nil otherwise.
func viaHeaders(r classify.Result) []string {
	if r.Echo == nil {
		return nil
	}
	return r.Echo.HeaderNames(classify.ViaHeaderPrefix)
}
