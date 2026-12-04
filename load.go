package routeconformance

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"path"
	"slices"

	"go.yaml.in/yaml/v3"
)

// rawCase mirrors case.yaml. It is decoded only when the schema found no invalid
// failure; unknown fields are ignored here and reported as a skip.
type rawCase struct {
	SchemaVersion string             `yaml:"schemaVersion"`
	Name          string             `yaml:"name"`
	Description   string             `yaml:"description"`
	Source        *Source            `yaml:"source"`
	Kgateway      MinorRange         `yaml:"kgateway"`
	Features      []string           `yaml:"features"`
	Settings      map[string]string  `yaml:"settings"`
	Resources     []string           `yaml:"resources"`
	CreationOrder [][]string         `yaml:"creationOrder"`
	NonForwarding []rawNonForwarding `yaml:"nonForwarding"`
	Requests      []rawRequest       `yaml:"requests"`
}

type rawRef struct {
	Namespace string `yaml:"namespace"`
	Name      string `yaml:"name"`
}

type rawRuleRef struct {
	Index *int   `yaml:"index"`
	Name  string `yaml:"name"`
}

type rawBackend struct {
	Namespace string `yaml:"namespace"`
	Name      string `yaml:"name"`
	Port      int    `yaml:"port"`
}

type rawNonForwarding struct {
	Route     rawRef     `yaml:"route"`
	Rule      rawRuleRef `yaml:"rule"`
	Signature struct {
		Status       int               `yaml:"status"`
		Headers      map[string]string `yaml:"headers"`
		BodyContains string            `yaml:"bodyContains"`
	} `yaml:"signature"`
}

type rawRequest struct {
	Name    string `yaml:"name"`
	Request struct {
		Gateway *rawRef           `yaml:"gateway"`
		Port    int               `yaml:"port"`
		Host    string            `yaml:"host"`
		Method  string            `yaml:"method"`
		Path    string            `yaml:"path"`
		Headers map[string]string `yaml:"headers"`
		Scheme  string            `yaml:"scheme"`
	} `yaml:"request"`
	Expect    rawExpect `yaml:"expect"`
	Overrides []struct {
		Minors []string  `yaml:"minors"`
		Expect rawExpect `yaml:"expect"`
		Reason string    `yaml:"reason"`
	} `yaml:"overrides"`
	Control string `yaml:"control"`
}

type rawExpect struct {
	Outcome  string       `yaml:"outcome"`
	Route    *rawRef      `yaml:"route"`
	Rule     *rawRuleRef  `yaml:"rule"`
	Backend  *rawBackend  `yaml:"backend"`
	Backends []rawBackend `yaml:"backends"`
	Listener *struct {
		Name string `yaml:"name"`
	} `yaml:"listener"`
	Chain      []string `yaml:"chain"`
	Unprovable *struct {
		Reason string `yaml:"reason"`
	} `yaml:"unprovable"`
	Note string `yaml:"note"`
}

