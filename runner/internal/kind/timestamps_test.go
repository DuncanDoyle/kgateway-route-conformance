package kind

import (
	"errors"
	"testing"
	"time"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
)

func TestCheckOrder(t *testing.T) {
	a, b, c := rc.ObjectRef{Namespace: "infra", Name: "a"}, rc.ObjectRef{Namespace: "infra", Name: "b"}, rc.ObjectRef{Namespace: "infra", Name: "c"}
	t0 := time.Date(2026, 11, 30, 14, 0, 0, 0, time.UTC)
	groups := [][]rc.ObjectRef{{a, b}, {c}}
	tests := []struct {
		name string
		ts   map[rc.ObjectRef]time.Time
		ok   bool
	}{
		{"tie then later", map[rc.ObjectRef]time.Time{a: t0, b: t0, c: t0.Add(time.Second)}, true},
		{"tie split", map[rc.ObjectRef]time.Time{a: t0, b: t0.Add(time.Second), c: t0.Add(2 * time.Second)}, false},
		{"groups equal", map[rc.ObjectRef]time.Time{a: t0, b: t0, c: t0}, false},
		{"groups reversed", map[rc.ObjectRef]time.Time{a: t0, b: t0, c: t0.Add(-time.Second)}, false},
		{"missing route", map[rc.ObjectRef]time.Time{a: t0, b: t0}, false},
	}
	for _, tt := range tests {
		err := checkOrder(groups, tt.ts)
		if (err == nil) != tt.ok || (err != nil && !errors.Is(err, errMismatch)) {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
}

func TestRawRequest(t *testing.T) {
	got := string(rawRequest("POST", "example.com", "/a/../b?x=1", map[string]string{"x-b": "2", "x-a": "1"}))
	want := "POST /a/../b?x=1 HTTP/1.1\r\nHost: example.com\r\nx-a: 1\r\nx-b: 2\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"
	if got != want {
		t.Errorf("got %q", got)
	}
}
