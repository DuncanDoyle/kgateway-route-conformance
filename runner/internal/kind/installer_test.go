package kind

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/run"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/versions"
)

// installWithFakeKind runs Install against testdata/fakebin/kind, whose create
// fails with createOut, and returns the kind calls it logged.
func installWithFakeKind(t *testing.T, createOut string) []string {
	t.Helper()
	bin, err := filepath.Abs("testdata/fakebin")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "create.out"), []byte(createOut), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", home)
	pins, err := versions.For("2.5")
	if err != nil {
		t.Fatal(err)
	}
	in := &Installer{WorkDir: t.TempDir(), Name: "krc-unit"}
	if _, err := in.Install(context.Background(), run.ClusterConfig{Pins: pins, Profile: "default", Charts: pins.Charts}); err == nil {
		t.Fatal("install succeeded with a failing kind create")
	}
	log, err := os.ReadFile(filepath.Join(home, "kind.log"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(log)), "\n")
}

func deletes(calls []string) int {
	n := 0
	for _, c := range calls {
		if strings.HasPrefix(c, "delete cluster --name krc-unit") {
			n++
		}
	}
	return n
}

func TestInstallKeepsAnotherRunsCluster(t *testing.T) {
	// Another run created the cluster between the check and the create.
	calls := installWithFakeKind(t, `ERROR: failed to create cluster: node(s) already exist for a cluster with the name "krc-unit"`)
	if deletes(calls) != 0 {
		t.Errorf("deleted a cluster this run did not create: %v", calls)
	}
}

func TestInstallDeletesItsFailedCluster(t *testing.T) {
	calls := installWithFakeKind(t, "ERROR: failed to create cluster: timed out waiting for the control plane")
	if deletes(calls) != 1 {
		t.Errorf("failed create not cleaned up: %v", calls)
	}
}