// loadCase reads one case directory. It returns the case, or a skip when the case
// needs a newer loader, or an error joining every rejection.
func loadCase(fsys fs.FS, dir, dirName string) (*Case, *Skip, error) {
	data, err := fs.ReadFile(fsys, path.Join(dir, "case.yaml"))
	if err != nil {
		return nil, nil, &CaseError{Case: dirName, Field: "case.yaml", Message: err.Error()}
	}
	var doc any
	if err := decodeOne(data, &doc); err != nil {
		return nil, nil, &CaseError{Case: dirName, Field: "case.yaml", Message: err.Error()}
	}
	// The head is read before the JSON conversion, so a newer case whose new
	// fields hold values JSON cannot (an unquoted date) is still skipped (D-029).
	h := readHead(doc)
	forbid := forbiddenValues(dirName, doc, nil)
	doc, err = jsonValue(doc)
	if err != nil {
		if h.newerVersion {
			// The schema cannot run, but a forbidden value still rejects the case (D-029).
			if len(forbid) > 0 {
				errs := &caseErrors{caseName: dirName}
				for _, e := range forbid {
					errs.list = append(errs.list, e)
				}
				return nil, nil, errs.err()
			}
			return nil, &Skip{Case: dirName, Fields: []string{fmt.Sprintf("schemaVersion: %q", h.version)}}, nil
		}
		return nil, nil, &CaseError{Case: dirName, Field: "case.yaml", Message: err.Error()}
	}
	// Check 9 runs first, on settings read straight from the document, so no
	// schema result, typed decode or skip can hide it. Only a newer schemaVersion
	// comes before it (D-029). A check 9 rejection rules out every skip, and the
	// case's other rejections join it.
	errs := &caseErrors{caseName: dirName}
	if !h.newerVersion {
		checkSettings(errs, h.settings)
	}
	rejected := len(errs.list) > 0
	res, err := validateSchema(dirName, doc)
	if err != nil {
		return nil, nil, err
	}
	if len(res.invalid) > 0 {
		for _, e := range res.invalid {
			errs.list = append(errs.list, e)
		}
		return nil, nil, errs.err()
	}
	if h.newerVersion {
		return nil, &Skip{Case: dirName, Fields: res.unknown}, nil
	}
	var raw rawCase
	if err := decodeOne(data, &raw); err != nil {
		if len(res.unknown) > 0 && !rejected {
			return nil, &Skip{Case: dirName, Fields: res.unknown}, nil
		}
		errs.list = append(errs.list, &CaseError{Case: dirName, Field: "case.yaml", Message: err.Error()})
		return nil, nil, errs.err()
	}
	b := &builder{fsys: fsys, dir: dir, raw: &raw, errs: errs}
	unknown := slices.Concat(res.unknown, unknownSettings(raw.Settings), unknownOrderKinds(raw.CreationOrder))
	if len(unknown) > 0 {
		if rejected {
			return nil, nil, errs.err()
		}
		return nil, &Skip{Case: dirName, Fields: unknown}, nil
	}
	if raw.Name != dirName {
		b.errs.add(0, "name", fmt.Sprintf("%q is not the directory name %q", raw.Name, dirName))
	}
	cs := b.build()
	if err := b.errs.err(); err != nil {
		return nil, nil, err
	}
	return cs, nil, nil
}

// decodeOne decodes a file that must hold exactly one YAML document.
func decodeOne(data []byte, out any) error {
	return decode(data, out, false)
}

// decodeStrict is decodeOne that also rejects unknown fields.
func decodeStrict(data []byte, out any) error {
	return decode(data, out, true)
}

func decode(data []byte, out any, strict bool) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(strict)
	if err := dec.Decode(out); err != nil {
		return err
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("more than one YAML document")
	}
	return nil
}

// jsonValue converts a decoded YAML value into JSON types: maps, slices, strings,
// bools, nil, int64 and float64, as encoding/json and Kubernetes unstructured use.
func jsonValue(v any) (any, error) {
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			c, err := jsonValue(e)
			if err != nil {
				return nil, err
			}
			t[k] = c
		}
		return t, nil
	case []any:
		for i, e := range t {
			c, err := jsonValue(e)
			if err != nil {
				return nil, err
			}
			t[i] = c
		}
		return t, nil
	case nil, bool, string, int64, float64:
		return t, nil
	case int:
		return int64(t), nil
	case uint64:
		if t <= math.MaxInt64 {
			return int64(t), nil
		}
		return float64(t), nil
	default:
		return nil, fmt.Errorf("value of type %T is not JSON", v)
	}
}

// caseErrors collects the rejections of one case.
type caseErrors struct {
	caseName string
	list     []error
}

func (e *caseErrors) add(check int, field, msg string) {
	e.list = append(e.list, &CaseError{Case: e.caseName, Field: field, Check: check, Message: msg})
}

func (e *caseErrors) err() error {
	switch len(e.list) {
	case 0:
		return nil
	case 1:
		return e.list[0]
	}
	return errors.Join(e.list...)
}

// schemaVersion is the case format this loader reads.
const schemaVersion = "v1alpha1"

// head is what the loader reads from a case before the schema: whether the
// schemaVersion is newer, and the settings with string values.
type head struct {
	version      string
	newerVersion bool
	settings     map[string]string
}

// readHead reads the exact top-level keys schemaVersion and settings from a
// decoded case.yaml and ignores everything else, so no other content can
// change the result. A settings value that is not a string is left out; the
// schema rejects it.
func readHead(doc any) head {
	m, _ := doc.(map[string]any)
	var h head
	if v, ok := m["schemaVersion"].(string); ok && v != schemaVersion {
		h.version, h.newerVersion = v, true
	}
	if s, ok := m["settings"].(map[string]any); ok {
		h.settings = map[string]string{}
		for k, v := range s {
			if str, ok := v.(string); ok {
				h.settings[k] = str
			}
		}
	}
	return h
}
