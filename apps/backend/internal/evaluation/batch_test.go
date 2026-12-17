package evaluation_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/evaluation"
)

const calendarFile = "calendar/2026/holidays-VN-2026-r1.json"

// workspace is a writable copy of the valid synthetic batch.
type workspace struct {
	t         *testing.T
	root      string
	calendars []string
}

func newWorkspace(t *testing.T) *workspace {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("testdata/valid")); err != nil {
		t.Fatal(err)
	}
	return &workspace{t: t, root: root, calendars: []string{calendarFile}}
}

func (w *workspace) path(name string) string { return filepath.Join(w.root, filepath.FromSlash(name)) }

func (w *workspace) write(name, content string) {
	w.t.Helper()
	if err := os.MkdirAll(filepath.Dir(w.path(name)), 0o750); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(w.path(name), []byte(content), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

func (w *workspace) read(name string) []byte {
	w.t.Helper()
	raw, err := os.ReadFile(w.path(name))
	if err != nil {
		w.t.Fatal(err)
	}
	return raw
}

func (w *workspace) remove(name string) {
	w.t.Helper()
	if err := os.Remove(w.path(name)); err != nil {
		w.t.Fatal(err)
	}
}

// edit decodes a JSON input, changes it and writes it back.
func (w *workspace) edit(name string, change func(document any)) {
	w.t.Helper()
	var document any
	if err := json.Unmarshal(w.read(name), &document); err != nil {
		w.t.Fatal(err)
	}
	change(document)
	raw, err := json.Marshal(document)
	if err != nil {
		w.t.Fatal(err)
	}
	w.write(name, string(raw))
}

func (w *workspace) load() (evaluation.Batch, error) {
	calendars := make([]string, len(w.calendars))
	for i, name := range w.calendars {
		calendars[i] = w.path(name)
	}
	return evaluation.LoadBatch(evaluation.Inputs{
		DataDir:       w.path("data"),
		RequestsFile:  w.path("requests.jsonl"),
		CalendarFiles: calendars,
	})
}

func (w *workspace) accepted() evaluation.Batch {
	w.t.Helper()
	batch, err := w.load()
	if err != nil {
		w.t.Fatalf("batch rejected: %v", err)
	}
	return batch
}

func (w *workspace) rejected() []evaluation.Violation {
	w.t.Helper()
	batch, err := w.load()
	var rejection *evaluation.InputError
	if !errors.As(err, &rejection) || len(rejection.Violations) == 0 {
		w.t.Fatalf("want an input rejection, got error %v", err)
	}
	if len(batch.Requests) != 0 || len(batch.Places) != 0 {
		w.t.Error("a rejected batch must be empty")
	}
	return rejection.Violations
}

// find returns the first violation of a file and line whose diagnostic holds
// every fragment.
func find(t *testing.T, violations []evaluation.Violation, file string, line int, fragments ...string) evaluation.Violation {
	t.Helper()
next:
	for _, v := range violations {
		if v.File != file || v.Line != line {
			continue
		}
		for _, fragment := range fragments {
			if !strings.Contains(v.String(), fragment) {
				continue next
			}
		}
		return v
	}
	t.Fatalf("no violation of %s line %d with %q in %v", file, line, fragments, violations)
	return evaluation.Violation{}
}

// snapshot records the bytes and modification time of every file.
func (w *workspace) snapshot() map[string]string {
	w.t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(w.root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// A fresh stat avoids stale directory timestamps in Windows listing
		// entries just after the fixture files are copied.
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		content := ""
		// A link is recorded by its name alone: it may point to a directory or nowhere.
		if entry.Type().IsRegular() {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			content = string(raw)
		}
		files[path] = info.ModTime().String() + "\x00" + content
		return nil
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return files
}
