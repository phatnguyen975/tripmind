package evaluation_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/evaluation"
)

func TestReserveOutputCreatesAnEmptyDirectory(t *testing.T) {
	w := newWorkspace(t)
	out := w.path("out")
	if err := evaluation.ReserveOutput(out, w.path("data")); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(out)
	if err != nil || len(entries) != 0 {
		t.Errorf("entries = %v, err = %v", entries, err)
	}
}

// link creates a symbolic link, which not every test host allows.
func link(t *testing.T, target, name string) {
	t.Helper()
	if err := os.Symlink(target, name); err != nil {
		t.Skipf("symbolic links are not available: %v", err)
	}
}

func TestReserveOutputRejectsAnUnusableTarget(t *testing.T) {
	for name, tc := range map[string]struct {
		rule   string
		target func(t *testing.T, w *workspace) (out, data string)
	}{
		"existing empty directory": {"must not exist", func(t *testing.T, w *workspace) (string, string) {
			w.write("out/child", "")
			w.remove("out/child")
			return w.path("out"), w.path("data")
		}},
		"existing directory": {"must not exist", func(_ *testing.T, w *workspace) (string, string) {
			w.write("out/manifest.json", "earlier run")
			return w.path("out"), w.path("data")
		}},
		"existing file": {"must not exist", func(_ *testing.T, w *workspace) (string, string) {
			w.write("out", "earlier run")
			return w.path("out"), w.path("data")
		}},
		"requests file": {"must not exist", func(_ *testing.T, w *workspace) (string, string) {
			return w.path("requests.jsonl"), w.path("data")
		}},
		"dangling link": {"must not exist", func(t *testing.T, w *workspace) (string, string) {
			link(t, w.path("elsewhere"), w.path("out"))
			return w.path("out"), w.path("data")
		}},
		"the data folder": {"outside the data folder", func(_ *testing.T, w *workspace) (string, string) {
			return w.path("data"), w.path("data")
		}},
		"inside the data folder": {"outside the data folder", func(_ *testing.T, w *workspace) (string, string) {
			return w.path("data/out"), w.path("data")
		}},
		"below the data folder": {"outside the data folder", func(_ *testing.T, w *workspace) (string, string) {
			w.write("data/runs/keep", "")
			return w.path("data/runs/out"), w.path("data")
		}},
		"through a link into the data folder": {"outside the data folder", func(t *testing.T, w *workspace) (string, string) {
			link(t, w.path("data"), w.path("alias"))
			return w.path("alias/out"), w.path("data")
		}},
		"data given as a link": {"outside the data folder", func(t *testing.T, w *workspace) (string, string) {
			link(t, w.path("data"), w.path("alias"))
			return w.path("data/out"), w.path("alias")
		}},
		"relative paths": {"outside the data folder", func(t *testing.T, w *workspace) (string, string) {
			t.Chdir(w.path("data"))
			return "out", "."
		}},
		"missing parent": {"parent directory", func(_ *testing.T, w *workspace) (string, string) {
			return w.path("runs/out"), w.path("data")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkspace(t)
			out, data := tc.target(t, w)
			before := w.snapshot()
			err := evaluation.ReserveOutput(out, data)
			if err == nil || !strings.Contains(err.Error(), "--out") || !strings.Contains(err.Error(), tc.rule) {
				t.Errorf("err = %v, want %q", err, tc.rule)
			}
			if after := w.snapshot(); len(after) != len(before) {
				t.Errorf("the folder changed: %d entries, then %d in %s", len(before), len(after), filepath.Base(out))
			}
		})
	}
}
