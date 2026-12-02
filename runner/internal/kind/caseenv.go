package kind

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/utils/ptr"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/classify"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/envoyadmin"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/gate"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/nolistener"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/run"
)

// Case setup limits and names.
const (
	// AdminPort is the proxy's Envoy admin port, bound to 127.0.0.1 in the Pod.
	AdminPort = 19000
	// setupTries is how often a case is set up before its timestamps count as setup-failed.
	setupTries   = 3
	readyTimeout = 2 * time.Minute
	// proxyTimeout bounds the wait for a serving proxy before the routes are written.
	proxyTimeout = 3 * time.Minute
	// adminTimeout bounds one set of admin reads.
	adminTimeout = 20 * time.Second
	// echoPodName is the name of the echo Pod in each namespace with markers.
	echoPodName = "route-conformance-echo"
	// h2cPortOffset puts each echo container's H2C port above the marker port range.
	h2cPortOffset = 100
	// Label and annotation that tie a proxy Pod to its Gateway (design §9.5).
	gatewayNameLabel      = "gateway.networking.k8s.io/gateway-name"
	gatewayFullAnnotation = "gateway.kgateway.dev/gateway-full-name"
)

// statsFilter limits /stats to the counters the gate reads.
var statsFilter = `^(control_plane\.connected_state|listener_manager\.lds\.update_.*|cluster_manager\.cds\.update_.*|http\..*\.rds\..*\.update_.*)$`

// routeTime is one HTTPRoute and the creation timestamp the server gave it.
type routeTime struct {
	Route   rc.ObjectRef
	Created time.Time
}

// caseEnv is one case applied to the cluster. It implements [run.CaseEnv].
type caseEnv struct {
	cl         *Cluster
	c          *rc.Case
	gateway    rc.ObjectRef
	namespaces []string
	base       gate.Baseline
	// serving is the proxy Pod of the last snapshot that had exactly one ready Pod.
	serving *corev1.Pod
}

// SetupCase applies c (design §9.3 steps 1–2). When the creationOrder timestamps
// do not hold, it deletes the case and tries again, up to three times.
func (cl *Cluster) SetupCase(ctx context.Context, c *rc.Case) (run.CaseEnv, error) {
	var last error
	for try := 1; try <= setupTries; try++ {
		env, err := cl.setupOnce(ctx, c)
		if err == nil {
			return env, nil
		}
		if tdErr := env.Teardown(ctx); tdErr != nil {
			return nil, errors.Join(err, fmt.Errorf("%w: %w", run.ErrTeardown, tdErr))
		}
		if !errors.Is(err, errMismatch) {
			return nil, err
		}
		cl.in.logf("case %s: try %d: %v", c.Name, try, err)
		last = err
	}
	return nil, fmt.Errorf("after %d tries: %w", setupTries, last)
}

