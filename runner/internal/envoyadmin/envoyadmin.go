// Package envoyadmin parses the Envoy admin outputs the runner reads from the
// proxy Pod: /stats (text), /config_dump (JSON), /clusters?format=json and
// /server_info.
package envoyadmin

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Stats holds the integer counters and gauges of /stats, by full name.
type Stats map[string]uint64

// ParseStats reads the text output of /stats. Histogram lines and other
// non-integer values are skipped.
func ParseStats(data []byte) (Stats, error) {
	s := Stats{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		name, value, ok := strings.Cut(sc.Text(), ": ")
		if !ok {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
		if err != nil {
			continue
		}
		s[strings.TrimSpace(name)] = n
	}
	return s, sc.Err()
}

// Listener is one listener of the config dump.
type Listener struct {
	Name string
	// Port is the bound port; 0 when the listener has no socket address.
	Port int
	// Static is true for a listener from the bootstrap, not from LDS.
	Static bool
	// Active is true when the listener has an active state; Warming when it has a warming state.
	Active, Warming bool
	// VersionInfo and LastUpdated are those of the active state, else the warming state.
	VersionInfo string
	LastUpdated time.Time
	// RouteConfigNames are the RDS route configurations its HTTP connection managers use.
	RouteConfigNames []string
}

// RouteConfig is one dynamic route configuration of the config dump.
type RouteConfig struct {
	Name        string
	VersionInfo string
	LastUpdated time.Time
	// Clusters are the clusters its routes forward to, in first-seen order.
	Clusters []string
}

// ConfigDump is the part of /config_dump the runner checks.
type ConfigDump struct {
	Listeners    []Listener
	RouteConfigs []RouteConfig
}

// ActiveListenerOn returns the active listener bound to port, static or dynamic.
func (d ConfigDump) ActiveListenerOn(port int) (Listener, bool) {
	for _, l := range d.Listeners {
		if l.Active && l.Port == port {
			return l, true
		}
	}
	return Listener{}, false
}

// RouteConfig returns the route configuration with the given name.
func (d ConfigDump) RouteConfig(name string) (RouteConfig, bool) {
	for _, r := range d.RouteConfigs {
		if r.Name == name {
			return r, true
		}
	}
	return RouteConfig{}, false
}

type rawDump struct {
	Configs []json.RawMessage `json:"configs"`
}

type rawTyped struct {
	Type string `json:"@type"`
}

type rawListenersDump struct {
	StaticListeners []struct {
		Listener    rawListener `json:"listener"`
		LastUpdated string      `json:"last_updated"`
	} `json:"static_listeners"`
	DynamicListeners []rawDynamicListener `json:"dynamic_listeners"`
}

type rawDynamicListener struct {
	Name         string          `json:"name"`
	ActiveState  *rawListenerSet `json:"active_state"`
	WarmingState *rawListenerSet `json:"warming_state"`
}

type rawListenerSet struct {
	VersionInfo string      `json:"version_info"`
	Listener    rawListener `json:"listener"`
	LastUpdated string      `json:"last_updated"`
}

type rawListener struct {
	Name    string `json:"name"`
	Address struct {
		SocketAddress struct {
			PortValue int `json:"port_value"`
		} `json:"socket_address"`
	} `json:"address"`
	FilterChains       []rawFilterChain `json:"filter_chains"`
	DefaultFilterChain *rawFilterChain  `json:"default_filter_chain"`
}

type rawFilterChain struct {
	Filters []struct {
		TypedConfig struct {
			RDS *struct {
				RouteConfigName string `json:"route_config_name"`
			} `json:"rds"`
		} `json:"typed_config"`
	} `json:"filters"`
}

type rawRoutesDump struct {
	DynamicRouteConfigs []rawDynamicRouteConfig `json:"dynamic_route_configs"`
}

type rawDynamicRouteConfig struct {
	VersionInfo string `json:"version_info"`
	RouteConfig struct {
		Name         string `json:"name"`
		VirtualHosts []struct {
			Routes []struct {
				Route *struct {
					Cluster          string `json:"cluster"`
					WeightedClusters *struct {
						Clusters []struct {
							Name string `json:"name"`
						} `json:"clusters"`
					} `json:"weighted_clusters"`
				} `json:"route"`
			} `json:"routes"`
		} `json:"virtual_hosts"`
	} `json:"route_config"`
	LastUpdated string `json:"last_updated"`
}

// ParseConfigDump reads /config_dump, in full or filtered with
// ?resource=dynamic_listeners or ?resource=dynamic_route_configs.
func ParseConfigDump(data []byte) (ConfigDump, error) {
	var raw rawDump
	if err := json.Unmarshal(data, &raw); err != nil {
		return ConfigDump{}, fmt.Errorf("config dump: %w", err)
	}
	var d ConfigDump
	for _, c := range raw.Configs {
		var t rawTyped
		if err := json.Unmarshal(c, &t); err != nil {
			return ConfigDump{}, fmt.Errorf("config dump: %w", err)
		}
		var err error
		switch {
		case strings.HasSuffix(t.Type, ".ListenersConfigDump"):
			var ld rawListenersDump
			if err = json.Unmarshal(c, &ld); err == nil {
				for _, s := range ld.StaticListeners {
					l, e := listenerFrom(s.Listener, s.LastUpdated, "")
					l.Static, l.Active = true, true
					d.Listeners, err = append(d.Listeners, l), joinErr(err, e)
				}
				for _, dl := range ld.DynamicListeners {
					l, e := dynamicListener(dl)
					d.Listeners, err = append(d.Listeners, l), joinErr(err, e)
				}
			}
		case strings.HasSuffix(t.Type, ".ListenersConfigDump.DynamicListener"):
			var dl rawDynamicListener
			if err = json.Unmarshal(c, &dl); err == nil {
				var l Listener
				l, err = dynamicListener(dl)
				d.Listeners = append(d.Listeners, l)
			}
		case strings.HasSuffix(t.Type, ".RoutesConfigDump"):
			var rd rawRoutesDump
			if err = json.Unmarshal(c, &rd); err == nil {
				for _, r := range rd.DynamicRouteConfigs {
					rc, e := routeConfig(r)
					d.RouteConfigs, err = append(d.RouteConfigs, rc), joinErr(err, e)
				}
			}
		case strings.HasSuffix(t.Type, ".RoutesConfigDump.DynamicRouteConfig"):
			var r rawDynamicRouteConfig
			if err = json.Unmarshal(c, &r); err == nil {
				var rc RouteConfig
				rc, err = routeConfig(r)
				d.RouteConfigs = append(d.RouteConfigs, rc)
			}
		}
		if err != nil {
			return ConfigDump{}, fmt.Errorf("config dump %s: %w", t.Type, err)
		}
	}
	return d, nil
}

func dynamicListener(dl rawDynamicListener) (Listener, error) {
	set := dl.ActiveState
	if set == nil {
		set = dl.WarmingState
	}
	if set == nil {
		// Only an error state: nothing is bound.
		return Listener{Name: dl.Name}, nil
	}
	l, err := listenerFrom(set.Listener, set.LastUpdated, set.VersionInfo)
	l.Name = dl.Name
	l.Active, l.Warming = dl.ActiveState != nil, dl.WarmingState != nil
	return l, err
}

func listenerFrom(rl rawListener, lastUpdated, version string) (Listener, error) {
	l := Listener{Name: rl.Name, Port: rl.Address.SocketAddress.PortValue, VersionInfo: version}
	chains := rl.FilterChains
	if rl.DefaultFilterChain != nil {
		chains = append(chains, *rl.DefaultFilterChain)
	}
	for _, fc := range chains {
		for _, f := range fc.Filters {
			if f.TypedConfig.RDS != nil {
				l.RouteConfigNames = appendNew(l.RouteConfigNames, f.TypedConfig.RDS.RouteConfigName)
			}
		}
	}
	var err error
	l.LastUpdated, err = parseTime(lastUpdated)
	return l, err
}

func routeConfig(r rawDynamicRouteConfig) (RouteConfig, error) {
	rc := RouteConfig{Name: r.RouteConfig.Name, VersionInfo: r.VersionInfo}
	for _, vh := range r.RouteConfig.VirtualHosts {
		for _, rt := range vh.Routes {
			if rt.Route == nil {
				continue
			}
			if rt.Route.Cluster != "" {
				rc.Clusters = appendNew(rc.Clusters, rt.Route.Cluster)
			}
			if rt.Route.WeightedClusters != nil {
				for _, c := range rt.Route.WeightedClusters.Clusters {
					rc.Clusters = appendNew(rc.Clusters, c.Name)
				}
			}
		}
	}
	var err error
	rc.LastUpdated, err = parseTime(r.LastUpdated)
	return rc, err
}

// ClusterStatus counts the hosts of one cluster.
type ClusterStatus struct {
	Hosts, Healthy int
}

// Clusters holds the status of each cluster of /clusters?format=json, by name.
type Clusters map[string]ClusterStatus

// ParseClusters reads /clusters?format=json. A host is healthy when its EDS
// status is HEALTHY or unset and no failed_* health flag is true.
func ParseClusters(data []byte) (Clusters, error) {
	var raw struct {
		ClusterStatuses []struct {
			Name         string `json:"name"`
			HostStatuses []struct {
				HealthStatus map[string]any `json:"health_status"`
			} `json:"host_statuses"`
		} `json:"cluster_statuses"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("clusters: %w", err)
	}
	out := Clusters{}
	for _, c := range raw.ClusterStatuses {
		st := ClusterStatus{Hosts: len(c.HostStatuses)}
		for _, h := range c.HostStatuses {
			if healthy(h.HealthStatus) {
				st.Healthy++
			}
		}
		out[c.Name] = st
	}
	return out, nil
}

func healthy(hs map[string]any) bool {
	if s, ok := hs["eds_health_status"].(string); ok && s != "HEALTHY" && s != "UNKNOWN" {
		return false
	}
	for k, v := range hs {
		if b, ok := v.(bool); ok && b && strings.HasPrefix(k, "failed_") {
			return false
		}
	}
	return true
}

// ParseServerInfo returns the version field of /server_info, such as
// "<sha>/1.39.6/Clean/RELEASE/BoringSSL".
func ParseServerInfo(data []byte) (string, error) {
	var raw struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return "", fmt.Errorf("server info: %w", err)
	}
	return raw.Version, nil
}

func parseTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339Nano, s)
}

func appendNew(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

func joinErr(a, b error) error {
	if a != nil {
		return a
	}
	return b
}
