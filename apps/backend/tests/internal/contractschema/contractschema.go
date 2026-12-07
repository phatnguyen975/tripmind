//go:build integration

// Package contractschema checks response bodies against the pinned OpenAPI
// description on disk. It reads only files below docs/contracts and refuses
// any other location, so a check never makes a network call.
package contractschema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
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

// Validate checks a response body against the documented schema.
func (c *Contracts) Validate(t *testing.T, response Response, body []byte) error {
	t.Helper()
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
