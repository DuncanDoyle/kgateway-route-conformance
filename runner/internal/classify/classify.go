// Package classify sorts a response into exactly one response class (design
// §5.2) and checks the result against a request's expectation.
package classify

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
)

// Class is a response class.
type Class string

const (
	// ClassEcho is an echo body with a known marker in a matching namespace.
	ClassEcho Class = "echo"
	// ClassSignature matches one non-forwarding signature of the case.
	ClassSignature Class = "signature"
	// ClassReplaced is kgateway's 500 replacement response.
	ClassReplaced Class = "replaced"
	// ClassNotFound is a 404 without an echo body or a signature match.
	ClassNotFound Class = "not-found"
	// ClassRefused is a proven remote refusal of the port (see package nolistener).
	ClassRefused Class = "refused"
	// ClassUnclassified matches no class.
	ClassUnclassified Class = "unclassified"
	// ClassAmbiguous matches more than one class, or more than one signature.
	ClassAmbiguous Class = "ambiguous"
)

// ReplacedBody is the body of kgateway's replacement response, the same at
// v2.3.11, v2.4.9 and v2.5.3 (Phase 2 design §3.1).
const ReplacedBody = "invalid route configuration detected and replaced with a direct response."

// Outcome returns the outcome a class proves; false for unclassified and ambiguous.
func (c Class) Outcome() (rc.Outcome, bool) {
	switch c {
	case ClassEcho, ClassSignature:
		return rc.OutcomeMatch, true
	case ClassReplaced:
		return rc.OutcomeReplaced, true
	case ClassNotFound:
		return rc.OutcomeNoMatch, true
	case ClassRefused:
		return rc.OutcomeNoListener, true
	}
	return "", false
}

// Response is the first response to a request; redirects are not followed.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// Echo is the part of the echo body the runner reads.
type Echo struct {
	Service   string `json:"service"`
	Namespace string `json:"namespace"`
	Path      string `json:"path"`
	Host      string `json:"host"`
	// Headers are the request headers the echo saw; names are in Go canonical form.
	Headers map[string][]string `json:"headers"`
}

// HeaderNames returns the echoed header names that start with prefix, compared
// case-insensitively, in lower case and sorted.
func (e *Echo) HeaderNames(prefix string) []string {
	var out []string
	for name := range e.Headers {
		if len(name) >= len(prefix) && strings.EqualFold(name[:len(prefix)], prefix) {
			out = append(out, strings.ToLower(name))
		}
	}
	slices.Sort(out)
	return out
}

// Result is a classified response.
type Result struct {
	Class Class
	// Marker is the echo marker for ClassEcho.
	Marker *rc.Marker
	// Echo is the decoded echo body for ClassEcho.
	Echo *Echo
	// Signature is the matched non-forwarding rule for ClassSignature.
	Signature *rc.NonForwarding
	// Matched lists the classes or signatures that matched, for ClassAmbiguous.
	Matched []string
	// Status is the response status; 0 for ClassRefused.
	Status int
}

// Refused returns the result of a proven remote refusal.
func Refused() Result { return Result{Class: ClassRefused} }

// Classify sorts r into one class against the markers and signatures of c.
func Classify(c *rc.Case, r Response) Result {
	res := Result{Status: r.Status}
	var matched []Class

	if e, ok := decodeEcho(r.Body); ok {
		if m := findMarker(c, e); m != nil {
			res.Marker, res.Echo = m, e
			matched = append(matched, ClassEcho)
		}
	}
	var sigs []rc.NonForwarding
	for _, nf := range c.NonForwarding {
		if signatureMatches(nf.Signature, r) {
			sigs = append(sigs, nf)
		}
	}
	if len(sigs) > 0 {
		matched = append(matched, ClassSignature)
		res.Signature = &sigs[0]
	}
	if r.Status == http.StatusInternalServerError && strings.TrimSpace(string(r.Body)) == ReplacedBody {
		matched = append(matched, ClassReplaced)
	}
	if r.Status == http.StatusNotFound && res.Echo == nil && len(sigs) == 0 {
		matched = append(matched, ClassNotFound)
	}

	switch {
	case len(sigs) > 1:
		res.Class = ClassAmbiguous
		for _, s := range sigs {
			res.Matched = append(res.Matched, fmt.Sprintf("signature %s#%d", s.Route, s.Rule.Index))
		}
	case len(matched) > 1:
		res.Class = ClassAmbiguous
		for _, m := range matched {
			res.Matched = append(res.Matched, string(m))
		}
	case len(matched) == 1:
		res.Class = matched[0]
	default:
		res.Class = ClassUnclassified
	}
	return res
}

func decodeEcho(body []byte) (*Echo, bool) {
	var e Echo
	if err := json.Unmarshal(body, &e); err != nil || e.Service == "" {
		return nil, false
	}
	return &e, true
}

func findMarker(c *rc.Case, e *Echo) *rc.Marker {
	for i := range c.Markers {
		m := &c.Markers[i]
		if m.Name == e.Service && m.Namespace == e.Namespace {
			return m
		}
	}
	return nil
}

// signatureMatches reports whether r meets every condition of s. Header names
// compare case-insensitively; one value of the header must equal the expected value.
func signatureMatches(s rc.Signature, r Response) bool {
	if r.Status != s.Status {
		return false
	}
	for name, want := range s.Headers {
		if !slices.Contains(headerValues(r.Header, name), want) {
			return false
		}
	}
	return s.BodyContains == "" || strings.Contains(string(r.Body), s.BodyContains)
}

func headerValues(h http.Header, name string) []string {
	var out []string
	for k, v := range h {
		if strings.EqualFold(k, name) {
			out = append(out, v...)
		}
	}
	return out
}
