package routeconformance

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	gatewayAPIGroup    = "gateway.networking.k8s.io"
	gatewayClassName   = "kgateway"
	labelDelegation    = "delegation.kgateway.dev"
	labelDelegationKey = "delegation.kgateway.dev/label"
	// labelWildcardNamespace makes a label delegation select children in every namespace.
	labelWildcardNamespace = "all"
)

// knownKinds lists the resource kinds a case may hold, by "group/Kind", and whether
// each is namespaced. Other kinds are rejected until a case needs them (D-028).
var knownKinds = map[string]bool{
	"/Namespace":                               false,
	"/Service":                                 true,
	"gateway.networking.k8s.io/Gateway":        true,
	"gateway.networking.k8s.io/HTTPRoute":      true,
	"gateway.networking.k8s.io/ReferenceGrant": true,
	"gateway.kgateway.dev/DirectResponse":      true,
}

// object is one parsed resource document.
type object struct {
	file       string
	field      string // "routes.yaml: HTTPRoute ns/name", used in error fields
	apiVersion string
	kind       string
	ref        ObjectRef
	labels     map[string]string
	content    map[string]any
	node       *yaml.Node
}

// group returns the API group of the object's apiVersion.
func (o *object) group() string {
	if g, _, ok := strings.Cut(o.apiVersion, "/"); ok {
		return g
	}
	return ""
}

type listener struct {
	name string
	port int
}

type gateway struct {
	obj       *object
	listeners []listener
}

type ruleKind int

const (
	ruleNonForwarding ruleKind = iota
	ruleForwarding
	ruleDelegating
)

type delegation struct {
	namespace, name string
	byLabel         bool
}

type rule struct {
	index     int
	name      string
	kind      ruleKind
	services  []ServicePort
	delegates []delegation
	// headers holds the request headers the rule's RequestHeaderModifier adds or sets.
	headers map[string]string
}

type route struct {
	obj   *object
	rules []*rule
}

type metaDoc struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string `yaml:"kind"`
	Metadata   struct {
		Name      string            `yaml:"name"`
		Namespace string            `yaml:"namespace"`
		Labels    map[string]string `yaml:"labels"`
	} `yaml:"metadata"`
}

type gatewayDoc struct {
	Spec struct {
		GatewayClassName string `yaml:"gatewayClassName"`
		Listeners        []struct {
			Name string `yaml:"name"`
			Port int    `yaml:"port"`
		} `yaml:"listeners"`
	} `yaml:"spec"`
}

type headerValue struct {
	Name  string `yaml:"name"`
	Value string `yaml:"value"`
}

type httpRouteDoc struct {
	Spec struct {
		Rules []struct {
			Name        string `yaml:"name"`
			BackendRefs []struct {
				Group     *string `yaml:"group"`
				Kind      *string `yaml:"kind"`
				Name      string  `yaml:"name"`
				Namespace string  `yaml:"namespace"`
				Port      *int    `yaml:"port"`
			} `yaml:"backendRefs"`
			Filters []struct {
				Type                  string `yaml:"type"`
				RequestHeaderModifier *struct {
					Add []headerValue `yaml:"add"`
					Set []headerValue `yaml:"set"`
				} `yaml:"requestHeaderModifier"`
			} `yaml:"filters"`
		} `yaml:"rules"`
	} `yaml:"spec"`
}

// parseResources reads every resource file in order and applies check 1.
func (b *builder) parseResources() {
	seen := map[string]bool{}
	for i, file := range b.raw.Resources {
		field := fmt.Sprintf("resources[%d]", i)
		data, err := fs.ReadFile(b.fsys, path.Join(b.dir, file))
		if err != nil {
			b.errs.add(0, field, fmt.Sprintf("read %s: %v", file, err))
			continue
		}
		dec := yaml.NewDecoder(bytes.NewReader(data))
		for n := 0; ; n++ {
			var node yaml.Node
			err := dec.Decode(&node)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				b.errs.add(1, fmt.Sprintf("%s: document %d", file, n), err.Error())
				break
			}
			if len(node.Content) == 0 || node.Content[0].Kind == yaml.ScalarNode && node.Content[0].Tag == "!!null" {
				continue
			}
			o := b.parseObject(file, n, &node)
			if o == nil {
				continue
			}
			key := o.kind + " " + o.ref.String()
			if seen[key] {
				b.errs.add(0, o.field, "object defined twice")
				continue
			}
			seen[key] = true
			b.objects = append(b.objects, o)
		}
	}
}

