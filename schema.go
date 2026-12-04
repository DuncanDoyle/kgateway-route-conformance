package routeconformance

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"go.yaml.in/yaml/v3"
)

const schemaPath = "schema/v1alpha1/case.schema.json"

var compiledSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	data, err := embedded.ReadFile(schemaPath)
	if err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(schemaPath, doc); err != nil {
		return nil, err
	}
	return c.Compile(schemaPath)
})

// forbiddenValue is a value v1alpha1 never accepts at one field, so a newer
// loader rejects it too (D-029). Path is the field's instance path; "*" is any
// array index.
type forbiddenValue struct {
	path  []string
	value string
}

// forbidden lists the values D-029 rejects whatever the schemaVersion: the
// request method HEAD, which the schema's request.method enum leaves out.
var forbidden = []forbiddenValue{{path: []string{"requests", "*", "request", "method"}, value: "HEAD"}}

// isForbidden reports whether got at the instance location loc is a [forbidden] value.
func isForbidden(loc []string, got string) bool {
	return slices.ContainsFunc(forbidden, func(f forbiddenValue) bool {
		return f.value == got && pathMatches(f.path, loc)
	})
}

// pathMatches reports whether loc is pattern, with "*" matching any array index.
func pathMatches(pattern, loc []string) bool {
	if len(pattern) != len(loc) {
		return false
	}
	for i, p := range pattern {
		if _, err := strconv.Atoi(loc[i]); p == "*" && err == nil {
			continue
		}
		if p != loc[i] {
			return false
		}
	}
	return true
}

// forbiddenValues finds the [forbidden] values in a case.yaml by walking its YAML
// nodes along each forbidden path, before any JSON conversion, so a newer case
// whose values have no JSON form, or whose maps have non-string keys, is still
// checked (D-029).
func forbiddenValues(caseName string, data []byte) []*CaseError {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil || len(doc.Content) == 0 {
		return nil
	}
	var out []*CaseError
	for _, f := range forbidden {
		walkPath(doc.Content[0], f.path, nil, func(loc []string, n *yaml.Node) {
			if n.Kind == yaml.ScalarNode && n.Tag == "!!str" && n.Value == f.value {
				out = append(out, &CaseError{Case: caseName, Field: fieldPath(loc), Message: fmt.Sprintf("value %q is not allowed in v1alpha1", n.Value)})
			}
		})
	}
	return out
}

// walkPath calls fn for each node at path under n; "*" visits every sequence item.
func walkPath(n *yaml.Node, path, loc []string, fn func([]string, *yaml.Node)) {
	if len(path) == 0 {
		fn(loc, n)
		return
	}
	switch {
	case path[0] == "*" && n.Kind == yaml.SequenceNode:
		for i, c := range n.Content {
			walkPath(c, path[1:], append(slices.Clone(loc), strconv.Itoa(i)), fn)
		}
	case n.Kind == yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			if k := n.Content[i]; k.Kind == yaml.ScalarNode && k.Value == path[0] {
				walkPath(n.Content[i+1], path[1:], append(slices.Clone(loc), path[0]), fn)
			}
		}
	}
}

// schemaResult sorts schema failures into unknown (newer loader) and invalid.
type schemaResult struct {
	unknown []string
	// invalid holds the failures that are not at or under an unknown field or value.
	invalid []*CaseError
}

// validateSchema checks a decoded case.yaml against the schema. See the package
// documentation for how failures are sorted.
func validateSchema(caseName string, doc any) (schemaResult, error) {
	sch, err := compiledSchema()
	if err != nil {
		return schemaResult{}, fmt.Errorf("compile schema: %w", err)
	}
	err = sch.Validate(doc)
	var ve *jsonschema.ValidationError
	if err == nil {
		return schemaResult{}, nil
	}
	if !errors.As(err, &ve) {
		return schemaResult{}, err
	}
	var res schemaResult
	var unknownAt [][]string // locations of unknown fields and values
	var invalid []*jsonschema.ValidationError
	for _, leaf := range leaves(ve, nil) {
		loc := fieldPath(leaf.InstanceLocation)
		switch k := leaf.ErrorKind.(type) {
		case *kind.AdditionalProperties:
			for _, p := range k.Properties {
				res.unknown = append(res.unknown, joinField(loc, p))
				unknownAt = append(unknownAt, append(slices.Clone(leaf.InstanceLocation), p))
			}
			continue
		case *kind.Enum:
			got, ok := k.Got.(string)
			if ok && isForbidden(leaf.InstanceLocation, got) {
				res.invalid = append(res.invalid, &CaseError{Case: caseName, Field: loc, Message: fmt.Sprintf("value %q is not allowed in v1alpha1", got)})
				continue
			}
			if ok && stringEnum(k.Want) {
				res.unknown = append(res.unknown, fmt.Sprintf("%s: %q", loc, got))
				unknownAt = append(unknownAt, leaf.InstanceLocation)
				continue
			}
		case *kind.Const:
			// A newer schemaVersion explains every other failure.
			if got, ok := k.Got.(string); ok && loc == "schemaVersion" {
				res.unknown = append(res.unknown, fmt.Sprintf("%s: %q", loc, got))
				unknownAt = append(unknownAt, nil)
				continue
			}
		}
		invalid = append(invalid, leaf)
	}
	for _, leaf := range invalid {
		explained := slices.ContainsFunc(unknownAt, func(u []string) bool {
			return len(leaf.InstanceLocation) >= len(u) && slices.Equal(leaf.InstanceLocation[:len(u)], u)
		})
		if !explained {
			res.invalid = append(res.invalid, &CaseError{Case: caseName, Field: fieldPath(leaf.InstanceLocation), Message: leafMessage(leaf)})
		}
	}
	return res, nil
}

// leaves returns the innermost validation errors.
func leaves(e *jsonschema.ValidationError, out []*jsonschema.ValidationError) []*jsonschema.ValidationError {
	if len(e.Causes) == 0 {
		return append(out, e)
	}
	for _, c := range e.Causes {
		out = leaves(c, out)
	}
	return out
}

// leafMessage drops the "at '/x':" prefix of the validator's message.
func leafMessage(e *jsonschema.ValidationError) string {
	msg := e.Error()
	if _, after, ok := strings.Cut(msg, "': "); ok {
		return after
	}
	return msg
}

func stringEnum(want []any) bool {
	for _, w := range want {
		if _, ok := w.(string); !ok {
			return false
		}
	}
	return true
}

// fieldPath renders an instance location as requests[0].request.method.
func fieldPath(loc []string) string {
	var b strings.Builder
	for _, seg := range loc {
		if _, err := strconv.Atoi(seg); err == nil {
			b.WriteString("[" + seg + "]")
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('.')
		}
		b.WriteString(seg)
	}
	if b.Len() == 0 {
		return "(case)"
	}
	return b.String()
}

func joinField(base, name string) string {
	if base == "(case)" {
		return name
	}
	return base + "." + name
}
