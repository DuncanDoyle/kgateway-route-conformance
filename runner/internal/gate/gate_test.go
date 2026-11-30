package gate

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/corpustest"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/envoyadmin"
)

const podUID = "a5270c4b-1ad0-49c6-9372-98d8ba6c2de5"

var (
	// lastWrite is the managedFields time of the edit of infra/parent (generation 2).
	lastWrite = time.Date(2026, 11, 30, 15, 16, 8, 0, time.UTC)
	readAt    = time.Date(2026, 11, 30, 15, 16, 17, 0, time.UTC)
)

func readFile(t *testing.T, path ...string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(path...))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// recorded builds a converged snapshot from the recorded admin output and objects.
func recorded(t *testing.T) Snapshot {
	t.Helper()
	admin := func(name string) []byte { return readFile(t, "..", "envoyadmin", "testdata", name) }
	stats, err := envoyadmin.ParseStats(admin("stats.txt"))
	if err != nil {
		t.Fatal(err)
	}
	dump, err := envoyadmin.ParseConfigDump(admin("config_dump.json"))
	if err != nil {
		t.Fatal(err)
	}
	clusters, err := envoyadmin.ParseClusters(admin("clusters.json"))
	if err != nil {
		t.Fatal(err)
	}
	var gw map[string]any
	if err := json.Unmarshal(readFile(t, "testdata", "gateway.json"), &gw); err != nil {
		t.Fatal(err)
	}
	var routes struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(readFile(t, "testdata", "routes.json"), &routes); err != nil {
		t.Fatal(err)
	}
	return Snapshot{
		At:         readAt,
		Pods:       []Pod{{UID: podUID, Ready: true}},
		Gateway:    gw,
		Routes:     routes.Items,
		Stats:      stats,
		ConfigDump: dump,
		Clusters:   clusters,
	}
}

func plan() Plan {
	return Plan{
		Ports:      []int{8080},
		Backends:   []Backend{{Port: 8080, Marker: rc.ServicePort{Namespace: "team-a", Name: "echo-a", Port: 8080}, Cluster: "kube_team-a_echo-a_8080"}},
		Controller: DefaultController,
	}
}

// baseline is the state before the case's last write: an older route version and
// the same counters as the recorded stats.
func baseline(s Snapshot) Baseline {
	return Baseline{
		PodUID:        podUID,
		Counters:      maps.Clone(s.Stats),
		RouteVersions: map[string]string{"listener~8080": "5214001880315542127"},
		LastWrite:     lastWrite,
	}
}

// previous is the same state read one quiet period earlier.
func previous(s Snapshot) *Snapshot {
	p := s
	p.At = s.At.Add(-QuietPeriod)
	return &p
}

func TestGatePasses(t *testing.T) {
	s := recorded(t)
	got := Check(plan(), baseline(s), previous(s), s)
	if !got.Pass {
		t.Fatalf("gate failed at %s: %s", got.Step, got.Reason)
	}
	want := map[string]string{"listener/listener~8080": "4868590658459950969", "route/listener~8080": "3808520053754832587"}
	if got.Fingerprint.PodUID != podUID || !maps.Equal(got.Fingerprint.Versions, want) {
		t.Errorf("fingerprint %+v", got.Fingerprint)
	}
}

func TestListenerLastUpdatedNotRequired(t *testing.T) {
	s := recorded(t)
	l, _ := s.ConfigDump.ActiveListenerOn(8080)
	if !l.LastUpdated.Before(lastWrite) {
		t.Fatalf("fixture: listener last_updated %s is not before the last write", l.LastUpdated)
	}
	if got := Check(plan(), baseline(s), previous(s), s); !got.Pass {
		t.Errorf("gate failed at %s: %s", got.Step, got.Reason)
	}
}