func (cl *Cluster) setupOnce(ctx context.Context, c *rc.Case) (*caseEnv, error) {
	env := &caseEnv{cl: cl, c: c}
	var resources, markers, namespaces []*unstructured.Unstructured
	routes := map[rc.ObjectRef]*unstructured.Unstructured{}
	var routeOrder [][]rc.ObjectRef
	for _, o := range c.Objects {
		u, err := toUnstructured(o)
		if err != nil {
			return env, err
		}
		switch {
		case o.Kind == "Namespace":
			namespaces = append(namespaces, u)
			env.namespaces = append(env.namespaces, o.Name)
		case o.Origin == rc.OriginMarker:
			markers = append(markers, u)
		case o.Kind == "HTTPRoute":
			ref := rc.ObjectRef{Namespace: o.Namespace, Name: o.Name}
			routes[ref] = u
			if len(c.CreationOrder) == 0 {
				// Without creationOrder the routes keep their resource order, one write each.
				routeOrder = append(routeOrder, []rc.ObjectRef{ref})
			}
		default:
			if o.Kind == "Gateway" && env.gateway.Name == "" {
				env.gateway = rc.ObjectRef{Namespace: o.Namespace, Name: o.Name}
			}
			resources = append(resources, u)
		}
	}
	if env.gateway.Name == "" {
		return env, errors.New("case has no Gateway")
	}

	// Step 1: namespaces, marker Services and echo Pods.
	for _, u := range append(namespaces, markers...) {
		if err := env.write(ctx, u); err != nil {
			return env, err
		}
	}
	if err := env.createEchoPods(ctx); err != nil {
		return env, err
	}

	// Step 2 (D-031): everything but the HTTPRoutes, a serving proxy and the
	// gate baseline, then the HTTPRoutes as the case's last writes.
	for _, u := range resources {
		if err := env.write(ctx, u); err != nil {
			return env, err
		}
	}
	if err := env.recordBaseline(ctx); err != nil {
		return env, err
	}
	env.base.LastWrite = time.Time{}
	ordered := len(c.CreationOrder) > 0
	if ordered {
		routeOrder = routeGroups(c.CreationOrder)
	}
	for gi, g := range routeOrder {
		if gi == len(routeOrder)-1 {
			if err := env.recordRouteVersions(ctx); err != nil {
				return env, err
			}
		}
		if ordered {
			if err := sleepToNextSecond(ctx); err != nil {
				return env, err
			}
		}
		for ri, ref := range g {
			if cl.beforeCreate != nil && ordered {
				cl.beforeCreate(gi, ri)
			}
			if err := env.write(ctx, routes[ref]); err != nil {
				return env, err
			}
		}
	}
	return env, env.checkTimestamps(ctx, routes)
}

// checkTimestamps reads back every HTTPRoute's timestamp and checks creationOrder.
func (env *caseEnv) checkTimestamps(ctx context.Context, routes map[rc.ObjectRef]*unstructured.Unstructured) error {
	created := map[rc.ObjectRef]time.Time{}
	var log []routeTime
	for _, ref := range slices.SortedFunc(maps.Keys(routes), func(a, b rc.ObjectRef) int {
		return compareRefs(a, b)
	}) {
		live, err := env.cl.c.get(ctx, routes[ref])
		if err != nil {
			return err
		}
		t := live.GetCreationTimestamp().Time
		created[ref] = t
		log = append(log, routeTime{Route: ref, Created: t})
	}
	if env.cl.checked == nil {
		env.cl.checked = map[string][]routeTime{}
	}
	env.cl.checked[env.c.Name] = log
	if len(env.c.CreationOrder) == 0 {
		return nil
	}
	return checkOrder(routeGroups(env.c.CreationOrder), created)
}

func compareRefs(a, b rc.ObjectRef) int {
	if a.Namespace != b.Namespace {
		if a.Namespace < b.Namespace {
			return -1
		}
		return 1
	}
	switch {
	case a.Name < b.Name:
		return -1
	case a.Name > b.Name:
		return 1
	}
	return 0
}

// write applies u and moves the last-write time to the server's latest time for it.
func (env *caseEnv) write(ctx context.Context, u *unstructured.Unstructured) error {
	out, err := env.cl.c.apply(ctx, u)
	if err != nil {
		return err
	}
	if t := writeTime(out); t.After(env.base.LastWrite) {
		env.base.LastWrite = t
	}
	return nil
}

// writeTime is the latest of an object's creation and managedFields times.
func writeTime(u *unstructured.Unstructured) time.Time {
	t := u.GetCreationTimestamp().Time
	for _, mf := range u.GetManagedFields() {
		if mf.Time != nil && mf.Time.After(t) {
			t = mf.Time.Time
		}
	}
	return t
}

// recordBaseline waits for one ready proxy Pod whose admin API answers, then
// reads its counters before any HTTPRoute is written (D-031). The route
// versions read here are replaced just before the last write group.
func (env *caseEnv) recordBaseline(ctx context.Context) error {
	return poll(ctx, time.Second, proxyTimeout, "proxy Pod serving before the routes", func(ctx context.Context) (bool, error) {
		pods, err := env.proxyPods(ctx)
		if err != nil {
			return false, err
		}
		pod, err := servingOf(pods)
		if err != nil {
			return false, err
		}
		rctx, cancel := context.WithTimeout(ctx, adminTimeout)
		defer cancel()
		stats, dump, _, err := env.admin(rctx, pod, false)
		if err != nil {
			return false, err
		}
		env.base.PodUID, env.base.Counters = string(pod.UID), stats
		env.base.RouteVersions = map[string]string{}
		for _, r := range dump.RouteConfigs {
			env.base.RouteVersions[r.Name] = r.VersionInfo
		}
		return true, nil
	})
}

