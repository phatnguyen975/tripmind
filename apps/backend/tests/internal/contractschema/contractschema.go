//go:build integration

// Package contractschema checks response bodies against the pinned OpenAPI
// description on disk. It reads only files below docs/contracts and refuses
// any other location, so a check never makes a network call.
package contractschema

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

// Contracts compiles schemas of the pinned OpenAPI description.
type Contracts struct {
	root     string
	compiler *jsonschema.Compiler
}

// Response is a documented response of one operation.
type Response struct {
	Status       string
	MediaType    string
	CacheControl string
	schemaURL    string
}

// New opens docs/contracts of the repository.
func New(t *testing.T) *Contracts {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the contract helpers")
	}
	root, err := filepath.Abs(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "..", "docs", "contracts"))
	if err != nil {
		t.Fatal(err)
	}
	c := &Contracts{root: root, compiler: jsonschema.NewCompiler()}
	c.compiler.DefaultDraft(jsonschema.Draft2020)
	c.compiler.AssertFormat()
	c.compiler.UseLoader(localLoader{root: root})
	return c
}

// Response resolves the documented response of status for the path item file,
// such as "paths/places/places.yaml", following references to shared
// response and header files.
func (c *Contracts) Response(t *testing.T, pathItem, status string) Response {
	t.Helper()
	return c.ResponseOf(t, pathItem, "get", status)
}

// ResponseOf is Response for the operation of an HTTP method, in lower case,
// such as "post".
func (c *Contracts) ResponseOf(t *testing.T, pathItem, method, status string) Response {
	t.Helper()
	file := pathItem
	node := c.read(t, file)
	response := mapAt(t, node, method, "responses", status)
	pointer := "/" + method + "/responses/" + status
	if ref, ok := response["$ref"].(string); ok {
		file = path.Join(path.Dir(file), ref)
		response, pointer = c.read(t, file), ""
	}
	out := Response{Status: status, CacheControl: c.cacheControl(t, file, response)}
	content, _ := response["content"].(map[string]any)
	if len(content) == 0 {
		// A response without a body, such as a 204, documents no media type.
		return out
	}
	if len(content) != 1 {
		t.Fatalf("%s %s documents %d media types, want one", pathItem, status, len(content))
	}
	for mediaType, value := range content {
		schema, _ := value.(map[string]any)["schema"].(map[string]any)
		out.MediaType = mediaType
		out.schemaURL = c.url(file) + "#" + pointer + "/content/" + escapePointer(mediaType) + "/schema"
		if ref, ok := schema["$ref"].(string); ok {
			out.schemaURL = c.url(path.Join(path.Dir(file), ref))
		}
	}
	return out
}

// cacheControl reads the constant the response documents for its
// Cache-Control header, following a reference to a shared header file.
func (c *Contracts) cacheControl(t *testing.T, file string, response map[string]any) string {
	t.Helper()
	headers, _ := response["headers"].(map[string]any)
	header, _ := headers["Cache-Control"].(map[string]any)
	if ref, ok := header["$ref"].(string); ok {
		header = c.read(t, path.Join(path.Dir(file), ref))
	}
	schemaOfHeader, _ := header["schema"].(map[string]any)
	value, _ := schemaOfHeader["const"].(string)
	return value
}

// Validate checks a response body against the documented schema. It refuses an
// event stream, whose documented schema, a string, would accept any JSON string;
// ValidateEvents checks one.
func (c *Contracts) Validate(t *testing.T, response Response, body []byte) error {
	t.Helper()
	if response.MediaType == EventStream {
		return fmt.Errorf("an %s response is checked event by event", EventStream)
	}
	if response.schemaURL == "" {
		// A response without a body documents no schema; the body must be empty.
		if len(body) != 0 {
			return fmt.Errorf("the response documents no body, got %d bytes", len(body))
		}
		return nil
	}
	schema, err := c.compiler.Compile(response.schemaURL)
	if err != nil {
		t.Fatalf("compile %s: %v", response.schemaURL, err)
	}
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("body is not JSON: %w", err)
	}
	return schema.Validate(value)
}

// EventStream is the media type of a stream of server-sent events.
const EventStream = "text/event-stream"

// EventRules is what an operation says in prose about the events of its stream,
// which OpenAPI 3.1 cannot describe as a schema.
type EventRules struct {
	// Name is the name of every event.
	Name string
	// RevisionField is the field of an event's data that its id equals.
	RevisionField string
	// DataSchema is the schema file of an event's data, below docs/contracts.
	DataSchema string
}

var decimalID = regexp.MustCompile(`^[0-9]+$`)

