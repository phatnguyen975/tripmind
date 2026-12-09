package postgres

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// backendRoot is apps/backend, relative to this package.
const backendRoot = "../../.."

// publishingTables are the tables the publishing capability owns.
var publishingTables = regexp.MustCompile(`(?i)\b(posts|post_revisions|post_likes|post_comments)\b`)

// publishingPackages are the import paths planning-side code must not use.
var publishingPackages = []string{
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing",
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/publishingapi",
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/publishingsql",
}

// publishingTableReferences lists the publishing tables a SQL text names, in
// any letter case, comments included.
func publishingTableReferences(sql string) []string {
	var names []string
	for _, match := range publishingTables.FindAllString(sql, -1) {
		if name := strings.ToLower(match); !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// publishingImports lists the publishing packages a Go source file imports.
func publishingImports(t *testing.T, name, source string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), name, source, parser.ImportsOnly)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	var found []string
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatalf("%s: import path %s: %v", name, spec.Path.Value, err)
		}
		for _, banned := range publishingPackages {
			if path == banned || strings.HasPrefix(path, banned+"/") {
				found = append(found, path)
			}
		}
	}
	return found
}

// planningSideGoFiles returns the Go files of the planning capability, its
// HTTP routes, its adapters and wiring, and the Evaluation Runner with its
// adapters, which share the planning workflow. The runner is a separate
// executable that may not exist yet, so any directory under cmd or internal
// whose name mentions evaluation counts when present.
func planningSideGoFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	for _, dir := range []string{
		"internal/modules/planning",
		"internal/httpapi/planningapi",
		"internal/adapters/postgres/internal/planningsql",
	} {
		files = append(files, goFilesBelow(t, filepath.Join(root, dir))...)
	}
	for _, pattern := range []string{"internal/adapters/postgres/planning*.go", "internal/bootstrap/planning*.go"} {
		matches, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, matches...)
	}
	for _, parent := range []string{"cmd", "internal"} {
		entries, err := os.ReadDir(filepath.Join(root, parent))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if entry.IsDir() && strings.Contains(strings.ToLower(entry.Name()), "eval") {
				files = append(files, goFilesBelow(t, filepath.Join(root, parent, entry.Name()))...)
			}
		}
	}
	return files
}

func goFilesBelow(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.HasSuffix(path, ".go") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
	return files
}

// TestPublishingBoundaryCheckersFindReferences proves the checks can fail.
func TestPublishingBoundaryCheckersFindReferences(t *testing.T) {
	for name, test := range map[string]struct {
		sql  string
		want []string
	}{
		"clean":          {"SELECT id FROM schedules WHERE creator_id = $1", nil},
		"posts":          {"SELECT id FROM posts", []string{"posts"}},
		"upper case":     {"select * from POST_LIKES", []string{"post_likes"}},
		"in a comment":   {"-- joins post_comments\nSELECT 1", []string{"post_comments"}},
		"several tables": {"SELECT 1 FROM post_revisions r JOIN posts p ON true", []string{"post_revisions", "posts"}},
		"a longer name":  {"SELECT 1 FROM posts_archive_unrelated", nil},
	} {
		if got := publishingTableReferences(test.sql); !slices.Equal(got, test.want) {
			t.Errorf("%s: references = %v, want %v", name, got, test.want)
		}
	}
	for name, test := range map[string]struct {
		source string
		want   int
	}{
		"clean":       {"package p\nimport \"github.com/phatnguyen975/tripmind/backend/internal/modules/planning\"\n", 0},
		"module":      {"package p\nimport \"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing\"\n", 1},
		"blank":       {"package p\nimport _ \"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing\"\n", 1},
		"aliased":     {"package p\nimport pub \"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing\"\n", 1},
		"routes":      {"package p\nimport \"github.com/phatnguyen975/tripmind/backend/internal/httpapi/publishingapi\"\n", 1},
		"sqlc":        {"package p\nimport \"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/publishingsql\"\n", 1},
		"sub-package": {"package p\nimport \"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing/rules\"\n", 1},
	} {
		if got := publishingImports(t, name+".go", test.source); len(got) != test.want {
			t.Errorf("%s: imports = %v, want %d", name, got, test.want)
		}
	}
}

// TestPlanningDoesNotUsePublishing covers FEAT-012-T01.3-AC-07. Planning
// queries never name the publishing tables, and nothing on the planning side
// imports the publishing capability (Codebase Design DR-03).
func TestPlanningDoesNotUsePublishing(t *testing.T) {
	t.Run("planning SQL", func(t *testing.T) {
		files, err := filepath.Glob(filepath.Join(backendRoot, "db/queries/planning/*.sql"))
		if err != nil || len(files) == 0 {
			t.Fatalf("planning query files = %v, err = %v; the check would pass without reading any", files, err)
		}
		for _, file := range files {
			content, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if names := publishingTableReferences(string(content)); len(names) > 0 {
				t.Errorf("%s names publishing tables %v", filepath.Base(file), names)
			}
		}
	})

	t.Run("planning-side Go imports", func(t *testing.T) {
		files := planningSideGoFiles(t, backendRoot)
		if len(files) < 10 {
			t.Fatalf("scanned %d planning-side files; the check would pass without reading enough", len(files))
		}
		for _, file := range files {
			source, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if imports := publishingImports(t, file, string(source)); len(imports) > 0 {
				t.Errorf("%s imports %v", file, imports)
			}
		}
	})
}
