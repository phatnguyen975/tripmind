package domain_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// forbiddenImports are the import paths, and everything below them, that the
// pure Schedule Rules must not use: databases, the network, HTTP, the file
// system, the operating system and TripMind's own adapters.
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
}

// clockCalls are the time functions that read the clock.
var clockCalls = map[string]bool{"Now": true, "Since": true, "Until": true}

func isForbidden(path string) bool {
	for _, f := range forbiddenImports {
		if path == f || strings.HasPrefix(path, f+"/") {
			return true
		}
	}
	return false
}

// pureSourceViolations returns every forbidden import and clock read in the
// non-test Go files of dir.
func pureSourceViolations(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatalf("list source files: %v", err)
	}
	var found []string
	checked := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		checked++
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, file, nil, parser.ImportsOnly|parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}
		timeName := ""
		for _, imp := range parsed.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatalf("%s: bad import path %s", file, imp.Path.Value)
			}
			if isForbidden(path) {
				found = append(found, filepath.Base(file)+" imports "+path)
			}
			if path == "time" {
				timeName = "time"
				if imp.Name != nil {
					timeName = imp.Name.Name
				}
			}
		}
		if timeName == "" {
			continue
		}
		full, err := parser.ParseFile(fset, file, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}
		ast.Inspect(full, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == timeName && clockCalls[sel.Sel.Name] {
				found = append(found, filepath.Base(file)+" reads the clock with time."+sel.Sel.Name)
			}
			return true
		})
	}
	if checked == 0 {
		t.Fatalf("no non-test Go source files in %s", dir)
	}
	return found
}

// T01.1-AC-05: the Schedule Rules take explicit inputs and perform no
// database, network, file or clock access.
func TestScheduleRulesSourceIsPure(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("working directory: %v", err)
	}
	for _, v := range pureSourceViolations(t, wd) {
		t.Error(v)
	}
}
