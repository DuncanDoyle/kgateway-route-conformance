package routeconformance

import (
	"slices"
	"time"
)

// Case is one validated case: its object set and its requests. A Case and all it
// holds are shared by every caller of the corpus; treat them as read-only.
type Case struct {
	// Name is the case name, equal to its directory under cases/.
	Name string
	// Description states the behaviour the case shows.
	Description string
	// Source names the kgateway file the case was adapted from; nil for authored cases.
	Source *Source
	// Range holds the minors the case applies to.
	Range MinorRange
	// Features are the case's filter tags, such as "delegation" or "gateway-api-core".
	Features []string
	// Settings are the controller settings of the case; empty means chart defaults.
	Settings map[string]string
	// Profile names the install the settings need: "default" for no settings.
	Profile string
	// Objects is the full object set in input order: derived Namespaces, the case's
	// resources in file order, then marker Services. It is not the order a live
	// cluster sees: the runner creates Namespaces and markers, then other objects,
	// then HTTPRoutes in creationOrder groups (design §9.3). Offline consumers use
	// the synthetic timestamps every object carries.
	Objects []Object
	// Markers are the echo backends the case's rules forward to.
	Markers []Marker
	// CreationOrder holds the groups of objects whose creation order matters,
	// oldest first; nil if none. In v1alpha1 every entry is an HTTPRoute.
	CreationOrder [][]KindRef
	// NonForwarding lists the rules identified by a response signature.
	NonForwarding []NonForwarding
	// Requests are the case's requests in file order.
	Requests []*Request
}

// AppliesTo reports whether minor (for example "2.5") is in the case's range.
// Applying is not the same as verified; see [Corpus.Select].
func (c *Case) AppliesTo(minor string) bool {
	return c.Range.contains(minor)
}

// HasFeature reports whether the case carries the feature tag f.
func (c *Case) HasFeature(f string) bool {
	return slices.Contains(c.Features, f)
}

// Source names the kgateway file a case was adapted from.
type Source struct {
	Repo, Path, Ref string
}

// MinorRange is an inclusive range of kgateway minors. An empty Max means no upper bound.
type MinorRange struct {
	Min, Max string
}

// ObjectRef names a namespaced object.
type ObjectRef struct {
	Namespace, Name string
}

// String returns "namespace/name".
func (r ObjectRef) String() string { return r.Namespace + "/" + r.Name }

// KindRef names a namespaced object with its kind.
type KindRef struct {
	Kind string
	ObjectRef
}

// String returns "Kind/namespace/name", the form used in creationOrder.
func (r KindRef) String() string { return r.Kind + "/" + r.ObjectRef.String() }

// RuleRef names a rule of an HTTPRoute. Index is always set; Name is set when the rule has one.
type RuleRef struct {
	Index int
	Name  string
}

// ServicePort names a Service port, as a backendRef does.
type ServicePort struct {
	Namespace, Name string
	Port            int
}

// Origin says where an object in a case's object set comes from.
type Origin string

const (
	// OriginResource is an object from one of the case's resource files.
	OriginResource Origin = "resource"
	// OriginNamespace is a Namespace the loader adds for a namespace the case uses.
	OriginNamespace Origin = "namespace"
	// OriginMarker is a marker Service the loader derives from a rule's backendRefs.
	OriginMarker Origin = "marker"
)

// Object is one Kubernetes object of a case's object set.
type Object struct {
	APIVersion, Kind string
	// Namespace is empty for a Namespace object.
	Namespace, Name string
	Origin          Origin
	// File is the resource file the object came from; empty for derived objects.
	File string
	// CreationTimestamp is synthetic: HTTPRoutes in creationOrder group i get T0+i
	// seconds, other HTTPRoutes T0, and all other objects T0-1s.
	CreationTimestamp time.Time
	// Content is the full object as decoded YAML, with metadata.creationTimestamp set.
	Content map[string]any
}

// Marker is a Service that one or more rules forward to. The runner serves each
// marker from its namespace's echo Pod on TargetPort.
type Marker struct {
	Namespace, Name string
	// Port is the Service port the rules reference.
	Port int
	// TargetPort is the echo container port, unique within the namespace.
	TargetPort int
	// Owners are the rules that forward to the marker; more than one makes them unprovable.
	Owners []RuleID
}

// Labels of the derived objects.
const (
	// EchoLabelKey and EchoLabelValue select a namespace's echo Pod from its marker Services.
	EchoLabelKey   = "app.kubernetes.io/name"
	EchoLabelValue = "route-conformance-echo"
)

