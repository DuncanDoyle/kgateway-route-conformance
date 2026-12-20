package run

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/classify"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/corpustest"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/envoyadmin"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/gate"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/nolistener"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/report"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/versions"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time { return c.t }

func (c *fakeClock) Sleep(_ context.Context, d time.Duration) error {
	c.t = c.t.Add(d)
	return nil
}

const uid = "pod-1"

// fakeEnv serves a converged proxy for the sample case.
type fakeEnv struct {
	clock *fakeClock
	snaps int
	// mutate changes the n-th snapshot (from 1).
	mutate func(n int, s *gate.Snapshot)
	// respond overrides the response per path; nil uses the converged answers.
	respond func(path string, attempt int) Observation
	// snapErr fails the n-th snapshot (from 1) when it returns an error.
	snapErr  func(n int) error
	attempts map[string]int
	torndown bool
}

func (f *fakeEnv) Baseline() gate.Baseline {
	return gate.Baseline{PodUID: uid, LastWrite: time.Date(2026, 11, 30, 14, 33, 9, 0, time.UTC)}
}

func (f *fakeEnv) Snapshot(context.Context) (gate.Snapshot, error) {
	f.snaps++
	if f.snapErr != nil {
		if err := f.snapErr(f.snaps); err != nil {
			return gate.Snapshot{}, err
		}
	}
	s := gate.Snapshot{
		At:     f.clock.Now(),
		Pods:   []gate.Pod{{UID: uid, Ready: true}},
		Routes: sampleRoutes(),
		Gateway: map[string]any{
			"metadata": map[string]any{"name": "gw", "namespace": "infra", "generation": float64(1)},
			"spec":     map[string]any{"listeners": []any{map[string]any{"name": "http", "port": float64(8080)}}},
			"status": map[string]any{"conditions": []any{
				map[string]any{"type": "Programmed", "status": "True", "observedGeneration": float64(1)},
			}},
		},
		Stats: envoyadmin.Stats{"control_plane.connected_state": 1, "http.http.rds.listener~8080.update_rejected": 0},
		ConfigDump: envoyadmin.ConfigDump{
			Listeners: []envoyadmin.Listener{{Name: "listener~8080", Port: 8080, Active: true, VersionInfo: "1", RouteConfigNames: []string{"listener~8080"}}},
			RouteConfigs: []envoyadmin.RouteConfig{{Name: "listener~8080", VersionInfo: "7",
				LastUpdated: time.Date(2026, 11, 30, 14, 33, 10, 0, time.UTC),
				Clusters:    []string{"kube_team-a_echo-a_8080", "kube_team-a_echo-b_8080", "kube_infra_shared_8080"}}},
		},
		Clusters: envoyadmin.Clusters{
			"kube_team-a_echo-a_8080": {Hosts: 1, Healthy: 1},
			"kube_team-a_echo-b_8080": {Hosts: 1, Healthy: 1},
		},
	}
	if f.mutate != nil {
		f.mutate(f.snaps, &s)
	}
	return s, nil
}

// sampleRoutes are the sample case's routes, Accepted by kgateway at generation 1.
func sampleRoutes() []map[string]any {
	accepted := func(kind, ns, name string) any {
		return map[string]any{"controllerName": gate.DefaultController,
			"parentRef":  map[string]any{"group": "gateway.networking.k8s.io", "kind": kind, "namespace": ns, "name": name},
			"conditions": []any{map[string]any{"type": "Accepted", "status": "True", "observedGeneration": float64(1)}}}
	}
	route := func(ns, name string, spec map[string]any, parent any) map[string]any {
		return map[string]any{"metadata": map[string]any{"namespace": ns, "name": name, "generation": float64(1)},
			"spec": spec, "status": map[string]any{"parents": []any{parent}}}
	}
	gw := []any{map[string]any{"name": "gw"}}
	delegate := map[string]any{"backendRefs": []any{map[string]any{"kind": "HTTPRoute", "name": "child", "namespace": "team-a"}}}
	return []map[string]any{
		route("infra", "parent", map[string]any{"parentRefs": gw, "rules": []any{delegate, delegate}}, accepted("Gateway", "infra", "gw")),
		route("team-a", "child", map[string]any{"parentRefs": []any{map[string]any{"kind": "HTTPRoute", "name": "parent", "namespace": "infra"}}},
			accepted("HTTPRoute", "infra", "parent")),
		route("infra", "shared-one", map[string]any{"parentRefs": gw}, accepted("Gateway", "infra", "gw")),
		route("infra", "shared-two", map[string]any{"parentRefs": gw}, accepted("Gateway", "infra", "gw")),
	}
}

