package kind

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
)

// fakeAPI acts like an API server for admission: a namespaced write fails
// until its Namespace exists, and rejected names fail with an error.
type fakeAPI struct {
	namespaces map[string]bool
	reject     map[string]bool // "Kind ns/name"
	calls      []string
}

func (f *fakeAPI) Apply(_ context.Context, u *unstructured.Unstructured) error {
	f.calls = append(f.calls, "apply "+u.GetKind()+" "+u.GetName())
	f.namespaces[u.GetName()] = true
	return nil
}

func (f *fakeAPI) DryRunApply(_ context.Context, u *unstructured.Unstructured) error {
	id := u.GetKind() + " " + u.GetNamespace() + "/" + u.GetName()
	f.calls = append(f.calls, "dry-run "+id)
	if !f.namespaces[u.GetNamespace()] {
		return errors.New(`namespaces "` + u.GetNamespace() + `" not found`)
	}
	if f.reject[id] {
		return errors.New("is invalid")
	}
	return nil
}

// lateNamespace is a case whose explicit Namespace file comes after the Gateway.
var lateNamespace = fstest.MapFS{
	"cases/late-ns/case.yaml": {Data: []byte(`schemaVersion: v1alpha1
name: late-ns
description: The Namespace file comes after a namespaced object.
kgateway: {min: "2.5"}
resources: [gateway.yaml, namespace.yaml]
requests:
  - name: r
    request: {port: 8080, host: example.com, path: /x}
    expect:
      outcome: match
      route: {namespace: infra, name: route}
      rule: {index: 0}
`)},
	"cases/late-ns/gateway.yaml": {Data: []byte(`apiVersion: gateway.networking.k8s.io/v1
kind: Gateway
metadata: {name: gw, namespace: infra}
spec:
  gatewayClassName: kgateway
  listeners: [{name: http, port: 8080, protocol: HTTP}]
---
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata: {name: route, namespace: infra}
spec:
  parentRefs: [{name: gw}]
  rules: [{backendRefs: [{name: route-r0, port: 8000}]}]
`)},
	"cases/late-ns/namespace.yaml": {Data: []byte(`apiVersion: v1
kind: Namespace
metadata: {name: infra}
`)},
}

func TestAdmitNamespacesFirst(t *testing.T) {
	corpus, err := rc.LoadFS(lateNamespace)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := corpus.Case("late-ns")
	if c.Objects[0].Kind != "Gateway" {
		t.Fatalf("fixture: want the Gateway before the Namespace, got %s first", c.Objects[0].Kind)
	}
	api := &fakeAPI{namespaces: map[string]bool{}, reject: map[string]bool{"Service infra/route-r0": true}}
	errs := Admit(context.Background(), api, c)
	if api.calls[0] != "apply Namespace infra" {
		t.Errorf("Namespace not applied first: %v", api.calls)
	}
	// Only the marker Service is rejected, and it is named as derived.
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "derived marker: Service infra/route-r0: is invalid") {
		t.Errorf("errors %v; calls %v", errs, api.calls)
	}
}
