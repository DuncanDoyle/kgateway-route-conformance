package routeconformance

import (
	"bytes"
	"errors"
	"fmt"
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

// forbidden lists enum values v1alpha1 never accepts, by field name. A newer
// loader rejects them too, so they are invalid, not unknown.
var forbidden = map[string][]string{
	"method": {"HEAD"},
}

// schemaResult sorts schema failures into unknown (newer loader) and invalid.
type schemaResult struct {
	unknown   []string
	invalid   []*CaseError
	forbidden bool // a value v1alpha1 never accepts; the case is invalid even with unknown fields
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
	for _, leaf := range leaves(ve, nil) {
		loc := fieldPath(leaf.InstanceLocation)
		switch k := leaf.ErrorKind.(type) {
		case *kind.AdditionalProperties:
			for _, p := range k.Properties {
				res.unknown = append(res.unknown, joinField(loc, p))
			}
			continue
		case *kind.Enum:
			if got, ok := k.Got.(string); ok && sameType(got, k.Want) {
				if isForbidden(leaf.InstanceLocation, got) {
					res.forbidden = true
					res.invalid = append(res.invalid, &CaseError{Case: caseName, Field: loc, Message: fmt.Sprintf("value %q is not allowed in v1alpha1", got)})
				} else {
					res.unknown = append(res.unknown, fmt.Sprintf("%s: %q", loc, got))
				}
				continue
			}
		case *kind.Const:
			if got, ok := k.Got.(string); ok && loc == "schemaVersion" {
				res.unknown = append(res.unknown, fmt.Sprintf("%s: %q", loc, got))
				continue
			}
		}
		res.invalid = append(res.invalid, &CaseError{Case: caseName, Field: loc, Message: leafMessage(leaf)})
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

func sameType(got string, want []any) bool {
	for _, w := range want {
		if _, ok := w.(string); !ok {
			return false
		}
	}
	return true
}

func isForbidden(loc []string, got string) bool {
	if len(loc) == 0 {
		return false
	}
	for _, v := range forbidden[loc[len(loc)-1]] {
		if v == got {
			return true
		}
	}
	return false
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
