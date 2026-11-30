// Package gate holds the convergence gate of design §9.4 (as amended by D-030)
// as a pure function over one recorded snapshot of the cluster and the proxy's
// admin API. The caller polls, applies the per-step timeouts and re-runs the
// gate when [Fingerprint.Changed] reports an invalidation.
package gate

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/envoyadmin"
)

// Step names one step of the gate, in the order they are checked.
type Step string

const (
	// StepPod: exactly one ready proxy Pod, the one the gate started on.
	StepPod Step = "one-serving-pod"
	// StepStatus: the Gateway and the case's routes have current status from kgateway.
	StepStatus Step = "status"
	// StepConnected: connected to xDS, and no LDS, RDS or CDS update rejected or failed.
	StepConnected Step = "connected"
	// StepConfig: the case's listeners are active and their route configurations are new.
	StepConfig Step = "config-active"
	// StepBackends: every expected marker cluster has a healthy endpoint and is routed to.
	StepBackends Step = "backends-ready"
	// StepQuiet: the versions are unchanged across two reads.
	StepQuiet Step = "quiet"
)

// QuietPeriod is the minimum time between the two reads of the quiet step.
const QuietPeriod = 2 * time.Second

// DefaultController is the controller name kgateway writes in route status.
const DefaultController = "kgateway.dev/kgateway"

// failureCounter matches the LDS, CDS and RDS counters that must stay flat.
var failureCounter = regexp.MustCompile(`^(listener_manager\.lds|cluster_manager\.cds|http\..+\.rds\..+)\.update_(rejected|failure)$`)

// Pod is the state of one proxy Pod of the Gateway.
type Pod struct {
	UID      string
	Restarts int
	Ready    bool
	// Deleting is true when the Pod has a deletion timestamp.
	Deleting bool
}

// Snapshot is one read of everything the gate checks.
type Snapshot struct {
	At time.Time
	// Pods are the proxy Pods of the Gateway, found by label (design §9.5).
	Pods []Pod
	// Gateway and Routes are the live objects as decoded JSON: the case's Gateway
	// and all of its HTTPRoutes.
	Gateway map[string]any
	Routes  []map[string]any
	// Stats, ConfigDump and Clusters come from the admin API of the one serving Pod.
	Stats      envoyadmin.Stats
	ConfigDump envoyadmin.ConfigDump
	Clusters   envoyadmin.Clusters
}

// Baseline holds what the runner recorded before the gate.
type Baseline struct {
	// PodUID is the serving Pod the gate started on; empty means any.
	PodUID string
	// Counters are the stats at the start of the case; nil means all zero.
	Counters envoyadmin.Stats
	// RouteVersions are the version_info values per route configuration, read
	// before the case's HTTPRoutes were written (D-031). A missing name reads as
	// empty, so any non-empty version differs from it.
	RouteVersions map[string]string
	// LastWrite is the time of the case's last write (creation or latest managedFields time).
	LastWrite time.Time
}

// Backend is a cluster the gate waits for: the cluster of a marker that a match
// expectation names, reached through the listener on Port.
type Backend struct {
	Port    int
	Marker  rc.ServicePort
	Cluster string
}

// Plan is what the gate checks for one case and minor.
type Plan struct {
	// Ports are the listener ports the case sends to, without no-listener requests.
	Ports    []int
	Backends []Backend
	// Controller is the controller name in route status.
	Controller string
}

// ClusterName returns kgateway's Envoy cluster name for a Service port.
func ClusterName(s rc.ServicePort) string {
	return fmt.Sprintf("kube_%s_%s_%d", s.Namespace, s.Name, s.Port)
}

// PlanFor builds the plan for c on minor from its effective expectations.
func PlanFor(c *rc.Case, minor string) Plan {
	p := Plan{Controller: DefaultController}
	ports := map[int]bool{}
	for _, r := range c.Requests {
		exp, ok := r.Expectation(minor)
		if !ok || exp.Outcome == rc.OutcomeNoListener {
			continue
		}
		ports[r.Port] = true
		if exp.Outcome != rc.OutcomeMatch {
			continue
		}
		for _, b := range exp.Backends {
			nb := Backend{Port: r.Port, Marker: b, Cluster: ClusterName(b)}
			if !slices.Contains(p.Backends, nb) {
				p.Backends = append(p.Backends, nb)
			}
		}
	}
	p.Ports = slices.Sorted(maps.Keys(ports))
	return p
}

// Result is the outcome of one gate check.
type Result struct {
	Pass bool
	// Step and Reason name the first step that does not hold; empty on a pass.
	Step   Step
	Reason string
	// Fingerprint is the state the probes depend on, set on a pass.
	Fingerprint Fingerprint
}

// Fingerprint is the serving Pod and the config versions the probes depend on.
type Fingerprint struct {
	PodUID   string
	Restarts int
	// Versions maps "listener/<name>" and "route/<name>" to version_info.
	Versions map[string]string
}

// Changed reports whether the Pod, its restarts or any version differ: the
// probes since the gate are then discarded and the gate runs again.
func (f Fingerprint) Changed(now Fingerprint) bool {
	return f.PodUID != now.PodUID || f.Restarts != now.Restarts || !maps.Equal(f.Versions, now.Versions)
}

