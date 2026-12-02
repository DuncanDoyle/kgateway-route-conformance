// Package kind runs the corpus on a kind cluster: it creates the cluster with
// its own kubeconfig file, installs kgateway, and applies, probes and deletes
// cases (design §9.2–§9.5). Kubernetes calls use client-go; cluster creation
// and chart installs run the kind and helm binaries.
package kind

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"

	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/run"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/versions"
)

// Install defaults.
const (
	// alreadyExists is in kind's error when a cluster of that name exists.
	alreadyExists = "already exist"
	// Namespace is where the kgateway charts are installed.
	Namespace      = "kgateway-system"
	installTimeout = 5 * time.Minute
	// gatewayClass is the GatewayClass the kgateway controller creates.
	gatewayClass = "kgateway"
)

// Installer creates kind clusters with kgateway installed. It implements [run.Installer].
type Installer struct {
	// WorkDir holds the cluster's kubeconfig file and the chart values file.
	WorkDir string
	// Name is the cluster name; empty uses "krc-<minor>-<profile>".
	Name string
	// Log receives progress lines; nil discards them.
	Log io.Writer
	// KeepCluster leaves the cluster in place on Close.
	KeepCluster bool
}

// Install creates the cluster and installs the Gateway API CRDs and both
// kgateway charts, with cfg.Settings in the controller's extraEnv.
func (in *Installer) Install(ctx context.Context, cfg run.ClusterConfig) (_ run.Cluster, err error) {
	cl, err := in.prepare(ctx, cfg)
	if err != nil {
		return nil, err
	}
	// Cleanup is in place before the cluster exists, so a cancelled create is deleted too.
	defer func() {
		if err != nil {
			err = errors.Join(err, cl.Close(ctx))
		}
	}()
	if err := cl.create(ctx); err != nil {
		return nil, err
	}
	if err := cl.install(ctx, cfg); err != nil {
		return nil, err
	}
	return cl, nil
}

func (in *Installer) logf(format string, args ...any) {
	if in.Log != nil {
		fmt.Fprintf(in.Log, format+"\n", args...)
	}
}

// prepare checks the kind binary against the pins and chooses the cluster name and kubeconfig file.
func (in *Installer) prepare(ctx context.Context, cfg run.ClusterConfig) (*Cluster, error) {
	name := in.Name
	if name == "" {
		name = "krc-" + strings.ReplaceAll(cfg.Pins.Minor, ".", "-") + "-" + cfg.Profile
	}
	if in.WorkDir == "" {
		dir, err := os.MkdirTemp("", "krc-")
		if err != nil {
			return nil, err
		}
		in.WorkDir = dir
	}
	if err := os.MkdirAll(in.WorkDir, 0o755); err != nil {
		return nil, err
	}
	out, err := command(ctx, nil, "kind", "version")
	if err != nil {
		return nil, err
	}
	if !strings.Contains(out, cfg.Pins.Kind.Version+" ") {
		return nil, fmt.Errorf("kind %s is pinned, found %q", cfg.Pins.Kind.Version, strings.TrimSpace(out))
	}
	// An existing cluster of that name is never reused or deleted.
	if out, err = command(ctx, nil, "kind", "get", "clusters"); err != nil {
		return nil, err
	}
	if slices.Contains(strings.Fields(out), name) {
		return nil, fmt.Errorf("kind cluster %s already exists", name)
	}
	kubeconfig, err := filepath.Abs(filepath.Join(in.WorkDir, name+".kubeconfig"))
	if err != nil {
		return nil, err
	}
	return &Cluster{name: name, kubeconfig: kubeconfig, pins: cfg.Pins, in: in}, nil
}

// create creates the kind cluster with its own kubeconfig file.
func (cl *Cluster) create(ctx context.Context) error {
	cl.in.logf("creating kind cluster %s (%s)", cl.name, cl.pins.Kind.NodeImage)
	out, err := cl.command(ctx, "kind", "create", "cluster", "--name", cl.name, "--image", cl.pins.Kind.NodeImage,
		"--kubeconfig", cl.kubeconfig, "--wait", "3m")
	// A cluster that already existed belongs to someone else. After a cancelled create
	// ownership is unknown, so the cluster is kept and named rather than deleted.
	cl.owned = !strings.Contains(out, alreadyExists) && ctx.Err() == nil
	if ctx.Err() != nil {
		cl.in.logf("create of kind cluster %s was cancelled; not deleting it, check `kind get clusters`", cl.name)
	}
	if err != nil {
		return err
	}
	cl.c, err = newClients(cl.kubeconfig)
	return err
}

// install installs the Gateway API CRDs and the two charts, then waits for the GatewayClass.
func (cl *Cluster) install(ctx context.Context, cfg run.ClusterConfig) error {
	if err := cl.installCRDs(ctx, cfg.Charts.CRDs); err != nil {
		return err
	}
	values, err := cl.writeValues(cfg.Settings)
	if err != nil {
		return err
	}
	if err := cl.helmInstall(ctx, "kgateway", cfg.Charts.Kgateway, "-f", values); err != nil {
		return err
	}
	gc := &unstructured.Unstructured{}
	gc.SetGroupVersionKind(gvk("gateway.networking.k8s.io/v1", "GatewayClass"))
	gc.SetName(gatewayClass)
	return poll(ctx, time.Second, 2*time.Minute, "GatewayClass "+gatewayClass+" accepted", func(ctx context.Context) (bool, error) {
		live, err := cl.c.get(ctx, gc)
		if err != nil {
			return false, err
		}
		return conditionTrue(live.Object, "Accepted"), nil
	})
}

