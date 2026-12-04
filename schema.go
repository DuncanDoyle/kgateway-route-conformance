package routeconformance

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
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

// forbidden maps a field name to the enum value v1alpha1 never accepts there, so a
// newer loader rejects it too.
var forbidden = map[string]string{"method": "HEAD"}

// forbiddenValues walks a decoded case.yaml and returns an error for every field
// that holds its [forbidden] value. D-029 rejects these whatever the
// schemaVersion, also where the schema cannot run.
func forbiddenValues(caseName string, v any, loc []string) []*CaseError {
	var out []*CaseError
	switch t := v.(type) {
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(t)) {
			at := append(slices.Clone(loc), k)
			if got, ok := t[k].(string); ok && got == forbidden[k] && got != "" {
				out = append(out, &CaseError{Case: caseName, Field: fieldPath(at), Message: fmt.Sprintf("value %q is not allowed in v1alpha1", got)})
				continue
			}
			out = append(out, forbiddenValues(caseName, t[k], at)...)
		}
	case []any:
		for i, e := range t {
			out = append(out, forbiddenValues(caseName, e, append(slices.Clone(loc), strconv.Itoa(i)))...)
		}
	}
	return out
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
			bad, isForbidden := forbidden[leaf.InstanceLocation[len(leaf.InstanceLocation)-1]]
			if ok && isForbidden && bad == got {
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
