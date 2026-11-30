// Package nolistener decides whether a request that got no response proves
// "no-listener" or is a setup failure (design §9.5, D-016, D-030).
package nolistener

import (
	"fmt"
	"strings"

	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/envoyadmin"
	"github.com/DuncanDoyle/kgateway-route-conformance/runner/internal/gate"
)

// Refusal is the text a remote refusal carries on the port-forward error stream.
const Refusal = "connect: connection refused"

// tunnelFailures are error-stream texts that mean the tunnel, not the port, failed.
var tunnelFailures = []string{"network namespace for sandbox", "failed to find sandbox"}

// Evidence is what the runner recorded for one no-listener probe. Each probe has
// its own port-forward connection, since any error-stream message closes it.
type Evidence struct {
	// Port is the target port in the Pod.
	Port int
	// StreamErr is a failure to create the stream, upgrade the connection or a timeout.
	StreamErr error
	// ErrorStream is the text read from the port-forward error stream; empty if none.
	ErrorStream string
	// PodBefore and PodAfter are the serving Pod around the probe.
	PodBefore, PodAfter gate.Pod
	// ConfigDump is the config dump of the same Pod, read after the probe.
	ConfigDump envoyadmin.ConfigDump
	// ConfigDumpErr is the failure to read ConfigDump; an unread dump proves nothing.
	ConfigDumpErr error
	// ControlErr is the error of the control request to a listening port of the
	// same Pod on another connection, in the same run; nil when it succeeded.
	ControlErr error
}

// Decision is the result of [Decide].
type Decision struct {
	// NoListener is true when all three conditions hold; otherwise the request is setup-failed.
	NoListener bool
	Reason     string
}

// Decide applies the three conditions of design §9.5.
func Decide(e Evidence) Decision {
	switch {
	case e.StreamErr != nil:
		return setupFailed("port-forward stream: %v", e.StreamErr)
	case e.ErrorStream == "":
		return setupFailed("no response and no error-stream message")
	}
	for _, t := range tunnelFailures {
		if strings.Contains(e.ErrorStream, t) {
			return setupFailed("tunnel failure on the error stream: %s", e.ErrorStream)
		}
	}
	if !strings.Contains(e.ErrorStream, fmt.Sprintf(":%d: %s", e.Port, Refusal)) {
		return setupFailed("error stream does not report a refusal of port %d: %s", e.Port, e.ErrorStream)
	}
	if e.PodBefore.UID == "" || e.PodBefore.UID != e.PodAfter.UID || e.PodBefore.Restarts != e.PodAfter.Restarts || !e.PodAfter.Ready || e.PodAfter.Deleting {
		return setupFailed("serving Pod changed, is not ready or is being deleted during the probe")
	}
	if e.ConfigDumpErr != nil {
		return setupFailed("config dump: %v", e.ConfigDumpErr)
	}
	if l, ok := e.ConfigDump.ActiveListenerOn(e.Port); ok {
		return setupFailed("listener %s is active on port %d", l.Name, e.Port)
	}
	if e.ControlErr != nil {
		return setupFailed("control request failed: %v", e.ControlErr)
	}
	return Decision{NoListener: true}
}

func setupFailed(format string, args ...any) Decision {
	return Decision{Reason: fmt.Sprintf(format, args...)}
}
