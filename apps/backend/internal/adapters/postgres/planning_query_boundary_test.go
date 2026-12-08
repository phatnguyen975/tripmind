package postgres

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// planningQueryDirectory holds the authored SQL that Itinerary Planning owns.
const planningQueryDirectory = "../../../db/queries/planning"

// groupOwnedNames are the Travel Groups tables and columns that planning SQL
// must not read: group membership and personal caps come only from the locked
// Travel Groups read (data impact D-05, Codebase Design DR-03).
var groupOwnedNames = []string{"group_memberships", "personal_cap_vnd"}

// groupOwnedReferences lists "<file>: <name>" for every SQL file under dir
// that mentions a name owned by Travel Groups, in any letter case.
func groupOwnedReferences(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ToLower(string(content))
		for _, name := range groupOwnedNames {
			if strings.Contains(text, name) {
				found = append(found, filepath.Base(file)+": "+name)
			}
		}
	}
	slices.Sort(found)
	return found
}

// TestPlanningQueriesDoNotReadGroupMembershipsOrCaps covers T05.1-AC-04.
func TestPlanningQueriesDoNotReadGroupMembershipsOrCaps(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(planningQueryDirectory, "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no planning queries under %s (%v): the check would pass vacuously", planningQueryDirectory, err)
	}
	if found := groupOwnedReferences(t, planningQueryDirectory); len(found) != 0 {
		t.Fatalf("planning SQL reads data owned by Travel Groups: %v", found)
	}
}

// TestGroupOwnedReferenceCheckCatchesViolations proves the check above fails
// when a planning query reads either name, whatever the letter case.
func TestGroupOwnedReferenceCheckCatchesViolations(t *testing.T) {
	dir := t.TempDir()
	write := func(name, sql string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(sql), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("clean.sql", "-- name: Clean :one\nSELECT id FROM planning_sessions;\n")
	write("members.sql", "-- name: Members :many\nSELECT account_id FROM Group_Memberships;\n")
	write("caps.sql", "-- name: Caps :many\nSELECT m.PERSONAL_CAP_VND FROM planning_participants m;\n")

	want := []string{"caps.sql: personal_cap_vnd", "members.sql: group_memberships"}
	if got := groupOwnedReferences(t, dir); !slices.Equal(got, want) {
		t.Fatalf("references = %v, want %v", got, want)
	}
}
