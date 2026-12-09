package publishing

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// forbiddenImports are packages whose use would give the content rule access
// to a database, the network, the file system, the process or an adapter. A
// path is forbidden when it equals an entry or lies below it.
var forbiddenImports = []string{
	"database/sql",
	"net",
	"os",
	"io/fs",
	"io/ioutil",
	"path/filepath",
	"syscall",
	"github.com/jackc/pgx",
	"github.com/gin-gonic/gin",
	"github.com/phatnguyen975/tripmind/backend/internal/adapters",
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi",
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap",
	"github.com/phatnguyen975/tripmind/backend/internal/config",
}

func isForbiddenImport(path string) bool {
	return slices.ContainsFunc(forbiddenImports, func(prefix string) bool {
		return path == prefix || strings.HasPrefix(path, prefix+"/")
	}) || strings.Contains(path, "/adapters/") || strings.HasSuffix(path, "/adapters")
}

// purityViolations lists what a source file does that the content rule must
// not: forbidden imports, dot imports and any reference to time.Now.
func purityViolations(t *testing.T, name, source string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), name, source, parser.ImportsOnly|parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	var violations []string
	timeNames := map[string]bool{}
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatalf("%s: import path %s: %v", name, spec.Path.Value, err)
		}
		local := ""
		if spec.Name != nil {
			local = spec.Name.Name
		}
		switch {
		case local == ".":
			violations = append(violations, "dot import of "+path)
		case isForbiddenImport(path):
			violations = append(violations, "imports "+path)
		}
		if path == "time" {
			if local == "" {
				local = "time"
			}
			timeNames[local] = true
		}
	}

	// Imports alone do not show a call, so parse the whole file for selectors.
	full, err := parser.ParseFile(token.NewFileSet(), name, source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	ast.Inspect(full, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if pkg, ok := selector.X.(*ast.Ident); ok && timeNames[pkg.Name] && selector.Sel.Name == "Now" {
			violations = append(violations, "references time.Now")
		}
		return true
	})
	return violations
}

// contentRuleFiles returns the rule's non-test source files.
func contentRuleFiles(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob("content*.go")
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, path := range paths {
		if !strings.HasSuffix(path, "_test.go") {
			files = append(files, path)
		}
	}
	return files
}

// TestPurityCheckerFindsForbiddenUse proves the check can fail.
func TestPurityCheckerFindsForbiddenUse(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
		want   int
	}{
		{"clean", "package p\nimport (\"encoding/json\"; \"time\")\nvar _ time.Duration\nvar _ = json.Marshal\n", 0},
		{"database", "package p\nimport \"database/sql\"\nvar _ sql.DB\n", 1},
		{"pgx", "package p\nimport _ \"github.com/jackc/pgx/v5/stdlib\"\n", 1},
		{"net/http", "package p\nimport \"net/http\"\nvar _ http.Client\n", 1},
		{"net/url", "package p\nimport \"net/url\"\nvar _ url.URL\n", 1},
		{"os", "package p\nimport \"os\"\nvar _ = os.Getenv\n", 1},
		{"file system", "package p\nimport (\"io/fs\"; \"io/ioutil\")\nvar _ fs.FS\nvar _ = ioutil.ReadAll\n", 2},
		{"gin", "package p\nimport \"github.com/gin-gonic/gin\"\nvar _ gin.Context\n", 1},
		{"adapter", "package p\nimport \"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres\"\n", 1},
		{"httpapi", "package p\nimport \"github.com/phatnguyen975/tripmind/backend/internal/httpapi/publishingapi\"\n", 1},
		{"time.Now call", "package p\nimport \"time\"\nvar _ = time.Now()\n", 1},
		{"time.Now value", "package p\nimport \"time\"\nvar clock = time.Now\n", 1},
		{"aliased time.Now", "package p\nimport clock \"time\"\nvar _ = clock.Now()\n", 1},
		{"dot import", "package p\nimport . \"time\"\nvar _ = Now()\n", 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := purityViolations(t, test.name+".go", test.source); len(got) != test.want {
				t.Fatalf("violations = %v, want %d", got, test.want)
			}
		})
	}
}

// TestContentRuleHasNoOutsideAccess covers FEAT-012-T01.2-AC-05: the rule
// reaches no database, network, file system, operating system, clock or
// TripMind adapter.
func TestContentRuleHasNoOutsideAccess(t *testing.T) {
	files := contentRuleFiles(t)
	for _, required := range []string{"content.go", "content_parse.go", "content_grammar.go"} {
		if !slices.Contains(files, required) {
			t.Fatalf("rule files = %v, missing %s", files, required)
		}
	}
	for _, name := range files {
		source, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if violations := purityViolations(t, name, string(source)); len(violations) > 0 {
			t.Errorf("%s: %s", name, strings.Join(violations, "; "))
		}
	}
}