// FingerprintOf reads the fingerprint of s for the plan's ports.
func FingerprintOf(p Plan, s Snapshot) Fingerprint {
	f := Fingerprint{Versions: map[string]string{}}
	if pod, ok := servingPod(s); ok {
		f.PodUID, f.Restarts = pod.UID, pod.Restarts
	}
	for _, port := range p.Ports {
		l, ok := s.ConfigDump.ActiveListenerOn(port)
		if !ok {
			continue
		}
		f.Versions["listener/"+l.Name] = l.VersionInfo
		for _, name := range l.RouteConfigNames {
			if r, ok := s.ConfigDump.RouteConfig(name); ok {
				f.Versions["route/"+name] = r.VersionInfo
			}
		}
	}
	return f
}

// Check runs every step on cur. prev is an earlier snapshot for the quiet step;
// nil, or one taken less than [QuietPeriod] before cur, fails that step.
func Check(p Plan, b Baseline, prev *Snapshot, cur Snapshot) Result {
	checks := []struct {
		step Step
		fn   func() string
	}{
		{StepPod, func() string { return checkPod(b, cur) }},
		{StepStatus, func() string { return checkStatus(p, cur) }},
		{StepConnected, func() string { return checkConnected(b, cur) }},
		{StepConfig, func() string { return checkConfig(p, b, cur) }},
		{StepBackends, func() string { return checkBackends(p, cur) }},
		{StepQuiet, func() string { return checkQuiet(p, prev, cur) }},
	}
	for _, c := range checks {
		if reason := c.fn(); reason != "" {
			return Result{Step: c.step, Reason: reason}
		}
	}
	return Result{Pass: true, Fingerprint: FingerprintOf(p, cur)}
}

// servingPod returns the one Pod that is not being deleted.
func servingPod(s Snapshot) (Pod, bool) {
	var live []Pod
	for _, p := range s.Pods {
		if !p.Deleting {
			live = append(live, p)
		}
	}
	if len(live) != 1 {
		return Pod{}, false
	}
	return live[0], true
}

func checkPod(b Baseline, s Snapshot) string {
	pod, ok := servingPod(s)
	switch {
	case !ok:
		return fmt.Sprintf("%d proxy Pods, want exactly one", len(s.Pods))
	case !pod.Ready:
		return "proxy Pod is not ready"
	case b.PodUID != "" && pod.UID != b.PodUID:
		return fmt.Sprintf("serving Pod changed from %s to %s", b.PodUID, pod.UID)
	}
	return ""
}

func checkConnected(b Baseline, s Snapshot) string {
	if s.Stats["control_plane.connected_state"] != 1 {
		return "control_plane.connected_state is not 1"
	}
	names := slices.Sorted(maps.Keys(s.Stats))
	for _, name := range names {
		if failureCounter.MatchString(name) && s.Stats[name] > b.Counters[name] {
			return fmt.Sprintf("%s grew from %d to %d", name, b.Counters[name], s.Stats[name])
		}
	}
	return ""
}

// checkConfig needs every sent-to port to have an active listener with its route
// configurations present, and at least one of those configurations to be fresh:
// updated at or after the last write's second, with a version that differs from
// the baseline (D-030 item 4).
func checkConfig(p Plan, b Baseline, s Snapshot) string {
	since := b.LastWrite.Truncate(time.Second)
	var stale []string
	fresh := false
	for _, port := range p.Ports {
		l, ok := dynamicListener(s.ConfigDump, port)
		if !ok {
			return fmt.Sprintf("no active listener on port %d", port)
		}
		if l.Warming {
			return fmt.Sprintf("listener %s has a warming update", l.Name)
		}
		if len(l.RouteConfigNames) == 0 {
			return fmt.Sprintf("listener %s has no route configuration", l.Name)
		}
		for _, name := range l.RouteConfigNames {
			r, ok := s.ConfigDump.RouteConfig(name)
			switch {
			case !ok:
				return fmt.Sprintf("route configuration %s is missing", name)
			case r.LastUpdated.Before(since):
				stale = append(stale, fmt.Sprintf("%s last updated %s, before the last write %s",
					name, r.LastUpdated.Format(time.RFC3339Nano), since.Format(time.RFC3339)))
			case r.VersionInfo == "" || r.VersionInfo == b.RouteVersions[name]:
				stale = append(stale, fmt.Sprintf("%s still has version %q", name, r.VersionInfo))
			default:
				fresh = true
			}
		}
	}
	if !fresh && len(p.Ports) > 0 {
		return "no route configuration is newer than the last write: " + strings.Join(stale, "; ")
	}
	return ""
}

// dynamicListener returns the LDS listener on port, active or warming.
func dynamicListener(d envoyadmin.ConfigDump, port int) (envoyadmin.Listener, bool) {
	for _, l := range d.Listeners {
		if !l.Static && l.Active && l.Port == port {
			return l, true
		}
	}
	return envoyadmin.Listener{}, false
}

func checkBackends(p Plan, s Snapshot) string {
	for _, b := range p.Backends {
		if st := s.Clusters[b.Cluster]; st.Healthy == 0 {
			return fmt.Sprintf("cluster %s has no healthy endpoint", b.Cluster)
		}
		l, _ := dynamicListener(s.ConfigDump, b.Port)
		routed := false
		for _, name := range l.RouteConfigNames {
			r, _ := s.ConfigDump.RouteConfig(name)
			routed = routed || slices.Contains(r.Clusters, b.Cluster)
		}
		if !routed {
			return fmt.Sprintf("no route on port %d forwards to %s", b.Port, b.Cluster)
		}
	}
	return ""
}

func checkQuiet(p Plan, prev *Snapshot, cur Snapshot) string {
	if prev == nil || cur.At.Sub(prev.At) < QuietPeriod {
		return "waiting for a second read"
	}
	if FingerprintOf(p, *prev).Changed(FingerprintOf(p, cur)) {
		return "configuration changed between the two reads"
	}
	return ""
}