// ValidateEvents checks a text/event-stream body: blank-line-terminated events
// that follow the rules, at least one of them, and comments.
func (c *Contracts) ValidateEvents(t *testing.T, response Response, rules EventRules, body []byte) error {
	t.Helper()
	if response.MediaType != EventStream {
		return fmt.Errorf("a %s response is not an event stream", response.MediaType)
	}
	schema, err := c.compiler.Compile(c.url(rules.DataSchema))
	if err != nil {
		t.Fatalf("compile %s: %v", rules.DataSchema, err)
	}

	events := 0
	fields := map[string]string{}
	for line := range strings.Lines(string(body)) {
		line, terminated := strings.CutSuffix(line, "\n")
		switch {
		case !terminated:
			return fmt.Errorf("the stream ends inside the line %q", line)
		case line == "" && len(fields) > 0:
			events++
			if err := checkEvent(schema, rules, fields); err != nil {
				return fmt.Errorf("event %d: %w", events, err)
			}
			clear(fields)
		case line == "" || strings.HasPrefix(line, ":"):
		default:
			name, value, _ := strings.Cut(line, ":")
			value = strings.TrimPrefix(value, " ")
			earlier, repeated := fields[name]
			switch {
			case name != "id" && name != "event" && name != "data":
				return fmt.Errorf("undocumented line %q", line)
			case repeated && name != "data":
				return fmt.Errorf("an event states %q twice", name)
			case repeated:
				// The lines of one event's data are joined by line breaks.
				value = earlier + "\n" + value
			}
			fields[name] = value
		}
	}
	if len(fields) > 0 {
		return errors.New("the last event has no closing blank line")
	}
	if events == 0 {
		return errors.New("the stream has no event")
	}
	return nil
}

func checkEvent(schema *jsonschema.Schema, rules EventRules, fields map[string]string) error {
	if fields["event"] != rules.Name {
		return fmt.Errorf("event name %q, want %q", fields["event"], rules.Name)
	}
	id := fields["id"]
	if !decimalID.MatchString(id) {
		return fmt.Errorf("id %q is not a decimal number", id)
	}
	value, err := jsonschema.UnmarshalJSON(strings.NewReader(fields["data"]))
	if err != nil {
		return fmt.Errorf("data is not JSON: %w", err)
	}
	if err := schema.Validate(value); err != nil {
		return err
	}
	data, _ := value.(map[string]any)
	if revision, _ := data[rules.RevisionField].(json.Number); revision.String() != id {
		return fmt.Errorf("id %s, but %s is %q", id, rules.RevisionField, revision)
	}
	return nil
}

// Load reads one location the way schema compilation does. It exists so a
// test can show that a location outside the contract directory is refused.
func (c *Contracts) Load(location string) (any, error) {
	return localLoader{root: c.root}.Load(location)
}

func (c *Contracts) url(file string) string {
	p := filepath.ToSlash(filepath.Join(c.root, file))
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

func (c *Contracts) read(t *testing.T, file string) map[string]any {
	t.Helper()
	document, err := localLoader{root: c.root}.Load(c.url(file))
	if err != nil {
		t.Fatal(err)
	}
	node, ok := document.(map[string]any)
	if !ok {
		t.Fatalf("%s is not an object", file)
	}
	return node
}

func mapAt(t *testing.T, node map[string]any, keys ...string) map[string]any {
	t.Helper()
	for _, key := range keys {
		next, ok := node[key].(map[string]any)
		if !ok {
			t.Fatalf("the contract has no %q at %v", key, keys)
		}
		node = next
	}
	return node
}

func escapePointer(token string) string {
	return strings.ReplaceAll(strings.ReplaceAll(token, "~", "~0"), "/", "~1")
}

// localLoader reads YAML files below root as JSON values.
type localLoader struct{ root string }

func (l localLoader) Load(location string) (any, error) {
	parsed, err := url.Parse(location)
	if err != nil || parsed.Scheme != "file" {
		return nil, fmt.Errorf("refusing to load %q: only files of docs/contracts are read", location)
	}
	p := parsed.Path
	if runtime.GOOS == "windows" && len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	file := filepath.Clean(p)
	if rel, err := filepath.Rel(l.root, file); err != nil || strings.HasPrefix(rel, "..") {
		return nil, fmt.Errorf("refusing to load %q: outside docs/contracts", location)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var document any
	if err := yaml.Unmarshal(raw, &document); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	asJSON, err := json.Marshal(document)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return jsonschema.UnmarshalJSON(bytes.NewReader(asJSON))
}