func TestGateBlocks(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(s *Snapshot, b *Baseline, prev **Snapshot)
		step   Step
	}{
		{"rejected RDS", func(s *Snapshot, _ *Baseline, _ **Snapshot) {
			s.Stats["http.http_8080.rds.listener~8080.update_rejected"]++
		}, StepConnected},
		{"rejected LDS", func(s *Snapshot, _ *Baseline, _ **Snapshot) {
			s.Stats["listener_manager.lds.update_rejected"]++
		}, StepConnected},
		{"update_failure grows while connected_state is 1", func(s *Snapshot, _ *Baseline, _ **Snapshot) {
			s.Stats["cluster_manager.cds.update_failure"] += 3
		}, StepConnected},
		{"disconnected", func(s *Snapshot, _ *Baseline, _ **Snapshot) {
			s.Stats["control_plane.connected_state"] = 0
		}, StepConnected},
		{"unchanged route version_info", func(s *Snapshot, b *Baseline, _ **Snapshot) {
			b.RouteVersions["listener~8080"] = "3808520053754832587"
		}, StepConfig},
		{"route config older than the last write", func(s *Snapshot, b *Baseline, _ **Snapshot) {
			b.LastWrite = time.Date(2026, 11, 30, 15, 16, 9, 0, time.UTC)
		}, StepConfig},
		{"no listener on a sent-to port", func(s *Snapshot, _ *Baseline, _ **Snapshot) {
			s.ConfigDump.Listeners = slices.DeleteFunc(slices.Clone(s.ConfigDump.Listeners), func(l envoyadmin.Listener) bool { return l.Port == 8080 })
		}, StepConfig},
		{"warming listener update", func(s *Snapshot, _ *Baseline, _ **Snapshot) {
			s.ConfigDump.Listeners = slices.Clone(s.ConfigDump.Listeners)
			for i := range s.ConfigDump.Listeners {
				s.ConfigDump.Listeners[i].Warming = true
			}
		}, StepConfig},
		{"two proxy Pods", func(s *Snapshot, _ *Baseline, _ **Snapshot) {
			s.Pods = append(s.Pods, Pod{UID: "other", Ready: true})
		}, StepPod},
		{"Pod not ready", func(s *Snapshot, _ *Baseline, _ **Snapshot) {
			s.Pods = []Pod{{UID: podUID}}
		}, StepPod},
		{"serving Pod changed", func(s *Snapshot, _ *Baseline, _ **Snapshot) {
			s.Pods = []Pod{{UID: "new-uid", Ready: true}}
		}, StepPod},
		{"Gateway not programmed", func(s *Snapshot, _ *Baseline, _ **Snapshot) {
			s.Gateway = setGeneration(t, s.Gateway, 2)
		}, StepStatus},
		{"child status behind its generation", func(s *Snapshot, _ *Baseline, _ **Snapshot) {
			s.Routes = slices.Clone(s.Routes)
			s.Routes[1] = setGeneration(t, s.Routes[1], 3)
		}, StepStatus},
		{"child without status from the parent", func(s *Snapshot, _ *Baseline, _ **Snapshot) {
			s.Routes = slices.Clone(s.Routes)
			s.Routes[3] = withoutStatus(t, s.Routes[3])
		}, StepStatus},
		{"backend without a healthy endpoint", func(s *Snapshot, _ *Baseline, _ **Snapshot) {
			s.Clusters = maps.Clone(s.Clusters)
			s.Clusters["kube_team-a_echo-a_8080"] = envoyadmin.ClusterStatus{Hosts: 1}
		}, StepBackends},
		{"no quiet read yet", func(s *Snapshot, _ *Baseline, prev **Snapshot) {
			*prev = nil
		}, StepQuiet},
		{"second read too soon", func(s *Snapshot, _ *Baseline, prev **Snapshot) {
			(*prev).At = s.At.Add(-time.Second)
		}, StepQuiet},
		{"version changed between reads", func(s *Snapshot, _ *Baseline, prev **Snapshot) {
			p := **prev
			p.ConfigDump.RouteConfigs = slices.Clone(p.ConfigDump.RouteConfigs)
			p.ConfigDump.RouteConfigs[0].VersionInfo = "1"
			*prev = &p
		}, StepQuiet},
	}
	for _, tt := range tests {
		s := recorded(t)
		b := baseline(s)
		prev := previous(s)
		tt.mutate(&s, &b, &prev)
		got := Check(plan(), b, prev, s)
		if got.Pass || got.Step != tt.step {
			t.Errorf("%s: pass=%v step=%s (%s), want step %s", tt.name, got.Pass, got.Step, got.Reason, tt.step)
		}
	}
}

func TestUnhealthyBackendBlocks(t *testing.T) {
	s := recorded(t)
	p := plan()
	p.Backends = append(p.Backends, Backend{Port: 8080, Marker: rc.ServicePort{Namespace: "team-a", Name: "echo-b", Port: 8080}, Cluster: "kube_team-a_echo-b_8080"})
	got := Check(p, baseline(s), previous(s), s)
	if got.Step != StepBackends || !strings.Contains(got.Reason, "echo-b") {
		t.Errorf("step %s: %s", got.Step, got.Reason)
	}
}

func TestExpectedParents(t *testing.T) {
	got := expectedParents(recorded(t))
	parent := parentRef{Group: gatewayGroup, Kind: "HTTPRoute", Namespace: "infra", Name: "parent"}
	want := map[string][]parentRef{
		"infra/parent": {{Group: gatewayGroup, Kind: "Gateway", Namespace: "infra", Name: "gw"}},
		"team-a/child": {parent},
		"team-a/noref": {parent},
	}
	if len(got) != len(want) {
		t.Fatalf("expected parents %v", got)
	}
	for k, v := range want {
		if !slices.Equal(got[k], v) {
			t.Errorf("%s: %v, want %v", k, got[k], v)
		}
	}
}

