// Package run drives one run of the corpus on one minor and profile (design
// §9.2–§9.6). The cluster work sits behind [Installer], [Cluster] and [CaseEnv];
// the engine holds the gate loop, settling, probe invalidation and the report.
package run

import (
	"context"
	"errors"
	"time"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/classify"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/gate"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/nolistener"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/versions"
)

// ErrTeardown in a SetupCase error means the case could not be deleted: the run
// stops, since a leftover case can change the next case's results.
var ErrTeardown = errors.New("case teardown failed")

// Installer creates a cluster for one minor and profile (design §9.2 steps 1–3).
type Installer interface {
	Install(ctx context.Context, cfg ClusterConfig) (Cluster, error)
}

// ClusterConfig is what an install needs.
type ClusterConfig struct {
	Pins    versions.Pins
	Profile string
	// Settings go into the controller's extraEnv: the profile's settings plus the
	// ones the runner sets for the minor.
	Settings map[string]string
	// Charts are the charts to install: the pinned ones unless overridden.
	Charts versions.Charts
}

// Cluster is one cluster with kgateway installed. Close deletes it.
type Cluster interface {
	// SetupCase applies a case (design §9.3 steps 1–2): namespaces, marker
	// Services and echo Pods, then the resources and creationOrder groups with the
	// timestamp check. It records the gate baseline before the case's last write.
	SetupCase(ctx context.Context, c *rc.Case) (CaseEnv, error)
	Close(ctx context.Context) error
}

// CaseEnv is one case applied to the cluster, with one serving proxy Pod.
type CaseEnv interface {
	// Baseline is the gate baseline recorded during setup. Empty PodUID or nil
	// Counters are filled in from the first snapshot of the serving Pod.
	Baseline() gate.Baseline
	// Snapshot reads the Gateway's Pods, the case's status and the admin API.
	Snapshot(ctx context.Context) (gate.Snapshot, error)
	// Send sends one request to the serving Pod (design §9.5). An error means
	// the runner could not send it and makes the request setup-failed.
	Send(ctx context.Context, r *rc.Request) (Observation, error)
	// EnvoyVersion reads /server_info of the serving Pod.
	EnvoyVersion(ctx context.Context) (string, error)
	// SaveDiagnostics saves the config dump and the case objects' status to dir.
	SaveDiagnostics(ctx context.Context, dir string) error
	// Teardown deletes the case's namespaces and waits until they are gone.
	Teardown(ctx context.Context) error
}

// Observation is what one send gave: a response, or no response with the
// evidence a no-listener decision needs. Exactly one is set.
type Observation struct {
	Response   *classify.Response
	NoResponse *nolistener.Evidence
}

// Clock lets tests run the engine without waiting.
type Clock interface {
	Now() time.Time
	Sleep(ctx context.Context, d time.Duration) error
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func (realClock) Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