// NonForwarding is a rule without a backend, identified by its response.
type NonForwarding struct {
	Route     ObjectRef
	Rule      RuleRef
	Signature Signature
}

// Signature is a set of response conditions: a status and optional header values
// and body substring. A response matches when it meets all of them.
type Signature struct {
	Status int
	// Headers maps a lower-case header name to its value.
	Headers      map[string]string
	BodyContains string
}

// Request is one request of a case, with its expectations.
type Request struct {
	Name string
	// Gateway is the Gateway whose proxy receives the request, filled in when the case omits it.
	Gateway ObjectRef
	Port    int
	Host    string
	// Method defaults to GET.
	Method string
	Path   string
	// Headers are request headers, one value each.
	Headers map[string]string
	// Scheme defaults to http.
	Scheme string
	// Control names a match request that proves a competing route is live; empty if none.
	Control string

	rng       MinorRange
	expect    Expectation
	overrides []Expectation
}

// Expectation returns the one effective expectation for minor: the override that
// names it, else the base expectation. It returns false when minor is out of range.
func (r *Request) Expectation(minor string) (Expectation, bool) {
	if !r.rng.contains(minor) {
		return Expectation{}, false
	}
	for _, o := range r.overrides {
		if slices.Contains(o.Minors, minor) {
			return o.clone(), true
		}
	}
	return r.expect.clone(), true
}

// Outcome is the result class of a request.
type Outcome string

const (
	// OutcomeMatch means a rule handles the request.
	OutcomeMatch Outcome = "match"
	// OutcomeNoMatch means the proxy answers 404 from no rule.
	OutcomeNoMatch Outcome = "no-match"
	// OutcomeReplaced means kgateway replaced the rule with its 500 direct response.
	OutcomeReplaced Outcome = "replaced"
	// OutcomeNoListener means nothing listens on the request's port.
	OutcomeNoListener Outcome = "no-listener"
)

// Expectation is what a request gives on a minor. Fields the case leaves out are zero.
type Expectation struct {
	Outcome Outcome
	// Route and Rule name the rule that handles the request, or the replaced rule.
	Route *ObjectRef
	Rule  *RuleRef
	// Backends is the allowed set of Services that answer; one entry for a single backend.
	Backends []ServicePort
	// Listener is the sectionName on the request's Gateway.
	Listener string
	// Chain is the delegation chain from the root route to Route.
	Chain []ChainEntry
	// Unprovable holds the reason when the case declares the rule cannot be told apart.
	Unprovable string
	Note       string
	// Minors and Reason are set for an override; both are empty for the base expectation.
	Minors []string
	Reason string
	// Evidence holds the evidence class of each field.
	Evidence Evidence
}

// EvidenceClass says how the reference runner backs a field.
type EvidenceClass string

const (
	// EvidenceProven fields are proven by the response or the echo marker.
	EvidenceProven EvidenceClass = "proven"
	// EvidenceIdentifiedByResponse fields are identified by a non-forwarding rule's signature.
	EvidenceIdentifiedByResponse EvidenceClass = "identified-by-response"
	// EvidenceProvenByHeader is a chain proven by the headers each parent rule adds.
	EvidenceProvenByHeader EvidenceClass = "proven-by-header"
	// EvidenceDeclared fields are reviewed against kgateway's source but no run proves them.
	EvidenceDeclared EvidenceClass = "declared"
)

// Evidence holds the evidence class per expectation field; empty for a field that is not set.
type Evidence struct {
	Outcome, Route, Rule, Backend, Listener, Chain EvidenceClass
}

// RuleID names one rule of one HTTPRoute.
type RuleID struct {
	Route ObjectRef
	Rule  RuleRef
}

// ChainEntry is one route of a delegation chain.
type ChainEntry struct {
	Route ObjectRef
	// Rule is the parent's delegating rule when the case names it; nil for the last entry.
	Rule *RuleRef
	// Header is the evidence header the parent rule adds, set in chain-evidence cases.
	Header string
}

// clone returns a copy that shares nothing with e.
func (e Expectation) clone() Expectation {
	if e.Route != nil {
		r := *e.Route
		e.Route = &r
	}
	if e.Rule != nil {
		r := *e.Rule
		e.Rule = &r
	}
	e.Backends = slices.Clone(e.Backends)
	e.Minors = slices.Clone(e.Minors)
	chain := make([]ChainEntry, len(e.Chain))
	for i, c := range e.Chain {
		if c.Rule != nil {
			r := *c.Rule
			c.Rule = &r
		}
		chain[i] = c
	}
	if e.Chain == nil {
		chain = nil
	}
	e.Chain = chain
	return e
}
