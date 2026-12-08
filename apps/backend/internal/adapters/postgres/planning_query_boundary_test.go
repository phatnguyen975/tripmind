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

// Names planning SQL must not read. Group membership and personal caps come
// only from the locked Travel Groups read (data impact D-05, Codebase Design
// DR-03).
const (
	membershipsTable = "group_memberships"
	capColumn        = "personal_cap_vnd"
)

// writesScheduleSnapshot reports whether a statement is the insert of a
// traveler into schedule_participants whose only mention of the cap column is
// in its column list. A Save has to store each traveler's own cap at
// acceptance, and that write is the one place planning SQL may name it.
func writesScheduleSnapshot(code string) bool {
	if !strings.HasPrefix(strings.TrimSpace(code), "insert into schedule_participants") {
		return false
	}
	values := strings.Index(code, "values")
	return values >= 0 && strings.LastIndex(code, capColumn) < values
}

// statements splits SQL text into its `-- name:` statements.
func statements(text string) []string {
	var out []string
	for _, line := range strings.SplitAfter(text, "\n") {
		if strings.HasPrefix(line, "-- name:") || len(out) == 0 {
			out = append(out, "")
		}
		out[len(out)-1] += line
	}
	return out
}

// withoutComments drops the `--` comment lines of a statement.
func withoutComments(statement string) string {
	var code []string
	for _, line := range strings.Split(statement, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "--") {
			code = append(code, line)
		}
	}
	return strings.Join(code, "\n")
}

// groupOwnedReferences lists "<file>: <name>" for every SQL file under dir
// that reads data owned by Travel Groups, in any letter case: it mentions the
// memberships table at all, or the cap column anywhere but in the snapshot
// insert of a schedule's travelers.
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
		names := map[string]bool{}
		for _, statement := range statements(strings.ToLower(string(content))) {
			if strings.Contains(statement, membershipsTable) {
				names[membershipsTable] = true
			}
			if code := withoutComments(statement); strings.Contains(code, capColumn) && !writesScheduleSnapshot(code) {
				names[capColumn] = true
			}
		}
		for name := range names {
			found = append(found, filepath.Base(file)+": "+name)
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

// TestGroupOwnedReferenceCheckAllowsOnlyTheScheduleSnapshotInsert proves the
// check lets a planning query write the cap a schedule keeps at acceptance and
// nothing else that names a cap: a Save has to store each traveler's own cap,
// but no planning query may read a cap from Travel Groups or from the schedule.
func TestGroupOwnedReferenceCheckAllowsOnlyTheScheduleSnapshotInsert(t *testing.T) {
	dir := t.TempDir()
	write := func(name, sql string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(sql), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("snapshot.sql", `-- name: InsertParticipant :exec
-- Stores the cap at acceptance.
INSERT INTO schedule_participants (schedule_id, revision_no, account_id, personal_cap_vnd, estimated_spend_vnd)
VALUES ($1, 1, $2, $3, $4);
`)
	write("read.sql", "-- name: ReadSnapshot :many\nSELECT personal_cap_vnd FROM schedule_participants;\n")
	write("update.sql", "-- name: ChangeSnapshot :exec\nUPDATE schedule_participants SET personal_cap_vnd = 1000;\n")
	write("mixed.sql", `-- name: InsertParticipant :exec
INSERT INTO schedule_participants (schedule_id, revision_no, account_id, personal_cap_vnd, estimated_spend_vnd)
VALUES ($1, 1, $2, $3, $4);

-- name: ReadGroupCaps :many
SELECT personal_cap_vnd FROM group_memberships;
`)

	want := []string{"mixed.sql: group_memberships", "mixed.sql: personal_cap_vnd", "read.sql: personal_cap_vnd", "update.sql: personal_cap_vnd"}
	if got := groupOwnedReferences(t, dir); !slices.Equal(got, want) {
		t.Fatalf("references = %v, want %v", got, want)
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