// versionRead is the route configuration versions of one config dump read.
type versionRead struct {
	at       time.Time
	versions map[string]string
}

// settled reports whether two reads show the same versions at least one second apart.
func settled(prev *versionRead, cur versionRead) bool {
	return prev != nil && cur.at.Sub(prev.at) >= time.Second && maps.Equal(prev.versions, cur.versions)
}

// recordRouteVersions sets the baseline route versions just before the last
// write group (D-031). It waits until the earlier groups' config has settled,
// so only the last group can produce a version that differs.
func (env *caseEnv) recordRouteVersions(ctx context.Context) error {
	var prev *versionRead
	return poll(ctx, 500*time.Millisecond, proxyTimeout, "route versions settled before the last write group", func(ctx context.Context) (bool, error) {
		pod, err := env.servingPod(ctx)
		if err != nil {
			return false, err
		}
		rctx, cancel := context.WithTimeout(ctx, adminTimeout)
		defer cancel()
		dump, err := env.configDump(rctx, pod)
		if err != nil {
			return false, err
		}
		cur := versionRead{at: time.Now(), versions: map[string]string{}}
		for _, r := range dump.RouteConfigs {
			cur.versions[r.Name] = r.VersionInfo
		}
		if !settled(prev, cur) {
			if prev == nil || !maps.Equal(prev.versions, cur.versions) {
				prev = &cur
			}
			return false, nil
		}
		env.base.RouteVersions = cur.versions
		if env.cl.baselines == nil {
			env.cl.baselines = map[string]map[string]string{}
		}
		env.cl.baselines[env.c.Name] = cur.versions
		return true, nil
	})
}