func echo(service, namespace string, via ...string) Observation {
	headers := map[string][]string{"User-Agent": {"Go-http-client/1.1"}}
	for _, v := range via {
		headers[v] = []string{"1"}
	}
	body, _ := json.Marshal(map[string]any{"service": service, "namespace": namespace, "headers": headers})
	return Observation{Response: &classify.Response{Status: 200, Body: body}}
}

func refusal() Observation {
	pod := gate.Pod{UID: uid, Ready: true}
	return Observation{NoResponse: &nolistener.Evidence{
		Port: 8099, PodBefore: pod, PodAfter: pod,
		ErrorStream: "dial tcp4 127.0.0.1:8099: connect: connection refused",
	}}
}

func converged(path string) Observation {
	switch path {
	case "/a/1":
		return echo("echo-a", "team-a", "X-Rc-Via-Infra.parent.0")
	case "/b/1":
		return echo("echo-b", "team-a", "X-Rc-Via-Infra.parent.1")
	case "/r":
		return Observation{Response: &classify.Response{Status: 302, Header: http.Header{"Location": {"http://example.com/new"}}}}
	case "/s1":
		return echo("shared", "infra")
	default:
		return Observation{Response: &classify.Response{Status: 404}}
	}
}

func (f *fakeEnv) Send(_ context.Context, r *rc.Request) (Observation, error) {
	key := r.Name
	f.attempts[key]++
	if r.Port == 8099 {
		return refusal(), nil
	}
	if f.respond != nil {
		return f.respond(r.Path, f.attempts[key]), nil
	}
	return converged(r.Path), nil
}

func (f *fakeEnv) EnvoyVersion(context.Context) (string, error) { return "x/1.39.6/Clean", nil }

func (f *fakeEnv) SaveDiagnostics(context.Context, string) error { return nil }

func (f *fakeEnv) Teardown(context.Context) error { f.torndown = true; return nil }

type fakeCluster struct {
	env    CaseEnv
	closed bool
}

func (c *fakeCluster) SetupCase(context.Context, *rc.Case) (CaseEnv, error) { return c.env, nil }

func (c *fakeCluster) Close(context.Context) error { c.closed = true; return nil }

type fakeInstaller struct {
	cluster *fakeCluster
	cfg     ClusterConfig
}

func (i *fakeInstaller) Install(_ context.Context, cfg ClusterConfig) (Cluster, error) {
	i.cfg = cfg
	return i.cluster, nil
}

func engine(t *testing.T, env *fakeEnv) (*Engine, *fakeInstaller) {
	t.Helper()
	pins, err := versions.For("2.5")
	if err != nil {
		t.Fatal(err)
	}
	env.clock = &fakeClock{t: time.Date(2026, 11, 30, 14, 33, 12, 0, time.UTC)}
	env.attempts = map[string]int{}
	inst := &fakeInstaller{cluster: &fakeCluster{env: env}}
	return &Engine{Corpus: corpustest.Corpus(t), Minor: "2.5", Pins: pins, Installer: inst, Clock: env.clock}, inst
}

