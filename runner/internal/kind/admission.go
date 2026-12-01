package kind

import (
	"context"
	"errors"
	"fmt"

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

// Admit sends every object of c through admission. Namespaces are created for
// real, since a dry run in a missing namespace fails; all other objects,
// marker Services included, get a server-side dry-run apply. It returns one
// error per rejected object.
func (cl *Cluster) Admit(ctx context.Context, c *rc.Case) []error {
	var errs []error
	for _, o := range c.Objects {
		u, err := toUnstructured(o)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if o.Kind == "Namespace" {
			_, err = cl.c.apply(ctx, u)
		} else {
			err = cl.c.dryRunApply(ctx, u)
		}
		if err != nil {
			from := o.File
			if from == "" {
				from = "derived " + string(o.Origin)
			}
			errs = append(errs, fmt.Errorf("%s: %w", from, err))
		}
	}
	return errs
}