// createEchoPods creates one echo Pod per namespace with markers, one container
// per marker (design §6.2), and waits until they are ready.
func (env *caseEnv) createEchoPods(ctx context.Context) error {
	byNS := map[string][]rc.Marker{}
	for _, m := range env.c.Markers {
		byNS[m.Namespace] = append(byNS[m.Namespace], m)
	}
	for _, ns := range slices.Sorted(maps.Keys(byNS)) {
		pod := echoPod(ns, env.cl.pins.Echo, byNS[ns])
		if _, err := env.cl.c.kube.CoreV1().Pods(ns).Create(ctx, pod, metav1.CreateOptions{FieldManager: fieldManager}); err != nil {
			return fmt.Errorf("create echo Pod in %s: %w", ns, err)
		}
	}
	for _, ns := range slices.Sorted(maps.Keys(byNS)) {
		err := poll(ctx, time.Second, readyTimeout, "echo Pod in "+ns+" ready", func(ctx context.Context) (bool, error) {
			p, err := env.cl.c.kube.CoreV1().Pods(ns).Get(ctx, echoPodName, metav1.GetOptions{})
			if err != nil {
				return false, err
			}
			return podReady(p), nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func echoPod(ns, image string, markers []rc.Marker) *corev1.Pod {
	p := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: echoPodName, Namespace: ns, Labels: map[string]string{rc.EchoLabelKey: rc.EchoLabelValue}},
		Spec:       corev1.PodSpec{TerminationGracePeriodSeconds: ptr.To[int64](1)},
	}
	for _, m := range markers {
		p.Spec.Containers = append(p.Spec.Containers, corev1.Container{
			Name:  m.Name,
			Image: image,
			Env: []corev1.EnvVar{
				{Name: "HTTP_PORT", Value: strconv.Itoa(m.TargetPort)},
				{Name: "H2C_PORT", Value: strconv.Itoa(m.TargetPort + h2cPortOffset)},
				{Name: "SERVICE_NAME", Value: m.Name},
				{Name: "NAMESPACE", ValueFrom: &corev1.EnvVarSource{FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.namespace"}}},
			},
			Ports: []corev1.ContainerPort{{ContainerPort: int32(m.TargetPort)}},
			ReadinessProbe: &corev1.Probe{
				ProbeHandler:  corev1.ProbeHandler{TCPSocket: &corev1.TCPSocketAction{Port: intstr.FromInt(m.TargetPort)}},
				PeriodSeconds: 1,
			},
		})
	}
	return p
}

// proxyPods lists the Gateway's proxy Pods by label, or by the full-name
// annotation when the label value was shortened.
func (env *caseEnv) proxyPods(ctx context.Context) ([]corev1.Pod, error) {
	list, err := env.cl.c.kube.CoreV1().Pods(env.gateway.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	var out []corev1.Pod
	for _, p := range list.Items {
		if p.Annotations[gatewayFullAnnotation] == env.gateway.Name ||
			(len(env.gateway.Name) <= 63 && p.Labels[gatewayNameLabel] == env.gateway.Name) {
			out = append(out, p)
		}
	}
	return out, nil
}

// servingPod returns the one ready proxy Pod that is not being deleted.
func (env *caseEnv) servingPod(ctx context.Context) (*corev1.Pod, error) {
	pods, err := env.proxyPods(ctx)
	if err != nil {
		return nil, err
	}
	return servingOf(pods)
}

// servingOf returns the one ready Pod of pods that is not being deleted.
func servingOf(pods []corev1.Pod) (*corev1.Pod, error) {
	var live []corev1.Pod
	for _, p := range pods {
		if p.DeletionTimestamp == nil {
			live = append(live, p)
		}
	}
	if len(live) != 1 || !podReady(&live[0]) {
		return nil, errNoServingPod
	}
	return &live[0], nil
}

// Baseline returns the baseline recorded during setup.
func (env *caseEnv) Baseline() gate.Baseline { return env.base }

// Snapshot reads the proxy Pods, the Gateway and the case's HTTPRoutes, and the
// admin API of the serving Pod when there is exactly one ready Pod.
func (env *caseEnv) Snapshot(ctx context.Context) (gate.Snapshot, error) {
	s := gate.Snapshot{At: time.Now()}
	pods, err := env.proxyPods(ctx)
	if err != nil {
		return s, err
	}
	for i := range pods {
		s.Pods = append(s.Pods, gatePod(&pods[i]))
	}
	gw := &unstructured.Unstructured{}
	gw.SetGroupVersionKind(gvk("gateway.networking.k8s.io/v1", "Gateway"))
	gw.SetNamespace(env.gateway.Namespace)
	gw.SetName(env.gateway.Name)
	live, err := env.cl.c.get(ctx, gw)
	if err != nil {
		return s, err
	}
	s.Gateway = live.Object
	for _, o := range env.c.Objects {
		if o.Kind != "HTTPRoute" {
			continue
		}
		u, err := toUnstructured(o)
		if err != nil {
			return s, err
		}
		live, err := env.cl.c.get(ctx, u)
		if err != nil {
			return s, err
		}
		s.Routes = append(s.Routes, live.Object)
	}
	// The admin reads go to the Pod of this one list; the gate reports the Pod step from s.Pods.
	pod, err := servingOf(pods)
	if err != nil {
		return s, nil
	}
	actx, cancel := context.WithTimeout(ctx, adminTimeout)
	defer cancel()
	if s.Stats, s.ConfigDump, s.Clusters, err = env.admin(actx, pod, true); err != nil {
		return s, err
	}
	if after := env.podState(ctx, pod); after.UID != string(pod.UID) || after.Restarts != gatePod(pod).Restarts {
		return s, fmt.Errorf("proxy Pod %s changed during the admin reads", pod.Name)
	}
	env.serving = pod
	return s, nil
}

// admin reads /stats, /config_dump and, when withClusters, /clusters of pod.
func (env *caseEnv) admin(ctx context.Context, pod *corev1.Pod, withClusters bool) (envoyadmin.Stats, envoyadmin.ConfigDump, envoyadmin.Clusters, error) {
	var dump envoyadmin.ConfigDump
	body, err := env.cl.c.pf.get(ctx, pod.Namespace, pod.Name, AdminPort, "/stats?filter="+url.QueryEscape(statsFilter))
	if err != nil {
		return nil, dump, nil, fmt.Errorf("admin stats: %w", err)
	}
	stats, err := envoyadmin.ParseStats(body)
	if err != nil {
		return nil, dump, nil, err
	}
	if dump, err = env.configDump(ctx, pod); err != nil {
		return nil, dump, nil, err
	}
	if !withClusters {
		return stats, dump, nil, nil
	}
	body, err = env.cl.c.pf.get(ctx, pod.Namespace, pod.Name, AdminPort, "/clusters?format=json")
	if err != nil {
		return nil, dump, nil, fmt.Errorf("admin clusters: %w", err)
	}
	clusters, err := envoyadmin.ParseClusters(body)
	return stats, dump, clusters, err
}

func (env *caseEnv) configDump(ctx context.Context, pod *corev1.Pod) (envoyadmin.ConfigDump, error) {
	body, err := env.cl.c.pf.get(ctx, pod.Namespace, pod.Name, AdminPort, "/config_dump")
	if err != nil {
		return envoyadmin.ConfigDump{}, fmt.Errorf("admin config dump: %w", err)
	}
	return envoyadmin.ParseConfigDump(body)
}

// Send sends r to the serving Pod of the last snapshot on its own port-forward
// connection. Without a response it gathers the no-listener evidence (design §9.5).
func (env *caseEnv) Send(ctx context.Context, r *rc.Request) (run.Observation, error) {
	pod := env.serving
	if pod == nil {
		p, err := env.servingPod(ctx)
		if err != nil {
			return run.Observation{}, err
		}
		pod = p
	}
	method := r.Method
	if method == "" {
		method = http.MethodGet
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	before := env.podState(ctx, pod)
	ex := env.cl.c.pf.do(ctx, pod.Namespace, pod.Name, r.Port, rawRequest(method, r.Host, r.Path, r.Headers), method)
	if ex.Response != nil {
		if ex.ReadErr != nil {
			return run.Observation{}, ex.ReadErr
		}
		return run.Observation{Response: &classify.Response{Status: ex.Response.StatusCode, Header: ex.Response.Header, Body: ex.Body}}, nil
	}
	ev := &nolistener.Evidence{Port: r.Port, StreamErr: ex.StreamErr, ErrorStream: ex.ErrorStream, PodBefore: before}
	if ev.StreamErr == nil && ev.ErrorStream == "" && ex.ReadErr != nil {
		ev.StreamErr = fmt.Errorf("no response and no error-stream message: %w", ex.ReadErr)
	}
	ev.PodAfter = env.podState(ctx, pod)
	ev.ConfigDump, ev.ConfigDumpErr = env.configDump(ctx, pod)
	ev.ControlErr = env.control(ctx, pod, r, ev.ConfigDump)
	return run.Observation{NoResponse: ev}, nil
}

// control sends a request to a listening port of pod on another connection:
// the lowest other LDS listener port, or the admin port when there is none.
func (env *caseEnv) control(ctx context.Context, pod *corev1.Pod, r *rc.Request, dump envoyadmin.ConfigDump) error {
	port, path := AdminPort, "/ready"
	for _, l := range dump.Listeners {
		if l.Active && !l.Static && l.Port != r.Port && (port == AdminPort || l.Port < port) {
			port, path = l.Port, "/"
		}
	}
	ex := env.cl.c.pf.do(ctx, pod.Namespace, pod.Name, port, rawRequest(http.MethodGet, r.Host, path, nil), http.MethodGet)
	switch {
	case ex.StreamErr != nil:
		return ex.StreamErr
	case ex.Response == nil:
		return fmt.Errorf("port %d: %v %s", port, ex.ReadErr, ex.ErrorStream)
	case ex.ReadErr != nil:
		return fmt.Errorf("port %d: %w", port, ex.ReadErr)
	}
	return nil
}

// podState reads the Pod's current state by name; a missing Pod is the zero Pod.
func (env *caseEnv) podState(ctx context.Context, pod *corev1.Pod) gate.Pod {
	p, err := env.cl.c.kube.CoreV1().Pods(pod.Namespace).Get(ctx, pod.Name, metav1.GetOptions{})
	if err != nil || p.UID != pod.UID {
		return gate.Pod{}
	}
	return gatePod(p)
}

// EnvoyVersion reads /server_info of the serving Pod.
func (env *caseEnv) EnvoyVersion(ctx context.Context) (string, error) {
	pod, err := env.servingPod(ctx)
	if err != nil {
		return "", err
	}
	body, err := env.cl.c.pf.get(ctx, pod.Namespace, pod.Name, AdminPort, "/server_info")
	if err != nil {
		return "", err
	}
	return envoyadmin.ParseServerInfo(body)
}

// SaveDiagnostics writes the serving Pod's config dump and the live case objects to dir.
func (env *caseEnv) SaveDiagnostics(ctx context.Context, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var errs []error
	if pod, err := env.servingPod(ctx); err != nil {
		errs = append(errs, err)
	} else if body, err := env.cl.c.pf.get(ctx, pod.Namespace, pod.Name, AdminPort, "/config_dump"); err != nil {
		errs = append(errs, err)
	} else {
		errs = append(errs, os.WriteFile(filepath.Join(dir, "config_dump.json"), body, 0o644))
	}
	var objs []map[string]any
	for _, o := range env.c.Objects {
		u, err := toUnstructured(o)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if live, err := env.cl.c.get(ctx, u); err == nil {
			unstructured.RemoveNestedField(live.Object, "metadata", "managedFields")
			objs = append(objs, live.Object)
		} else {
			errs = append(errs, err)
		}
	}
	data, err := json.MarshalIndent(objs, "", "  ")
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "objects.json"), data, 0o644)
	}
	return errors.Join(append(errs, err)...)
}

// Teardown deletes the case's namespaces and waits until they are gone.
func (env *caseEnv) Teardown(ctx context.Context) error {
	if env == nil {
		return nil
	}
	nsc := env.cl.c.kube.CoreV1().Namespaces()
	for _, ns := range env.namespaces {
		err := nsc.Delete(ctx, ns, metav1.DeleteOptions{PropagationPolicy: ptr.To(metav1.DeletePropagationBackground)})
		if err != nil && !isNotFound(err) {
			return err
		}
	}
	env.serving = nil
	return poll(ctx, time.Second, 3*time.Minute, "case namespaces deleted", func(ctx context.Context) (bool, error) {
		for _, ns := range env.namespaces {
			if _, err := nsc.Get(ctx, ns, metav1.GetOptions{}); err == nil {
				return false, nil
			} else if !isNotFound(err) {
				return false, err
			}
		}
		return true, nil
	})
}

// toUnstructured copies a case object for the API server, without the loader's
// synthetic creation timestamp.
func toUnstructured(o rc.Object) (*unstructured.Unstructured, error) {
	data, err := json.Marshal(o.Content)
	if err != nil {
		return nil, err
	}
	u := &unstructured.Unstructured{}
	if err := u.UnmarshalJSON(data); err != nil {
		return nil, fmt.Errorf("%s %s/%s: %w", o.Kind, o.Namespace, o.Name, err)
	}
	unstructured.RemoveNestedField(u.Object, "metadata", "creationTimestamp")
	return u, nil
}

func gatePod(p *corev1.Pod) gate.Pod {
	g := gate.Pod{UID: string(p.UID), Ready: podReady(p), Deleting: p.DeletionTimestamp != nil}
	for _, cs := range p.Status.ContainerStatuses {
		g.Restarts += int(cs.RestartCount)
	}
	return g
}

func podReady(p *corev1.Pod) bool {
	for _, c := range p.Status.Conditions {
		if c.Type == corev1.PodReady {
			return c.Status == corev1.ConditionTrue
		}
	}
	return false
}