func results(r *report.Report) map[string]report.Entry {
	m := map[string]report.Entry{}
	for _, e := range r.Requests {
		m[e.Request] = e
	}
	return m
}

func TestRunPasses(t *testing.T) {
	env := &fakeEnv{}
	e, inst := engine(t, env)
	r, err := e.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.Totals != (report.Totals{Total: 6, Passed: 5, UnprovableDeclared: 1}) {
		t.Errorf("totals %+v", r.Totals)
		for _, ent := range r.Requests {
			t.Logf("%s: %s %s", ent.Request, ent.Result, ent.Reason)
		}
	}
	if got := results(r)["closed"]; got.Observed.Class != string(classify.ClassRefused) || got.Attempts != 3 {
		t.Errorf("closed: %+v", got)
	}
	if inst.cfg.Settings["KGW_ENABLE_ROUTE_SOURCE_METADATA"] != "true" || !env.torndown || !inst.cluster.closed {
		t.Errorf("settings %v, torn down %v, closed %v", inst.cfg.Settings, env.torndown, inst.cluster.closed)
	}
	if r.Header.Envoy == "" || r.Header.Kgateway != "v2.5.3" || len(r.Header.Charts) != 2 {
		t.Errorf("header %+v", r.Header)
	}
}

func TestRunGateTimesOut(t *testing.T) {
	env := &fakeEnv{mutate: func(_ int, s *gate.Snapshot) { s.Stats["control_plane.connected_state"] = 0 }}
	e, _ := engine(t, env)
	r, err := e.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.Totals.Failed != 6 {
		t.Fatalf("totals %+v", r.Totals)
	}
	if reason := r.Requests[0].Reason; !strings.Contains(reason, "gate step connected") || !strings.Contains(reason, "timed out") {
		t.Errorf("reason %q", reason)
	}
}

func TestRunRejectedRDSDuringGate(t *testing.T) {
	// The counter grows after the first read: the gate must not pass.
	env := &fakeEnv{mutate: func(n int, s *gate.Snapshot) {
		if n > 1 {
			s.Stats["http.http.rds.listener~8080.update_rejected"] = 1
		}
	}}
	e, _ := engine(t, env)
	r, _ := e.Run(context.Background())
	if r.Totals.Failed != 6 || !strings.Contains(r.Requests[0].Reason, "update_rejected") {
		t.Errorf("totals %+v, reason %q", r.Totals, r.Requests[0].Reason)
	}
}

func TestRunUnsettled(t *testing.T) {
	env := &fakeEnv{respond: func(path string, attempt int) Observation {
		if path == "/a/1" && attempt%2 == 0 {
			return echo("echo-b", "team-a")
		}
		return converged(path)
	}}
	e, _ := engine(t, env)
	r, _ := e.Run(context.Background())
	got := results(r)["via-a"]
	if got.Result != report.Unstable || got.Attempts != DefaultMaxAttempts {
		t.Errorf("via-a: %+v", got)
	}
}

func TestRunInvalidation(t *testing.T) {
	// Probe invalidation: the restart count moves once, after the gate passed.
	gatePassed := 0
	env := &fakeEnv{}
	env.mutate = func(n int, s *gate.Snapshot) {
		if gatePassed == 0 && n == 4 {
			gatePassed = n
		}
		if gatePassed > 0 && n > gatePassed {
			s.Pods[0].Restarts = 1
		}
	}
	e, _ := engine(t, env)
	r, _ := e.Run(context.Background())
	for _, ent := range r.Requests {
		if ent.GateRestarts != 1 || (ent.Result != report.Pass && ent.Result != report.UnprovableDeclared) {
			t.Errorf("%s: %s, gate restarts %d (%s)", ent.Request, ent.Result, ent.GateRestarts, ent.Reason)
		}
	}
}

