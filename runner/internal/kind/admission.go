package kind

import (
	"context"
	"errors"
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/run"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/versions"
)

// InstallCRDs creates a cluster with only the pinned Gateway API CRDs and the
// kgateway-crds chart, and no controller. It is for admission checks (design §4.5).
func (in *Installer) InstallCRDs(ctx context.Context, pins versions.Pins, crds versions.Chart) (_ *Cluster, err error) {
	cl, err := in.prepare(ctx, run.ClusterConfig{Pins: pins, Profile: "admission"})
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, cl.Close(ctx))
		}
	}()
	if err := cl.create(ctx); err != nil {
		return nil, err
	}
	if err := cl.installCRDs(ctx, crds); err != nil {
		return nil, err
	}
	return cl, nil
}

// AdmitClient writes objects for admission: Apply stores the object, DryRunApply
// runs admission without storing it. Tests fake it.
type AdmitClient interface {
	Apply(ctx context.Context, obj *unstructured.Unstructured) error
	DryRunApply(ctx context.Context, obj *unstructured.Unstructured) error
}

// Admit sends every object of c through admission on the cluster (see [Admit]).
func (cl *Cluster) Admit(ctx context.Context, c *rc.Case) []error {
	return Admit(ctx, admitClients{cl.c}, c)
}

// Admit creates all of c's Namespaces first, wherever they are in the object
// list, since a dry run in a missing namespace fails. Every other object, marker
// Services included, then gets a dry-run apply. It returns one error per
// rejected object, naming its file (or "derived <origin>"), kind and name.
func Admit(ctx context.Context, ac AdmitClient, c *rc.Case) []error {
	var errs []error
	for _, namespaces := range []bool{true, false} {
		for _, o := range c.Objects {
			if (o.Kind == "Namespace") != namespaces {
				continue
			}
			u, err := toUnstructured(o)
			if err == nil && namespaces {
				err = ac.Apply(ctx, u)
			} else if err == nil {
				err = ac.DryRunApply(ctx, u)
			}
			if err != nil {
				from := o.File
				if from == "" {
					from = "derived " + string(o.Origin)
				}
				errs = append(errs, fmt.Errorf("%s: %s %s/%s: %w", from, o.Kind, o.Namespace, o.Name, err))
			}
		}
	}
	return errs
}

// admitClients is the [AdmitClient] of a real cluster: server-side apply.
type admitClients struct{ c *clients }

func (a admitClients) Apply(ctx context.Context, obj *unstructured.Unstructured) error {
	return a.do(ctx, obj, nil)
}

func (a admitClients) DryRunApply(ctx context.Context, obj *unstructured.Unstructured) error {
	return a.do(ctx, obj, []string{metav1.DryRunAll})
}

func (a admitClients) do(ctx context.Context, obj *unstructured.Unstructured, dryRun []string) error {
	ri, err := a.c.resource(obj)
	if err != nil {
		return err
	}
	_, err = ri.Apply(ctx, obj.GetName(), obj, metav1.ApplyOptions{FieldManager: fieldManager, Force: true, DryRun: dryRun})
	return err
}
