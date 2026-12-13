// Package toolschema holds the runtime copy of the internal model boundary
// schemas and validates model text against them. The files under schemas are
// byte-identical copies of docs/contracts/components/schemas; edit them there.
package toolschema

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

// The entry files of the boundary. Each definition is a name under $defs.
const (
	StageOutput   = "planning/agent-stage-output.yaml"
	ToolArguments = "planning/agent-tool-arguments.yaml"
	ToolResults   = "planning/agent-tool-results.yaml"
)

// base gives the embedded files absolute locations so that their relative
// references resolve. Nothing is ever fetched from it.
const base = "https://schemas.invalid/"

//go:embed schemas
var embedded embed.FS

var (
	files    = mustSub(embedded, "schemas")
	revision = revisionOf(files)
	compiled = mustCompile(files)
)

// Files is the runtime copy, rooted as docs/contracts/components/schemas.
func Files() fs.FS { return files }

// Revision identifies the definitions; any change to a path or a byte changes it.
func Revision() string { return revision }

// Violation locates one broken rule without quoting model text.
type Violation struct {
	Path string `json:"path"`
	Rule string `json:"rule"`
}

// Validate returns the rules that raw breaks, ordered by location, or nil when
// it conforms. The definition must exist in the named entry file.
func Validate(file, definition string, raw []byte) []Violation {
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return []Violation{{Rule: "json"}}
	}
	err = compiled[file+"#/$defs/"+definition].Validate(value)
	if err == nil {
		return nil
	}
	var invalid *jsonschema.ValidationError
	if !errors.As(err, &invalid) {
		return []Violation{{Rule: "schema"}}
	}
	found := leaves(invalid, nil)
	slices.SortFunc(found, func(a, b Violation) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.Rule, b.Rule))
	})
	return found
}

// leaves keeps only the instance location and keyword of each failure. The
// library's own messages quote submitted values and property names.
func leaves(invalid *jsonschema.ValidationError, found []Violation) []Violation {
	if len(invalid.Causes) > 0 {
		for _, cause := range invalid.Causes {
			found = leaves(cause, found)
		}
		return found
	}
	rule := "schema"
	if keyword := invalid.ErrorKind.KeywordPath(); len(keyword) > 0 {
		rule = keyword[0]
	}
	// Every object schema is closed, so a location names only declared fields
	// and array indexes.
	path := ""
	for _, segment := range invalid.InstanceLocation {
		path += "/" + segment
	}
	return append(found, Violation{Path: path, Rule: rule})
}

func revisionOf(definitions fs.FS) string {
	digest := sha256.New()
	// WalkDir visits in lexical order, and the lengths keep bytes from moving
	// between entries without changing the digest.
	err := fs.WalkDir(definitions, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(definitions, path)
		if err != nil {
			return err
		}
		digest.Write(fmt.Appendf(nil, "%s %d\n", path, len(data)))
		digest.Write(data)
		return nil
	})
	if err != nil {
		panic("agent schemas: " + err.Error())
	}
	return "sha256:" + hex.EncodeToString(digest.Sum(nil))
}

// mustCompile compiles every definition of the entry files, so a broken copy
// fails at start-up instead of during a run.
func mustCompile(definitions fs.FS) map[string]*jsonschema.Schema {
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.AssertFormat()
	documents := map[string]any{}
	err := fs.WalkDir(definitions, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		documents[path], err = decode(definitions, path)
		if err != nil {
			return err
		}
		return compiler.AddResource(base+path, documents[path])
	})
	if err != nil {
		panic("agent schemas: " + err.Error())
	}
	schemas := map[string]*jsonschema.Schema{}
	for _, file := range []string{StageOutput, ToolArguments, ToolResults} {
		defs, ok := documents[file].(map[string]any)["$defs"].(map[string]any)
		if !ok {
			panic("agent schemas: no $defs in " + file)
		}
		for name := range defs {
			schemas[file+"#/$defs/"+name] = compiler.MustCompile(base + file + "#/$defs/" + name)
		}
	}
	return schemas
}

// decode reads a YAML schema as the JSON value the compiler expects.
func decode(definitions fs.FS, path string) (any, error) {
	raw, err := fs.ReadFile(definitions, path)
	if err != nil {
		return nil, err
	}
	var document any
	if err := yaml.Unmarshal(raw, &document); err != nil {
		return nil, err
	}
	asJSON, err := json.Marshal(document)
	if err != nil {
		return nil, err
	}
	return jsonschema.UnmarshalJSON(bytes.NewReader(asJSON))
}

func mustSub(files fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(files, dir)
	if err != nil {
		panic("agent schemas: " + err.Error())
	}
	return sub
}

// Inline returns a definition with every reference replaced by its target, for
// a reader that cannot follow references. Annotations that constrain nothing
// are left out.
func Inline(file, definition string) (json.RawMessage, error) {
	node, err := lookup(file, "/$defs/"+definition)
	if err != nil {
		return nil, err
	}
	return json.Marshal(node)
}

// lookup returns the value at the pointer of a file, with its references inlined.
func lookup(file, pointer string) (any, error) {
	node, err := decode(files, file)
	if err != nil {
		return nil, err
	}
	for _, segment := range strings.Split(pointer, "/") {
		if segment == "" {
			continue
		}
		object, _ := node.(map[string]any)
		found, ok := object[segment]
		if !ok {
			return nil, fmt.Errorf("agent schemas: %s has no %s", file, pointer)
		}
		node = found
	}
	return inline(file, node)
}

// inline replaces the references of a node of the file. Keywords beside a
// reference are kept over those of its target.
func inline(file string, node any) (any, error) {
	switch node := node.(type) {
	case []any:
		items := make([]any, len(node))
		for i, item := range node {
			resolved, err := inline(file, item)
			if err != nil {
				return nil, err
			}
			items[i] = resolved
		}
		return items, nil
	case map[string]any:
		object := map[string]any{}
		if reference, ok := node["$ref"].(string); ok {
			relative, pointer, _ := strings.Cut(reference, "#")
			target := file
			if relative != "" {
				target = path.Join(path.Dir(file), relative)
			}
			resolved, err := lookup(target, pointer)
			if err != nil {
				return nil, err
			}
			fields, ok := resolved.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("agent schemas: %s is not an object", reference)
			}
			maps.Copy(object, fields)
		}
		for key, value := range node {
			if key == "$ref" || key == "$schema" || key == "examples" {
				continue
			}
			resolved, err := inline(file, value)
			if err != nil {
				return nil, err
			}
			object[key] = resolved
		}
		return object, nil
	}
	return node, nil
}
