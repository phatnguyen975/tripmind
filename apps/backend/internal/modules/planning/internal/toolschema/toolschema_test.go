package toolschema

import (
	"bytes"
	"io/fs"
	"os"
	"slices"
	"testing"
	"testing/fstest"
)

const contractSchemas = "../../../../../../../docs/contracts/components/schemas"

// pinnedSchemas is the three entry files of the internal model boundary and
// every file they reference.
var pinnedSchemas = []string{
	"places/place-id.yaml",
	"planning/agent-day-frame-entry.yaml",
	"planning/agent-stage-output.yaml",
	"planning/agent-tool-arguments.yaml",
	"planning/agent-tool-results.yaml",
	"planning/local-date.yaml",
	"planning/quantity.yaml",
}

// drifted describes each named definition that the runtime copy lacks or holds
// with different bytes than the contract.
func drifted(runtime, contracts fs.FS, names []string) []string {
	var problems []string
	for _, name := range names {
		held, err := fs.ReadFile(runtime, name)
		if err != nil {
			problems = append(problems, "runtime copy lacks "+name)
			continue
		}
		pinned, err := fs.ReadFile(contracts, name)
		switch {
		case err != nil:
			problems = append(problems, "contract lacks "+name)
		case !bytes.Equal(held, pinned):
			problems = append(problems, name+" differs from the contract")
		}
	}
	return problems
}

// FEAT-006-T03.1-AC-01
func TestRuntimeSchemasMatchTheContracts(t *testing.T) {
	for _, problem := range drifted(Files(), os.DirFS(contractSchemas), pinnedSchemas) {
		t.Error(problem)
	}
	var held []string
	err := fs.WalkDir(Files(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			held = append(held, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(held, pinnedSchemas) {
		t.Errorf("runtime copy holds %v, want %v", held, pinnedSchemas)
	}
}

// FEAT-006-T03.1-AC-01: the comparison itself reports every kind of drift.
func TestDriftFromTheContractsIsReported(t *testing.T) {
	contracts := fstest.MapFS{"a.yaml": {Data: []byte("type: string\n")}}
	cases := map[string]struct {
		runtime, contracts fstest.MapFS
		want               []string
	}{
		"same bytes":       {contracts, contracts, nil},
		"changed bytes":    {fstest.MapFS{"a.yaml": {Data: []byte("type: integer\n")}}, contracts, []string{"a.yaml differs from the contract"}},
		"missing copy":     {fstest.MapFS{}, contracts, []string{"runtime copy lacks a.yaml"}},
		"missing contract": {contracts, fstest.MapFS{}, []string{"contract lacks a.yaml"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := drifted(tc.runtime, tc.contracts, []string{"a.yaml"})
			if name == "same bytes" {
				// Guard the empty case against a comparison that never reports.
				got = append(got, drifted(fstest.MapFS{}, tc.contracts, []string{"a.yaml"})...)
				tc.want = []string{"runtime copy lacks a.yaml"}
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("drifted = %q, want %q", got, tc.want)
			}
		})
	}
}

// FEAT-006-T03.1-AC-01
func TestRevisionIdentifiesTheDefinitions(t *testing.T) {
	file := func(data string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(data)} }
	base := revisionOf(fstest.MapFS{"a.yaml": file("one"), "b.yaml": file("two")})
	if !bytes.HasPrefix([]byte(base), []byte("sha256:")) || len(base) != len("sha256:")+64 {
		t.Fatalf("revision = %q, want a sha256 digest", base)
	}
	if again := revisionOf(fstest.MapFS{"b.yaml": file("two"), "a.yaml": file("one")}); again != base {
		t.Errorf("the same definitions gave %q and %q", base, again)
	}
	for name, changed := range map[string]fstest.MapFS{
		"edited definition":        {"a.yaml": file("one"), "b.yaml": file("two!")},
		"renamed definition":       {"a.yaml": file("one"), "c.yaml": file("two")},
		"added definition":         {"a.yaml": file("one"), "b.yaml": file("two"), "c.yaml": file("")},
		"bytes moved across files": {"a.yaml": file("onet"), "b.yaml": file("wo")},
	} {
		if revisionOf(changed) == base {
			t.Errorf("%s kept the revision", name)
		}
	}
}