// installCRDs installs the pinned Gateway API CRDs and the kgateway-crds chart.
func (cl *Cluster) installCRDs(ctx context.Context, crds versions.Chart) error {
	cl.in.logf("installing Gateway API %s CRDs", cl.pins.GatewayAPI.Version)
	if err := cl.applyManifest(ctx, cl.pins.GatewayAPI.Manifest); err != nil {
		return fmt.Errorf("gateway API CRDs: %w", err)
	}
	if err := cl.helmInstall(ctx, "kgateway-crds", crds); err != nil {
		return err
	}
	// The chart adds kinds that discovery has not seen yet.
	cl.c.mapper.Reset()
	return nil
}

// helmInstall installs one chart into [Namespace] and waits for it.
func (cl *Cluster) helmInstall(ctx context.Context, release string, ch versions.Chart, extra ...string) error {
	cl.in.logf("installing %s %s", ch.Ref, ch.Version)
	args := append([]string{"install", release, ch.Ref, "--version", ch.Version,
		"--namespace", Namespace, "--create-namespace", "--kubeconfig", cl.kubeconfig,
		"--wait", "--timeout", installTimeout.String()}, extra...)
	_, err := cl.command(ctx, "helm", args...)
	return err
}

// writeValues writes the kgateway chart values: the settings in controller.extraEnv.
func (cl *Cluster) writeValues(settings map[string]string) (string, error) {
	env := map[string]string{}
	for k, v := range settings {
		env[k] = v
	}
	data, err := yaml.Marshal(map[string]any{"controller": map[string]any{"extraEnv": env}})
	if err != nil {
		return "", err
	}
	path := filepath.Join(filepath.Dir(cl.kubeconfig), cl.name+"-values.yaml")
	return path, os.WriteFile(path, data, 0o644)
}

// applyManifest downloads a multi-document manifest and applies each object,
// then waits until every CRD in it is established.
func (cl *Cluster) applyManifest(ctx context.Context, url string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	dec := utilyaml.NewYAMLOrJSONDecoder(resp.Body, 4096)
	var crds []*unstructured.Unstructured
	for {
		u := &unstructured.Unstructured{}
		if err := dec.Decode(&u.Object); err == io.EOF {
			break
		} else if err != nil {
			return err
		}
		if len(u.Object) == 0 {
			continue
		}
		if _, err := cl.c.apply(ctx, u); err != nil {
			return err
		}
		if u.GetKind() == "CustomResourceDefinition" {
			crds = append(crds, u)
		}
	}
	for _, crd := range crds {
		err := poll(ctx, 500*time.Millisecond, time.Minute, "CRD "+crd.GetName()+" established", func(ctx context.Context) (bool, error) {
			live, err := cl.c.get(ctx, crd)
			if err != nil {
				return false, err
			}
			return conditionTrue(live.Object, "Established"), nil
		})
		if err != nil {
			return err
		}
	}
	cl.c.mapper.Reset()
	return nil
}

// Cluster is one kind cluster with kgateway installed. It implements [run.Cluster].
type Cluster struct {
	name, kubeconfig string
	pins             versions.Pins
	in               *Installer
	c                *clients
	// owned is true once this run started creating the cluster, unless kind found it existing.
	owned bool

	// beforeCreate is a test hook called before each creationOrder route is created.
	beforeCreate func(group, index int)
	// checked records the HTTPRoute timestamps read back per case, for tests.
	checked map[string][]routeTime
	// baselines records the route versions read before the last write group per case, for tests.
	baselines map[string]map[string]string
}

// Kubeconfig returns the path of the cluster's own kubeconfig file.
func (cl *Cluster) Kubeconfig() string { return cl.kubeconfig }

// Close deletes the cluster when this run created it, unless the installer keeps it. It runs on a fresh
// context, so a cancelled run still deletes its cluster.
func (cl *Cluster) Close(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Minute)
	defer cancel()
	if !cl.owned {
		return nil
	}
	if cl.in.KeepCluster {
		cl.in.logf("keeping kind cluster %s (kubeconfig %s)", cl.name, cl.kubeconfig)
		return nil
	}
	cl.in.logf("deleting kind cluster %s", cl.name)
	_, err := cl.command(ctx, "kind", "delete", "cluster", "--name", cl.name, "--kubeconfig", cl.kubeconfig)
	return err
}

// command runs kind or helm against this cluster only (see [command]).
func (cl *Cluster) command(ctx context.Context, name string, args ...string) (string, error) {
	return command(ctx, []string{"KUBECONFIG=" + cl.kubeconfig}, name, args...)
}

// passEnv are the variables a kind or helm run keeps: the binary path, the home
// directory for caches, and how to reach docker. Kubernetes and helm overrides are dropped.
var passEnv = []string{"PATH", "HOME", "DOCKER_HOST", "DOCKER_CONTEXT", "DOCKER_CONFIG"}

// command runs a binary with a clean environment plus extra, and returns its
// combined output; an error includes the output's tail.
func command(ctx context.Context, extra []string, name string, args ...string) (string, error) {
	var buf bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = slices.Clone(extra)
	for _, k := range passEnv {
		if v, ok := os.LookupEnv(k); ok {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	cmd.Stdout, cmd.Stderr = &buf, &buf
	if err := cmd.Run(); err != nil {
		out := buf.String()
		if len(out) > 2000 {
			out = out[len(out)-2000:]
		}
		return out, fmt.Errorf("%s %s: %w\n%s", name, args[0], err, out)
	}
	return buf.String(), nil
}

// conditionTrue reports whether status.conditions has typ with status True.
func conditionTrue(obj map[string]any, typ string) bool {
	conds, _, _ := unstructured.NestedSlice(obj, "status", "conditions")
	for _, c := range conds {
		cm, _ := c.(map[string]any)
		if cm["type"] == typ {
			return cm["status"] == string(metav1.ConditionTrue)
		}
	}
	return false
}
