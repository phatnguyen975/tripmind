package planning_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const (
	groupsPath   = "github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
	placesPath   = "github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	accountsPath = "github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// allowedPeerIdentifiers are the only identifiers of the groups and places
// capabilities that Itinerary Planning may name. Group data comes only from
// groups.GroupPlanning and groups.GroupTripParticipants. Checked facts come
// only from the places planning operation, so the identifiers below are that
// operation and the types it takes and returns. Anything else, such as
// places.VisitHistoryReader or the places searcher, would let planning read
// peer data it was not given.
var allowedPeerIdentifiers = map[string][]string{
	groupsPath: {
		"GroupPlanning",         // current budget, membership, eligibility and caps
		"GroupTripParticipants", // who can take part in a group trip
	},
	accountsPath: {}, // interest tags arrive through the planning-owned port
	placesPath: {
		"PlanningFacts",        // the places planning operation
		"PlanningFactsRequest", // what a draft refers to
		"PlanningFactsResult",  // what the active release says about it
		"PlanningPlace",        // facts of one place of the result
		"PlanningOption",       // one priced option of the result
		"TravelLeg",            // a directed pair of places in the result
		"Period",               // an opening period of a place
		"AddOn",                // visit charge relation of an option
		"CoversVisit",          // visit charge relation of an option
		"ErrUnavailable",       // no checked release is active
	},
}

// forbiddenIdentifiers are names planning must not use from any package.
var forbiddenIdentifiers = []string{"VisitHistoryReader"}

// profileIdentifiers reach the profiles of participants. Only Agent Mode may
// read them, so only the file of its profile tool may name them.
var profileIdentifiers = []string{"AgentInterestSource", "AgentVisitedPlaces", "AgentProfiles"}

const profileToolFile = "agent_profiles.go"

// peerViolations returns every use in the sources of a groups or places
// identifier outside the allowed set, every dot import of those packages and
// every mention of a forbidden identifier. Sources are keyed by file name.
func peerViolations(t *testing.T, sources map[string]string) []string {
	t.Helper()
	var found []string
	for _, name := range slices.Sorted(mapKeys(sources)) {
		file, err := parser.ParseFile(token.NewFileSet(), name, sources[name], parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		// peers maps the name an import is known by to its package path.
		peers := map[string]string{}
		for _, imp := range file.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatalf("%s: bad import path %s", name, imp.Path.Value)
			}
			if _, peer := allowedPeerIdentifiers[path]; !peer {
				continue
			}
			local := filepath.Base(path)
			if imp.Name != nil {
				local = imp.Name.Name
			}
			switch local {
			case ".":
				found = append(found, name+": dot import of "+path)
			case "_":
			default:
				peers[local] = path
			}
		}
		reported := map[*ast.Ident]bool{}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				pkg, ok := n.X.(*ast.Ident)
				if !ok || peers[pkg.Name] == "" {
					return true
				}
				if !slices.Contains(allowedPeerIdentifiers[peers[pkg.Name]], n.Sel.Name) {
					reported[n.Sel] = true
					found = append(found, name+": "+pkg.Name+"."+n.Sel.Name+" is not an approved use of "+peers[pkg.Name])
				}
			case *ast.Ident:
				if slices.Contains(forbiddenIdentifiers, n.Name) && !reported[n] {
					found = append(found, name+": "+n.Name+" is forbidden")
				}
				if slices.Contains(profileIdentifiers, n.Name) && filepath.Base(name) != profileToolFile {
					found = append(found, name+": "+n.Name+" belongs to the Agent profile tool")
				}
			}
			return true
		})
	}
	return found
}

// FEAT-004-T03.6-AC-06: the check itself finds every kind of violation and
// accepts the approved uses.
func TestPeerCheckFindsViolationsInSyntheticSources(t *testing.T) {
	header := `package x
import (
	"` + groupsPath + `"
	"` + placesPath + `"
)
`
	cases := map[string]struct {
		source string
		want   []string // substrings, one per expected violation
	}{
		"approved uses": {header + `
var _ groups.GroupPlanning
var _ groups.GroupTripParticipants
var _ places.PlanningFacts
var _ places.PlanningFactsRequest
var _ = places.ErrUnavailable
`, nil},
		"another group operation":  {header + `var _ groups.GroupView`, []string{"groups.GroupView"}},
		"the visit history reader": {header + `var _ places.VisitHistoryReader`, []string{"VisitHistoryReader"}},
		"an accounts operation": {`package x
import "` + accountsPath + `"
var _ accounts.ParticipantInterests`, []string{"accounts.ParticipantInterests"}},
		"another places operation": {header + `var _ places.Searcher`, []string{"places.Searcher"}},
		"an aliased import": {`package x
import g "` + groupsPath + `"
var _ g.GroupView`, []string{"g.GroupView"}},
		"a dot import": {`package x
import . "` + placesPath + `"
var _ Searcher`, []string{"dot import"}},
		"the reader named locally": {`package x
type VisitHistoryReader struct{}`, []string{"VisitHistoryReader"}},
		"an unrelated package with the same selector": {`package x
import "strings"
var _ strings.Builder`, nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := peerViolations(t, map[string]string{"x.go": tc.source})
			if len(got) != len(tc.want) {
				t.Fatalf("violations = %v, want %d matching %v", got, len(tc.want), tc.want)
			}
			for i, want := range tc.want {
				if !strings.Contains(got[i], want) {
					t.Errorf("violation %d = %q, want it to mention %q", i, got[i], want)
				}
			}
		})
	}
}

// sourcesUnder reads every non-test Go file under dir, recursively.
func sourcesUnder(t *testing.T, dir string) map[string]string {
	t.Helper()
	sources := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sources[path] = string(raw)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return sources
}

// FEAT-006-T03.3-AC-04: interests and visited places are read only through the
// ports of the Agent profile tool, which no other planning file may use.
func TestPeerCheckKeepsProfileReadsInTheAgentProfileTool(t *testing.T) {
	ports := "package planning\nvar _ AgentInterestSource\nvar _ AgentVisitedPlaces\nvar _ AgentProfiles\n"
	got := peerViolations(t, map[string]string{"agent_profiles.go": ports})
	if len(got) != 0 {
		t.Errorf("the profile tool's own file = %v", got)
	}
	got = peerViolations(t, map[string]string{"session_edit.go": ports})
	want := []string{"AgentInterestSource", "AgentVisitedPlaces", "AgentProfiles"}
	if len(got) != len(want) {
		t.Fatalf("violations = %v, want one for each of %v", got, want)
	}
	for i := range want {
		if !strings.Contains(got[i], want[i]) {
			t.Errorf("violation %d = %q, want it to mention %q", i, got[i], want[i])
		}
	}
}

// FEAT-004-T03.6-AC-06: no package under internal/modules/planning uses a
// groups or places identifier other than the approved ones, or refers to the
// visit history reader.
func TestPlanningUsesNoPeerDataBeyondItsApprovedOperations(t *testing.T) {
	sources := sourcesUnder(t, ".")
	// Guard against a check that scans nothing: the evidence reader and the
	// private rules are both in the tree.
	for _, want := range []string{"evidence.go", filepath.Join("internal", "domain", "spending.go")} {
		if _, ok := sources[want]; !ok {
			t.Fatalf("the scan did not reach %s; it saw %v", want, slices.Sorted(mapKeys(sources)))
		}
	}
	for _, violation := range peerViolations(t, sources) {
		t.Error(violation)
	}
}

func mapKeys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}