// parseObject decodes one document; it returns nil after a check 1 rejection.
func (b *builder) parseObject(file string, n int, node *yaml.Node) *object {
	docField := fmt.Sprintf("%s: document %d", file, n)
	var content map[string]any
	var meta metaDoc
	if node.Decode(&content) != nil || node.Decode(&meta) != nil {
		b.errs.add(1, docField, "not a Kubernetes object")
		return nil
	}
	if c, err := jsonValue(content); err != nil {
		b.errs.add(1, docField, err.Error())
		return nil
	} else {
		content, _ = c.(map[string]any)
	}
	if meta.APIVersion == "" || meta.Kind == "" || meta.Metadata.Name == "" {
		b.errs.add(1, docField, "not a Kubernetes object: apiVersion, kind and metadata.name are required")
		return nil
	}
	o := &object{
		file: file, apiVersion: meta.APIVersion, kind: meta.Kind,
		ref:    ObjectRef{Namespace: meta.Metadata.Namespace, Name: meta.Metadata.Name},
		labels: meta.Metadata.Labels, content: content, node: node,
	}
	o.field = fmt.Sprintf("%s: %s %s", file, o.kind, o.ref.Name)
	if o.ref.Namespace != "" {
		o.field = fmt.Sprintf("%s: %s %s", file, o.kind, o.ref)
	}
	namespaced, known := knownKinds[o.group()+"/"+o.kind]
	switch {
	case !known:
		b.errs.add(1, o.field, fmt.Sprintf("kind %s of apiVersion %s is not supported", o.kind, o.apiVersion))
		return nil
	case !namespaced:
		if o.ref.Namespace != "" {
			b.errs.add(1, o.field+" metadata.namespace", "a Namespace has no namespace")
			return nil
		}
	case o.ref.Namespace == "":
		b.errs.add(1, o.field+" metadata.namespace", "namespaced objects must name their namespace")
		return nil
	}
	return o
}

// model builds gateways and routes from the parsed objects.
func (b *builder) model() {
	b.routes = map[ObjectRef]*route{}
	for _, o := range b.objects {
		if o.group() != gatewayAPIGroup {
			continue
		}
		switch o.kind {
		case "Gateway":
			var d gatewayDoc
			if err := o.node.Decode(&d); err != nil {
				b.errs.add(1, o.field, "does not decode as a Gateway: "+err.Error())
				continue
			}
			if d.Spec.GatewayClassName != gatewayClassName {
				b.errs.add(1, o.field+" spec.gatewayClassName", fmt.Sprintf("%q is not %q", d.Spec.GatewayClassName, gatewayClassName))
			}
			gw := &gateway{obj: o}
			for _, l := range d.Spec.Listeners {
				gw.listeners = append(gw.listeners, listener{name: l.Name, port: l.Port})
			}
			b.gateways = append(b.gateways, gw)
		case "HTTPRoute":
			var d httpRouteDoc
			if err := o.node.Decode(&d); err != nil {
				b.errs.add(1, o.field, "does not decode as an HTTPRoute: "+err.Error())
				continue
			}
			b.routes[o.ref] = b.parseRoute(o, &d)
			b.routeOrder = append(b.routeOrder, o.ref)
		}
	}
}

// parseRoute classifies each rule and applies the backendRef port part of check 3.
func (b *builder) parseRoute(o *object, d *httpRouteDoc) *route {
	rt := &route{obj: o}
	for i, r := range d.Spec.Rules {
		ru := &rule{index: i, name: r.Name, headers: map[string]string{}}
		other := 0
		for j, br := range r.BackendRefs {
			group, kind := "", "Service"
			if br.Group != nil {
				group = *br.Group
			}
			if br.Kind != nil {
				kind = *br.Kind
			}
			ns := br.Namespace
			if ns == "" {
				ns = o.ref.Namespace
			}
			switch {
			case (group == "" || group == "core") && kind == "Service":
				if br.Port == nil {
					b.errs.add(3, fmt.Sprintf("%s spec.rules[%d].backendRefs[%d].port", o.field, i, j), "a Service backendRef needs a port")
					continue
				}
				ru.services = append(ru.services, ServicePort{Namespace: ns, Name: br.Name, Port: *br.Port})
			case group == gatewayAPIGroup && kind == "HTTPRoute":
				ru.delegates = append(ru.delegates, delegation{namespace: ns, name: br.Name})
			case group == labelDelegation && kind == "label":
				ru.delegates = append(ru.delegates, delegation{namespace: ns, name: br.Name, byLabel: true})
			default:
				other++
			}
		}
		switch {
		case len(ru.services) > 0:
			ru.kind = ruleForwarding
		case len(ru.delegates) > 0 && other == 0:
			ru.kind = ruleDelegating
		}
		for _, f := range r.Filters {
			if f.RequestHeaderModifier == nil {
				continue
			}
			for _, h := range append(f.RequestHeaderModifier.Add, f.RequestHeaderModifier.Set...) {
				ru.headers[strings.ToLower(h.Name)] = h.Value
			}
		}
		rt.rules = append(rt.rules, ru)
	}
	return rt
}

// delegatesTo reports whether a delegating rule can select child.
func (r *rule) delegatesTo(child *route) bool {
	for _, d := range r.delegates {
		if d.namespace != child.obj.ref.Namespace && !(d.byLabel && d.namespace == labelWildcardNamespace) {
			continue
		}
		if d.byLabel && child.obj.labels[labelDelegationKey] == d.name {
			return true
		}
		if !d.byLabel && (d.name == "" || d.name == "*" || d.name == child.obj.ref.Name) {
			return true
		}
	}
	return false
}