func TestRunInvalidatedTooOften(t *testing.T) {
	// Every request's probes move the route version, so no gate run survives them.
	env := &fakeEnv{}
	env.mutate = func(_ int, s *gate.Snapshot) {
		sends := 0
		for _, n := range env.attempts {
			sends += n
		}
		s.ConfigDump.RouteConfigs[0].VersionInfo = fmt.Sprint(sends)
	}
	e, _ := engine(t, env)
	r, _ := e.Run(context.Background())
	if r.Totals.Unstable != 6 || !strings.Contains(r.Requests[0].Reason, "invalidated 3 times") {
		t.Errorf("totals %+v, reason %q", r.Totals, r.Requests[0].Reason)
	}
}

func TestRunListenerInconsistent(t *testing.T) {
	// The parent is not Accepted, so the child does not reach listener http through it.
	env := &fakeEnv{mutate: func(_ int, s *gate.Snapshot) {
		ps := s.Routes[0]["status"].(map[string]any)["parents"].([]any)[0].(map[string]any)
		ps["conditions"].([]any)[0].(map[string]any)["status"] = "False"
	}}
	e, _ := engine(t, env)
	r, _ := e.Run(context.Background())
	got := results(r)["via-a"]
	if got.Result != report.Fail || !strings.Contains(got.Reason, "listener: HTTPRoute team-a/child is not Accepted") {
		t.Errorf("via-a: %+v", got)
	}
	if got := results(r)["via-b"]; got.Result != report.Pass {
		t.Errorf("via-b without a listener expectation: %+v", got)
	}
}

func TestRunTunnelFailure(t *testing.T) {
	env := &fakeEnv{}
	e, _ := engine(t, env)
	e.Installer.(*fakeInstaller).cluster.env = &tunnelEnv{env}
	r, _ := e.Run(context.Background())
	got := results(r)["closed"]
	if got.Result != report.SetupFailed || !strings.Contains(got.Reason, "tunnel failure") {
		t.Errorf("closed: %+v", got)
	}
}

// tunnelEnv loses the Pod's sandbox on the no-listener probe.
type tunnelEnv struct{ *fakeEnv }

func (t *tunnelEnv) Send(ctx context.Context, r *rc.Request) (Observation, error) {
	if r.Port == 8099 {
		o := refusal()
		o.NoResponse.ErrorStream = `network namespace for sandbox "b40868d714a8" is closed`
		return o, nil
	}
	return t.fakeEnv.Send(ctx, r)
}

func TestRunSkipsOutOfRange(t *testing.T) {
	env := &fakeEnv{}
	e, inst := engine(t, env)
	e.Minor = "2.4"
	r, err := e.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.Totals.Skipped != 6 || r.Totals.Total != 6 || inst.cfg.Pins.Minor != "" {
		t.Errorf("totals %+v; installed %v", r.Totals, inst.cfg.Pins.Minor != "")
	}
}

