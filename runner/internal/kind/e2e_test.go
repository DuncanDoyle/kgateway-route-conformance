package kind

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/nolistener"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/report"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/run"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/versions"
)

// The kind end-to-end tests run only with KRC_E2E=1. They need docker, kind and
// helm, and take several minutes. KRC_E2E_WORKDIR holds the kubeconfig and the
// reports (default: a test temp dir); KRC_E2E_KEEP=1 keeps the cluster.

func testCorpus(t *testing.T) *rc.Corpus {
	t.Helper()
	c, err := rc.LoadFS(os.DirFS("testdata/corpus"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestFixturesLoad(t *testing.T) {
	c := testCorpus(t)
	if n := len(c.Cases()); n != 4 {
		t.Fatalf("%d fixture cases, want 4", n)
	}
	tie, _ := c.Case("tie")
	if len(tie.CreateOrder) != 2 || len(tie.CreateOrder[0]) != 2 {
		t.Errorf("tie createOrder %v", tie.CreateOrder)
	}
}

// sharedCluster lets several engine runs use one cluster; the test closes it.
type sharedCluster struct{ *Cluster }

func (sharedCluster) Close(context.Context) error { return nil }

type sharedInstaller struct{ cl run.Cluster }

func (s sharedInstaller) Install(context.Context, run.ClusterConfig) (run.Cluster, error) {
	return s.cl, nil
}

type logWriter struct{ t *testing.T }

func (w logWriter) Write(p []byte) (int, error) {
	w.t.Log(strings.TrimRight(string(p), "\n"))
	return len(p), nil
}

func TestKindE2E(t *testing.T) {
	if os.Getenv("KRC_E2E") != "1" {
		t.Skip("kind end-to-end tests run with KRC_E2E=1")
	}
	work := os.Getenv("KRC_E2E_WORKDIR")
	if work == "" {
		work = t.TempDir()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
	defer cancel()
	pins, err := versions.For("2.5")
	if err != nil {
		t.Fatal(err)
	}
	corpus := testCorpus(t)
	in := &Installer{WorkDir: work, Name: "krc-e2e", Log: logWriter{t}, KeepCluster: os.Getenv("KRC_E2E_KEEP") == "1"}
	start := time.Now()
	rcl, err := in.Install(ctx, run.ClusterConfig{Pins: pins, Profile: rc.DefaultProfile,
		Settings: map[string]string{"KGW_ENABLE_ROUTE_SOURCE_METADATA": "true"}, Charts: pins.Charts})
	if err != nil {
		t.Fatal(err)
	}
	cl := rcl.(*Cluster)
	t.Cleanup(func() {
		if err := cl.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	t.Logf("cluster ready after %s", time.Since(start).Round(time.Second))

	engine := func(cl run.Cluster, cases ...string) *run.Engine {
		return &run.Engine{Corpus: corpus, Minor: "2.5", Pins: pins, Installer: sharedInstaller{cl}, Cases: cases,
			DiagnosticsDir: filepath.Join(work, "diagnostics"),
			Header:         report.Header{CorpusVersion: "test", RunnerVersion: "test"}}
	}
	timed := func(name string, fn func(t *testing.T)) {
		t.Run(name, func(t *testing.T) {
			s := time.Now()
			fn(t)
			t.Logf("%s took %s", name, time.Since(s).Round(time.Second))
		})
	}

	timed("report", func(t *testing.T) {
		testReport(t, ctx, engine(sharedCluster{cl}, "forward", "known-wrong", "tie"), cl, work)
	})
	timed("tie-mismatch", func(t *testing.T) { testTieMismatch(t, ctx, engine(sharedCluster{cl}, "tie"), cl) })
	timed("stale-rds", func(t *testing.T) {
		e := engine(staleCluster{sharedCluster{cl}, t}, "stale")
		e.StepTimeout = 45 * time.Second
		testStale(t, ctx, e)
	})
	timed("tunnel-failure", func(t *testing.T) { testTunnelFailure(t, ctx, cl, corpus) })
	t.Logf("end-to-end run took %s", time.Since(start).Round(time.Second))
}

// testReport runs the forwarding, known-wrong and tie fixtures and checks the written report.
func testReport(t *testing.T, ctx context.Context, e *run.Engine, cl *Cluster, work string) {
	r, err := e.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(work, "report.yaml")
	var buf bytes.Buffer
	if err := report.Write(&buf, r); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	var back report.Report
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	got := map[string]report.Entry{}
	counts := map[report.Result]int{}
	for _, ent := range back.Requests {
		got[ent.Case+"/"+ent.Request] = ent
		counts[ent.Result]++
		t.Logf("%s/%s: %s %s (observed %+v, attempts %d)", ent.Case, ent.Request, ent.Result, ent.Reason, ent.Observed, ent.Attempts)
	}
	tot := back.Totals
	if tot.Total != len(back.Requests) || tot.Total != 6 ||
		tot.Passed+tot.Failed+tot.UnprovableDeclared+tot.Unstable+tot.SetupFailed+tot.Skipped != tot.Total ||
		tot.Passed != counts[report.Pass] || tot.Failed != counts[report.Fail] {
		t.Errorf("totals %+v do not add up over %d entries", tot, len(back.Requests))
	}
	for _, name := range []string{"forward/forward", "forward/chain", "forward/miss", "forward/closed", "tie/tie"} {
		if got[name].Result != report.Pass {
			t.Errorf("%s: %s %s", name, got[name].Result, got[name].Reason)
		}
	}
	if ent := got["forward/chain"]; ent.Evidence["chain"] != string(rc.EvidenceProvenByHeader) {
		t.Errorf("chain evidence %v", ent.Evidence)
	}
	if ent := got["forward/closed"]; ent.Observed == nil || ent.Observed.Class != "refused" {
		t.Errorf("closed observed %+v", ent.Observed)
	}
	if ent := got["known-wrong/wrong-rule"]; ent.Result != report.Fail || !strings.Contains(ent.Reason, "want infra/r#1") {
		t.Errorf("known-wrong: %s %s", ent.Result, ent.Reason)
	}
	if back.Header.Envoy == "" {
		t.Error("no Envoy version in the header")
	}
	ts := cl.checked["tie"]
	byName := map[string]time.Time{}
	for _, rt := range ts {
		byName[rt.Route.Name] = rt.Created
	}
	t.Logf("tie timestamps: %v", ts)
	if len(ts) != 3 || !byName["first"].Equal(byName["second"]) || !byName["third"].After(byName["first"]) {
		t.Errorf("tie timestamps not checked as expected: %v", ts)
	}
	t.Logf("report written to %s: %+v", path, tot)
}

// testTieMismatch forces the tie group across a second boundary on every try.
func testTieMismatch(t *testing.T, ctx context.Context, e *run.Engine, cl *Cluster) {
	cl.beforeCreate = func(group, index int) {
		if group == 0 && index == 1 {
			time.Sleep(1100 * time.Millisecond)
		}
	}
	defer func() { cl.beforeCreate = nil }()
	r, err := e.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Requests) != 1 {
		t.Fatalf("entries %+v", r.Requests)
	}
	ent := r.Requests[0]
	t.Logf("tie with forced mismatch: %s %s", ent.Result, ent.Reason)
	if ent.Result != report.SetupFailed || !strings.Contains(ent.Reason, "after 3 tries") || !strings.Contains(ent.Reason, "createOrder timestamps") {
		t.Errorf("got %s %q", ent.Result, ent.Reason)
	}
}

func testStale(t *testing.T, ctx context.Context, e *run.Engine) {
	r, err := e.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ent := r.Requests[0]
	t.Logf("stale fixture: %s %s", ent.Result, ent.Reason)
	if ent.Result != report.Fail || !strings.Contains(ent.Reason, "gate step") {
		t.Errorf("stale fixture passed the gate: %s %q", ent.Result, ent.Reason)
	}
}

// staleCluster sets the stale fixture up, waits until the proxy serves it, cuts
// the proxy's xDS connection (NetworkPolicy plus a controller restart) and then
// edits the route, so status moves on while the proxy's config does not.
type staleCluster struct {
	sharedCluster
	t *testing.T
}

func (s staleCluster) SetupCase(ctx context.Context, c *rc.Case) (run.CaseEnv, error) {
	renv, err := s.Cluster.SetupCase(ctx, c)
	if err != nil {
		return nil, err
	}
	env := renv.(*caseEnv)
	req := c.Requests[0]
	err = poll(ctx, time.Second, 2*time.Minute, "proxy serves the stale fixture", func(ctx context.Context) (bool, error) {
		if _, err := env.Snapshot(ctx); err != nil || env.serving == nil {
			return false, err
		}
		obs, err := env.Send(ctx, req)
		return err == nil && obs.Response != nil && bytes.Contains(obs.Response.Body, []byte(`"echo-s"`)), err
	})
	if err != nil {
		return env, err
	}
	pod := env.serving
	stats, _, _, err := env.admin(ctx, pod, false)
	if err != nil {
		return env, err
	}
	env.base.PodUID, env.base.Counters = string(pod.UID), stats

	np := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy",
		"metadata": map[string]any{"name": "block-xds", "namespace": "infra"},
		"spec": map[string]any{
			"podSelector": map[string]any{"matchLabels": map[string]any{gatewayNameLabel: "gw"}},
			"policyTypes": []any{"Egress"},
			"egress": []any{map[string]any{"ports": []any{
				map[string]any{"protocol": "TCP", "port": int64(1), "endPort": int64(9976)},
				map[string]any{"protocol": "TCP", "port": int64(9978), "endPort": int64(65535)},
				map[string]any{"protocol": "UDP", "port": int64(1), "endPort": int64(65535)},
			}}},
		},
	}}
	if _, err := env.cl.c.apply(ctx, np); err != nil {
		return env, err
	}
	time.Sleep(3 * time.Second)
	if err := restartController(ctx, env.cl); err != nil {
		return env, err
	}
	_, dump, _, err := env.admin(ctx, pod, false)
	if err != nil {
		return env, err
	}
	env.base.RouteVersions = map[string]string{}
	for _, r := range dump.RouteConfigs {
		env.base.RouteVersions[r.Name] = r.VersionInfo
	}
	var route rc.Object
	for _, o := range c.Objects {
		if o.Kind == "HTTPRoute" {
			route = o
		}
	}
	u, err := toUnstructured(route)
	if err != nil {
		return env, err
	}
	rules, _, _ := unstructured.NestedSlice(u.Object, "spec", "rules")
	rules = append(rules, map[string]any{
		"matches":     []any{map[string]any{"path": map[string]any{"type": "PathPrefix", "value": "/edited"}}},
		"backendRefs": []any{map[string]any{"name": "echo-s", "port": int64(8080)}},
	})
	if err := unstructured.SetNestedSlice(u.Object, rules, "spec", "rules"); err != nil {
		return env, err
	}
	s.t.Logf("xDS cut; editing HTTPRoute %s/%s", u.GetNamespace(), u.GetName())
	return env, env.write(ctx, u)
}

// restartController restarts the kgateway Deployment and waits for the rollout.
func restartController(ctx context.Context, cl *Cluster) error {
	deps := cl.c.kube.AppsV1().Deployments(Namespace)
	patch := `{"spec":{"template":{"metadata":{"annotations":{"krc.test/restartedAt":"` + time.Now().Format(time.RFC3339Nano) + `"}}}}}`
	if _, err := deps.Patch(ctx, "kgateway", types.StrategicMergePatchType, []byte(patch), metav1.PatchOptions{}); err != nil {
		return err
	}
	return poll(ctx, time.Second, 3*time.Minute, "kgateway rollout", func(ctx context.Context) (bool, error) {
		d, err := deps.Get(ctx, "kgateway", metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		return rolledOut(d), nil
	})
}

func rolledOut(d *appsv1.Deployment) bool {
	want := int32(1)
	if d.Spec.Replicas != nil {
		want = *d.Spec.Replicas
	}
	st := d.Status
	return st.ObservedGeneration >= d.Generation && st.UpdatedReplicas == want && st.Replicas == want && st.AvailableReplicas == want
}

// testTunnelFailure deletes the serving proxy Pod, then sends the no-listener
// request to it: the decision must be setup-failed, never no-listener.
func testTunnelFailure(t *testing.T, ctx context.Context, cl *Cluster, corpus *rc.Corpus) {
	c, _ := corpus.Case("forward")
	renv, err := cl.SetupCase(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	env := renv.(*caseEnv)
	defer func() {
		if err := env.Teardown(context.WithoutCancel(ctx)); err != nil {
			t.Error(err)
		}
	}()
	reqs := map[string]*rc.Request{}
	for _, r := range c.Requests {
		reqs[r.Name] = r
	}
	err = poll(ctx, time.Second, 2*time.Minute, "proxy serves the forward fixture", func(ctx context.Context) (bool, error) {
		if _, err := env.Snapshot(ctx); err != nil || env.serving == nil {
			return false, err
		}
		obs, err := env.Send(ctx, reqs["forward"])
		return err == nil && obs.Response != nil && obs.Response.Status == 200, err
	})
	if err != nil {
		t.Fatal(err)
	}
	obs, err := env.Send(ctx, reqs["closed"])
	if err != nil || obs.NoResponse == nil {
		t.Fatalf("closed before the deletion: %+v %v", obs, err)
	}
	if d := nolistener.Decide(*obs.NoResponse); !d.NoListener {
		t.Fatalf("closed before the deletion is not no-listener: %s", d.Reason)
	}
	t.Logf("before the deletion, error stream: %s", obs.NoResponse.ErrorStream)

	pod := env.serving
	if err := cl.c.kube.CoreV1().Pods(pod.Namespace).Delete(ctx, pod.Name, metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	obs, err = env.Send(ctx, reqs["closed"])
	if err != nil {
		t.Logf("send after the deletion failed outright (setup-failed): %v", err)
		return
	}
	if obs.Response != nil {
		t.Fatalf("got a response from a deleted Pod: %d", obs.Response.Status)
	}
	d := nolistener.Decide(*obs.NoResponse)
	t.Logf("after the deletion: no-listener=%v, reason: %s", d.NoListener, d.Reason)
	if d.NoListener || d.Reason == "" {
		t.Errorf("tunnel failure decided as %+v", d)
	}
}
