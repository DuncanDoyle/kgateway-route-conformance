package nolistener

import (
	"errors"
	"os"
	"testing"

	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/envoyadmin"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/gate"
)

// Error-stream texts: refused and sandboxClosed as recorded on kind v0.33.0 with
// IDs shortened; sandboxGone in containerd's wording, not recorded.
const (
	refused = `failed to execute portforward in network namespace "/var/run/netns/cni-6f636978": ` +
		`failed to connect to localhost:8099 inside namespace "b40868d714a8", ` +
		`IPv4: dial tcp4 127.0.0.1:8099: connect: connection refused IPv6 dial tcp6 [::1]:8099: connect: connection refused `
	sandboxClosed = `network namespace for sandbox "b40868d714a8" is closed`
	sandboxGone   = `failed to find sandbox "b40868d714a8" in store: not found`
)

func dump(t *testing.T) envoyadmin.ConfigDump {
	t.Helper()
	data, err := os.ReadFile("../envoyadmin/testdata/config_dump.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := envoyadmin.ParseConfigDump(data)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestDecide(t *testing.T) {
	pod := gate.Pod{UID: "0d6c2b1e", Ready: true}
	good := func() Evidence {
		return Evidence{Port: 8099, ErrorStream: refused, PodBefore: pod, PodAfter: pod, ConfigDump: dump(t)}
	}
	tests := []struct {
		name   string
		mutate func(e *Evidence)
		want   bool
	}{
		{"refused, no listener, control ok", func(*Evidence) {}, true},
		{"sandbox closed", func(e *Evidence) { e.ErrorStream = sandboxClosed }, false},
		{"sandbox gone", func(e *Evidence) { e.ErrorStream = sandboxGone }, false},
		{"other message", func(e *Evidence) { e.ErrorStream = "error forwarding port 8099: EOF" }, false},
		{"no message", func(e *Evidence) { e.ErrorStream = "" }, false},
		{"refusal of another port", func(e *Evidence) { e.Port = 8098 }, false},
		{"stream not created", func(e *Evidence) { e.StreamErr = errors.New("upgrade request required") }, false},
		{"listener on the port", func(e *Evidence) {
			e.Port = 8080
			e.ErrorStream = "dial tcp4 127.0.0.1:8080: connect: connection refused"
		}, false},
		{"pod restarted", func(e *Evidence) { e.PodAfter.Restarts = 1 }, false},
		{"pod replaced", func(e *Evidence) { e.PodAfter.UID = "other" }, false},
		{"pod not ready", func(e *Evidence) { e.PodAfter.Ready = false }, false},
		{"pod being deleted", func(e *Evidence) { e.PodAfter.Deleting = true }, false},
		{"config dump not read", func(e *Evidence) { e.ConfigDump, e.ConfigDumpErr = envoyadmin.ConfigDump{}, errors.New("timeout") }, false},
		{"control failed", func(e *Evidence) { e.ControlErr = errors.New("connection reset") }, false},
	}
	for _, tt := range tests {
		e := good()
		tt.mutate(&e)
		got := Decide(e)
		if got.NoListener != tt.want {
			t.Errorf("%s: %+v, want no-listener=%v", tt.name, got, tt.want)
		}
		if !got.NoListener && got.Reason == "" {
			t.Errorf("%s: setup-failed without a reason", tt.name)
		}
	}
}