func TestProbeInvalidation(t *testing.T) {
	s := recorded(t)
	base := FingerprintOf(plan(), s)
	if base.Changed(FingerprintOf(plan(), s)) {
		t.Fatal("same snapshot reads as changed")
	}
	tests := map[string]func(s *Snapshot){
		"pod UID": func(s *Snapshot) { s.Pods = []Pod{{UID: "new", Ready: true}} },
		"restart": func(s *Snapshot) { s.Pods = []Pod{{UID: podUID, Ready: true, Restarts: 1}} },
		"route version": func(s *Snapshot) {
			s.ConfigDump.RouteConfigs = slices.Clone(s.ConfigDump.RouteConfigs)
			s.ConfigDump.RouteConfigs[0].VersionInfo = "1"
		},
		"listener version": func(s *Snapshot) {
			s.ConfigDump.Listeners = slices.Clone(s.ConfigDump.Listeners)
			for i := range s.ConfigDump.Listeners {
				s.ConfigDump.Listeners[i].VersionInfo = "1"
			}
		},
	}
	for name, mutate := range tests {
		now := recorded(t)
		mutate(&now)
		if !base.Changed(FingerprintOf(plan(), now)) {
			t.Errorf("%s: change not detected", name)
		}
	}
}

func TestPlanFor(t *testing.T) {
	c := corpustest.Case(t, "sample")
	p := PlanFor(c, "2.5")
	if !slices.Equal(p.Ports, []int{8080}) {
		t.Errorf("ports %v; the no-listener port must not be in the plan", p.Ports)
	}
	var clusters []string
	for _, b := range p.Backends {
		clusters = append(clusters, b.Cluster)
	}
	if !slices.Equal(clusters, []string{"kube_team-a_echo-a_8080", "kube_team-a_echo-b_8080"}) {
		t.Errorf("clusters %v", clusters)
	}
}

// setGeneration returns a copy of o at generation gen; its status stays behind.
func setGeneration(t *testing.T, o map[string]any, gen int) map[string]any {
	t.Helper()
	c := deepCopy(t, o)
	c["metadata"].(map[string]any)["generation"] = float64(gen)
	return c
}

func withoutStatus(t *testing.T, o map[string]any) map[string]any {
	t.Helper()
	c := deepCopy(t, o)
	delete(c, "status")
	return c
}

func deepCopy(t *testing.T, o map[string]any) map[string]any {
	t.Helper()
	data, err := json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	var c map[string]any
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// withSecondPort adds an active listener on 8081 whose route configuration
// predates the last write and keeps its baseline version.
func withSecondPort(s *Snapshot, b *Baseline) {
	s.ConfigDump.Listeners = append(slices.Clone(s.ConfigDump.Listeners), envoyadmin.Listener{
		Name: "listener~8081", Port: 8081, Active: true, VersionInfo: "1", RouteConfigNames: []string{"listener~8081"}})
	s.ConfigDump.RouteConfigs = append(slices.Clone(s.ConfigDump.RouteConfigs), envoyadmin.RouteConfig{
		Name: "listener~8081", VersionInfo: "11", LastUpdated: lastWrite.Add(-time.Minute)})
	b.RouteVersions["listener~8081"] = "11"
}

func TestConfigOneFreshPortIsEnough(t *testing.T) {
	// An edit confined to port 8080 passes although 8081 did not change (D-030 item 4).
	s := recorded(t)
	b := baseline(s)
	withSecondPort(&s, &b)
	p := plan()
	p.Ports = []int{8080, 8081}
	if got := Check(p, b, previous(s), s); !got.Pass {
		t.Fatalf("gate failed at %s: %s", got.Step, got.Reason)
	}
	// With 8080 unchanged too, no configuration is fresh.
	b.RouteVersions["listener~8080"] = "3808520053754832587"
	if got := Check(p, b, previous(s), s); got.Pass || got.Step != StepConfig {
		t.Errorf("pass=%v step=%s (%s)", got.Pass, got.Step, got.Reason)
	}
	// A sent-to port without its route configuration blocks, however fresh the other is.
	s = recorded(t)
	b = baseline(s)
	withSecondPort(&s, &b)
	s.ConfigDump.RouteConfigs = s.ConfigDump.RouteConfigs[:len(s.ConfigDump.RouteConfigs)-1]
	if got := Check(p, b, previous(s), s); got.Pass || !strings.Contains(got.Reason, "listener~8081 is missing") {
		t.Errorf("pass=%v step=%s (%s)", got.Pass, got.Step, got.Reason)
	}
}

func TestConfigEmptyBaselineVersion(t *testing.T) {
	// D-031: no route configuration before the routes, so any version is new.
	s := recorded(t)
	b := baseline(s)
	b.RouteVersions = map[string]string{}
	if got := Check(plan(), b, previous(s), s); !got.Pass {
		t.Errorf("gate failed at %s: %s", got.Step, got.Reason)
	}
}