// The sample case is in shard 1 of 2 (FNV-1a of "sample" mod 2), so shard 0
// is empty: it installs nothing and reports nothing, with its shard in the header.
func TestRunShards(t *testing.T) {
	for _, tt := range []struct {
		shard, total int
		installed    bool
	}{{0, 0, false}, {1, 6, true}} {
		env := &fakeEnv{}
		e, inst := engine(t, env)
		e.Shard, e.Shards = tt.shard, 2
		r, err := e.Run(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if r.Totals.Total != tt.total || (inst.cfg.Pins.Minor != "") != tt.installed {
			t.Errorf("shard %d: totals %+v, installed %v", tt.shard, r.Totals, inst.cfg.Pins.Minor != "")
		}
		if r.Header.Shard != tt.shard || r.Header.Shards != 2 {
			t.Errorf("shard %d: header shard %d of %d", tt.shard, r.Header.Shard, r.Header.Shards)
		}
	}
}

func TestRunWithoutInstaller(t *testing.T) {
	env := &fakeEnv{}
	e, _ := engine(t, env)
	e.Installer = nil
	r, err := e.Run(context.Background())
	if err == nil || r.Totals.SetupFailed != 6 {
		t.Errorf("err %v, totals %+v", err, r.Totals)
	}
}

func TestRunStartupRejectionNotAbsorbed(t *testing.T) {
	// The proxy rejected an RDS update before the gate's first read: the counter
	// is above the baseline in every snapshot, so the gate must not pass.
	env := &fakeEnv{mutate: func(_ int, s *gate.Snapshot) { s.Stats["http.http.rds.listener~8080.update_rejected"] = 1 }}
	e, _ := engine(t, env)
	r, _ := e.Run(context.Background())
	if r.Totals.Failed != 6 || !strings.Contains(r.Requests[0].Reason, "update_rejected") {
		t.Errorf("totals %+v, reason %q", r.Totals, r.Requests[0].Reason)
	}
}

func TestRunPodReplacedRebases(t *testing.T) {
	// The serving Pod is replaced before the gate passes: the new Pod's counters
	// start at zero, and the gate passes on it.
	env := &fakeEnv{mutate: func(n int, s *gate.Snapshot) {
		if n > 2 {
			s.Pods[0].UID = "pod-2"
		}
	}}
	e, _ := engine(t, env)
	r, _ := e.Run(context.Background())
	if r.Totals.Passed != 5 {
		t.Errorf("totals %+v", r.Totals)
	}
}

func TestRunUnprovableSkipsListenerCheck(t *testing.T) {
	// shared declares a listener, but an unprovable request checks the outcome only.
	env := &fakeEnv{mutate: func(_ int, s *gate.Snapshot) {
		ps := s.Routes[2]["status"].(map[string]any)["parents"].([]any)[0].(map[string]any)
		ps["conditions"].([]any)[0].(map[string]any)["status"] = "False"
	}}
	e, _ := engine(t, env)
	r, _ := e.Run(context.Background())
	if got := results(r)["shared"]; got.Result != report.UnprovableDeclared {
		t.Errorf("shared: %+v", got)
	}
}

func TestRunControlFails(t *testing.T) {
	// miss names via-b as its control; via-b answers from the wrong marker.
	env := &fakeEnv{respond: func(path string, _ int) Observation {
		if path == "/b/1" {
			return echo("echo-a", "team-a", "X-Rc-Via-Infra.parent.1")
		}
		return converged(path)
	}}
	e, _ := engine(t, env)
	r, _ := e.Run(context.Background())
	got := results(r)["miss"]
	if got.Result != report.Fail || !strings.Contains(got.Reason, "control via-b did not pass") {
		t.Errorf("miss: %+v", got)
	}
}

func TestRunChartOverridesInHeader(t *testing.T) {
	env := &fakeEnv{}
	e, _ := engine(t, env)
	ch := e.Pins.Charts
	ch.Kgateway.Version = "v2.5.3-build.1"
	e.Charts = &ch
	r, _ := e.Run(context.Background())
	if !r.Header.ChartOverrides || r.Header.Kgateway != "v2.5.3-build.1" {
		t.Errorf("header %+v", r.Header)
	}
}

// diagEnv fails every request and cannot save diagnostics.
type diagEnv struct{ *fakeEnv }

func (d *diagEnv) SaveDiagnostics(context.Context, string) error { return errors.New("disk full") }

func TestRunDiagnosticsErrorReported(t *testing.T) {
	env := &fakeEnv{mutate: func(_ int, s *gate.Snapshot) { s.Stats["control_plane.connected_state"] = 0 }}
	e, inst := engine(t, env)
	inst.cluster.env = &diagEnv{env}
	e.DiagnosticsDir = t.TempDir()
	r, _ := e.Run(context.Background())
	if !strings.Contains(r.Requests[0].Reason, "diagnostics not saved: disk full") {
		t.Errorf("reason %q", r.Requests[0].Reason)
	}
}

// teardownCluster fails setup and the teardown after it.
type teardownCluster struct{ fakeCluster }

func (c *teardownCluster) SetupCase(context.Context, *rc.Case) (CaseEnv, error) {
	return nil, fmt.Errorf("apply: boom; %w: namespace stuck", ErrTeardown)
}

func TestRunStopsWhenTeardownFails(t *testing.T) {
	env := &fakeEnv{}
	e, _ := engine(t, env)
	tc := &teardownCluster{}
	e.Installer = installerFunc(func() Cluster { return tc })
	r, err := e.Run(context.Background())
	if !errors.Is(err, ErrTeardown) || r.Totals.SetupFailed != 6 || !tc.closed {
		t.Errorf("err %v, totals %+v, closed %v", err, r.Totals, tc.closed)
	}
}

type installerFunc func() Cluster

func (f installerFunc) Install(context.Context, ClusterConfig) (Cluster, error) { return f(), nil }

func TestRunSnapshotErrorsKeepTheStepTimeout(t *testing.T) {
	// Every other snapshot fails while the proxy stays disconnected. The failures
	// must not restart the connected step's timeout.
	env := &fakeEnv{
		mutate: func(_ int, s *gate.Snapshot) { s.Stats["control_plane.connected_state"] = 0 },
		snapErr: func(n int) error {
			if n%2 == 0 {
				return errors.New("admin read timed out")
			}
			return nil
		},
	}
	e, _ := engine(t, env)
	r, _ := e.Run(context.Background())
	if reason := r.Requests[0].Reason; r.Totals.Failed != 6 || !strings.Contains(reason, "timed out") {
		t.Errorf("totals %+v, reason %q", r.Totals, reason)
	}
	if env.snaps > 2*int(DefaultStepTimeout/DefaultPollInterval)+4 {
		t.Errorf("%d snapshots: the timeout restarted", env.snaps)
	}
}

func TestControlOnlyForNoMatch(t *testing.T) {
	// An override made miss a match on this minor: its failed control does not apply.
	c := corpustest.Case(t, "sample")
	entries := []report.Entry{
		{Request: "via-b", Result: report.Fail, Expected: &report.Expected{Outcome: "match", Route: "team-a/child"}},
		{Request: "miss", Result: report.Pass, Expected: &report.Expected{Outcome: "match", Route: "infra/parent"}},
	}
	checkControls(c, entries)
	if entries[1].Result != report.Pass {
		t.Errorf("match failed by a control: %+v", entries[1])
	}
	entries[1].Expected = &report.Expected{Outcome: "no-match"}
	checkControls(c, entries)
	if entries[1].Result != report.Fail {
		t.Errorf("no-match passed with a failed control: %+v", entries[1])
	}
	// A control that passed but names no route does not count either.
	entries[0] = report.Entry{Request: "via-b", Result: report.Pass, Expected: &report.Expected{Outcome: "match"}}
	entries[1] = report.Entry{Request: "miss", Result: report.Pass, Expected: &report.Expected{Outcome: "no-match"}}
	checkControls(c, entries)
	if entries[1].Result != report.Fail || !strings.Contains(entries[1].Reason, "does not identify a route") {
		t.Errorf("control without a route: %+v", entries[1])
	}
}

// TestRunSettlesOnChainHeaders checks that responses with the wrong evidence
// headers do not count toward settling: two wrong ones, then the right one,
// must not pass after three attempts.
func TestRunSettlesOnChainHeaders(t *testing.T) {
	env := &fakeEnv{respond: func(path string, attempt int) Observation {
		if path == "/a/1" && attempt <= 2 {
			return echo("echo-a", "team-a", "X-Rc-Via-Infra.parent.1")
		}
		return converged(path)
	}}
	e, _ := engine(t, env)
	r, _ := e.Run(context.Background())
	got := results(r)["via-a"]
	if got.Result != report.Pass || got.Attempts != 2+DefaultSettle {
		t.Errorf("via-a: %+v", got)
	}
}
