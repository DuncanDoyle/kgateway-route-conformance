package envoyadmin

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func read(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestParseStats(t *testing.T) {
	s, err := ParseStats(read(t, "stats.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if s["control_plane.connected_state"] != 1 || s["http.http_8080.rds.listener~8080.update_success"] != 4 {
		t.Errorf("unexpected stats: %v", s)
	}
	if _, ok := s["http.admin.downstream_rq_time"]; ok {
		t.Error("histogram parsed as a counter")
	}
}

func TestParseConfigDump(t *testing.T) {
	d, err := ParseConfigDump(read(t, "config_dump.json"))
	if err != nil {
		t.Fatal(err)
	}
	l, ok := d.ActiveListenerOn(8080)
	if !ok || l.Static || l.VersionInfo != "4868590658459950969" || !slices.Equal(l.RouteConfigNames, []string{"listener~8080"}) {
		t.Fatalf("listener 8080: %+v %v", l, ok)
	}
	if _, ok := d.ActiveListenerOn(9091); !ok {
		t.Error("static listener on 9091 not found")
	}
	if _, ok := d.ActiveListenerOn(8099); ok {
		t.Error("found a listener on 8099")
	}
	rc, ok := d.RouteConfig("listener~8080")
	if !ok {
		t.Fatal("route config listener~8080 missing")
	}
	wantTime := time.Date(2026, 11, 30, 15, 16, 8, 386_000_000, time.UTC)
	if rc.VersionInfo != "3808520053754832587" || !rc.LastUpdated.Equal(wantTime) {
		t.Errorf("route config: %+v", rc)
	}
	if !slices.Equal(rc.Clusters, []string{"kube_team-a_echo-a_8080", "kube_team-a_echo-b_8080"}) {
		t.Errorf("clusters: %v", rc.Clusters)
	}
}

func TestParseConfigDumpFiltered(t *testing.T) {
	data := []byte(`{"configs":[
	 {"@type":"type.googleapis.com/envoy.admin.v3.ListenersConfigDump.DynamicListener","name":"listener~8080",
	  "warming_state":{"version_info":"2","listener":{"address":{"socket_address":{"port_value":8080}}},"last_updated":"2026-11-30T14:33:10Z"}},
	 {"@type":"type.googleapis.com/envoy.admin.v3.RoutesConfigDump.DynamicRouteConfig","version_info":"5",
	  "route_config":{"name":"listener~8080"},"last_updated":"2026-11-30T14:33:10.1Z"}]}`)
	d, err := ParseConfigDump(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := d.ActiveListenerOn(8080); ok {
		t.Error("a warming listener counted as active")
	}
	if len(d.Listeners) != 1 || !d.Listeners[0].Warming {
		t.Errorf("listeners: %+v", d.Listeners)
	}
	if rc, ok := d.RouteConfig("listener~8080"); !ok || rc.VersionInfo != "5" {
		t.Errorf("route config: %+v", rc)
	}
}

func TestParseClusters(t *testing.T) {
	c, err := ParseClusters(read(t, "clusters.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := c["kube_team-a_echo-a_8080"]; got != (ClusterStatus{Hosts: 1, Healthy: 1}) {
		t.Errorf("echo-a: %+v", got)
	}
	if got := c["kube_team-a_echo-b_8080"]; got != (ClusterStatus{}) {
		t.Errorf("echo-b without endpoints: %+v", got)
	}
}

func TestParseServerInfo(t *testing.T) {
	v, err := ParseServerInfo(read(t, "server_info.json"))
	if err != nil || v != "aacd0340210b536e99ec44ebe59ab9d16b259552/1.39.6/Clean/RELEASE/BoringSSL" {
		t.Errorf("version %q, err %v", v, err)
	}
}
