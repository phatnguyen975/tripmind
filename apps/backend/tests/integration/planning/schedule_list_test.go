//go:build integration

package planningintegration

import (
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

const (
	scheduleListItem = "paths/planning/schedules.yaml"
	// baosGroupID is a group of Bao alone, and unknownGroupID names no group.
	baosGroupID     = "00000000-0000-0000-0000-0000000000c8"
	unknownGroupID  = "00000000-0000-0000-0000-0000000000c9"
	pageOneSavedAt  = "2026-12-07 10:00:00+00"
	pageTwoSavedAt  = "2026-12-07 11:00:00+00"
	pageTreeSavedAt = "2026-12-07 12:00:00+00"
)

// saveIndividualAs has the account save an individual schedule of 2026-12-12 and
// returns its identifier. Each call needs its own key.
func (s *startServer) saveIndividualAs(t *testing.T, account, key string) string {
	t.Helper()
	started := s.post(t, account, "application/json", startBody(twoDays, budget))
	if started.Code != http.StatusCreated {
		t.Fatalf("start = %d %s", started.Code, started.Body.String())
	}
	session := decode(t, started)["sessionId"].(string)
	if put := s.put(t, account, session, edit(1, saturday, stopJSON("", "p001", 540, 600, ""))); put.Code != http.StatusOK {
		t.Fatalf("draft = %d %s", put.Code, put.Body.String())
	}
	saved := s.save(t, account, key, s.reviewAs(t, account, session).body(), "Accept-Language: en")
	if saved.Code != http.StatusCreated {
		t.Fatalf("save = %d %s", saved.Code, saved.Body.String())
	}
	return decode(t, saved)["scheduleId"].(string)
}

// savedAt sets the Save time of schedules, so a test controls the order.
func (s *startServer) savedAt(at string, ids ...string) {
	s.t.Helper()
	for _, id := range ids {
		s.exec(`UPDATE schedules SET created_at = $2::timestamptz, updated_at = $2::timestamptz WHERE id = $1`, id, at)
	}
}

// seedGroupsOf creates a group for each identifier, organized by and holding
// only the account. The organizer key is deferred, so each group and its
// membership commit together.
func (s *startServer) seedGroupsOf(t *testing.T, organizer, name string, ids ...string) {
	t.Helper()
	err := pgx.BeginFunc(s.ctx, s.conn, func(tx pgx.Tx) error {
		for _, id := range ids {
			for _, statement := range []string{
				`INSERT INTO travel_groups (id, name, organizer_account_id, created_at) VALUES ($1, $3, $2, '2026-12-02 10:00:00+00')`,
				`INSERT INTO group_memberships (group_id, account_id, joined_at) VALUES ($1, $2, '2026-12-02 10:00:00+00')`,
			} {
				args := []any{id, organizer}
				if strings.Contains(statement, "$3") {
					args = append(args, name+" "+id[len(id)-2:])
				}
				if _, err := tx.Exec(s.ctx, statement, args...); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed the groups of %s: %v", organizer, err)
	}
}

// listPage is a decoded page of GET /schedules.
type listPage struct {
	ids    []string
	cursor string
	body   map[string]any
}

func (s *startServer) listAs(t *testing.T, account, query string) (*httptest.ResponseRecorder, listPage) {
	t.Helper()
	target := "/schedules"
	if query != "" {
		target += "?" + query
	}
	response := s.send(t, http.MethodGet, target, account)
	var page listPage
	if response.Code == http.StatusOK {
		page.body = decode(t, response)
		for _, item := range page.body["items"].([]any) {
			page.ids = append(page.ids, item.(map[string]any)["scheduleId"].(string))
		}
		page.cursor, _ = page.body["nextCursor"].(string)
	}
	return response, page
}

// walk follows nextCursor to the end with the page size and returns every
// identifier in the order the pages gave them.
func (s *startServer) walk(t *testing.T, account, query string, limit int) []string {
	t.Helper()
	var all []string
	cursor := ""
	for pages := 0; pages < 20; pages++ {
		q := "limit=" + itoa(limit)
		if query != "" {
			q += "&" + query
		}
		if cursor != "" {
			q += "&cursor=" + cursor
		}
		response, page := s.listAs(t, account, q)
		s.documentedAs(t, scheduleListItem, "get", "200", response)
		all = append(all, page.ids...)
		if page.cursor == "" {
			return all
		}
		cursor = page.cursor
	}
	t.Fatalf("the pages never ended: %v", all)
	return nil
}

// listFixture is Linh's two individual schedules, the group schedule Minh saved
// for "Saigon Weekend" with Linh, Minh and An, and Bao's own schedule, saved at
// known times: the second individual schedule is the newest and the first is the
// oldest.
type listFixture struct {
	first, group, second, bao string
}

func (s *startServer) seedList(t *testing.T) listFixture {
	t.Helper()
	f := listFixture{}
	f.first = s.saveIndividualAs(t, linhID, "save-key-list-0001")
	f.second = s.saveIndividualAs(t, linhID, "save-key-list-0002")
	f.bao = s.saveIndividualAs(t, baoViewID, "save-key-list-0003")
	f.group, _ = s.savedGroupSchedule(t, linhID, minhID, anID)
	s.savedAt(pageOneSavedAt, f.first)
	s.savedAt(pageTwoSavedAt, f.group)
	s.savedAt(pageTreeSavedAt, f.second)
	s.savedAt("2026-12-07 12:30:00+00", f.bao)
	return f
}

// FEAT-004-T06.4-AC-01: Linh pages through her own schedules and the group's,
// newest first, and never sees Bao's.
func TestListSchedulesPagesNewestFirstWithAnOpaqueCursor(t *testing.T) {
	s := newGroupViewServer(t)
	f := s.seedList(t)

	response, first := s.listAs(t, linhID, "limit=2")
	s.documentedAs(t, scheduleListItem, "get", "200", response)
	if !slices.Equal(first.ids, []string{f.second, f.group}) || first.cursor == "" {
		t.Fatalf("first page = %v with cursor %q, want the newest two and a cursor", first.ids, first.cursor)
	}
	response, second := s.listAs(t, linhID, "limit=2&cursor="+first.cursor)
	s.documentedAs(t, scheduleListItem, "get", "200", response)
	if !slices.Equal(second.ids, []string{f.first}) || second.cursor != "" || second.body["nextCursor"] != nil {
		t.Fatalf("second page = %v with cursor %q, want the oldest and a null cursor", second.ids, second.cursor)
	}
	if all := append(slices.Clone(first.ids), second.ids...); slices.Contains(all, f.bao) || len(all) != 3 {
		t.Fatalf("pages together = %v, want Linh's three and not Bao's", all)
	}

	response, whole := s.listAs(t, linhID, "")
	s.documentedAs(t, scheduleListItem, "get", "200", response)
	if !slices.Equal(whole.ids, []string{f.second, f.group, f.first}) || whole.body["nextCursor"] != nil {
		t.Fatalf("list without a limit = %v, want all three and a null cursor", whole.ids)
	}
}

// FEAT-004-T06.4-AC-02: schedules saved at the same instant are ordered by
// identifier, and any page size walks the same sequence once.
func TestListSchedulesOrdersSchedulesOfTheSameInstantByIdentifier(t *testing.T) {
	s := newGroupViewServer(t)
	f := s.seedList(t)
	s.savedAt(pageTwoSavedAt, f.first, f.second)

	// All three schedules were saved at the same instant, so identifier order is
	// the whole order.
	s.savedAt(pageTwoSavedAt, f.group)
	want := []string{f.first, f.second, f.group}
	slices.Sort(want)

	for _, limit := range []int{1, 2, 3} {
		if got := s.walk(t, linhID, "", limit); !slices.Equal(got, want) {
			t.Errorf("limit %d walked %v, want %v", limit, got, want)
		}
	}
}

// FEAT-004-T06.4-AC-03: every rejected parameter is named and the problem
// follows the contract.
func TestListSchedulesRejectsInvalidParameters(t *testing.T) {
	s := newGroupViewServer(t)
	for name, tc := range map[string]struct {
		query string
		want  string
	}{
		"limit zero":         {"limit=0", "limit"},
		"limit above range":  {"limit=51", "limit"},
		"limit not a number": {"limit=abc", "limit"},
		"group malformed":    {"groupId=not-a-uuid", "groupId"},
		"cursor malformed":   {"cursor=%2A%2A%2A", "cursor"},
		"cursor too long":    {"cursor=" + strings.Repeat("A", 513), "cursor"},
		"unknown parameter":  {"state=open", "state"},
		"limit repeated":     {"limit=1&limit=2", "limit"},
	} {
		response := s.send(t, http.MethodGet, "/schedules?"+tc.query, linhID)
		s.documentedAs(t, scheduleListItem, "get", "400", response)
		if got := problemType(t, response); got != "invalid-planning-query" {
			t.Errorf("%s: problem %q, want invalid-planning-query", name, got)
		}
		if !strings.Contains(response.Body.String(), `"name":"`+tc.want+`"`) {
			t.Errorf("%s: body %s does not name %s", name, response.Body.String(), tc.want)
		}
	}
}

// FEAT-004-T06.4-AC-04: a group of someone else and a group that does not exist
// are the same empty page, and the filter keeps only that group's schedules.
func TestListSchedulesFilteredByAGroup(t *testing.T) {
	s := newGroupViewServer(t)
	f := s.seedList(t)
	s.seedGroupsOf(t, baoViewID, "Hue Getaway", baosGroupID)

	otherResponse, _ := s.listAs(t, linhID, "groupId="+baosGroupID)
	unknownResponse, _ := s.listAs(t, linhID, "groupId="+unknownGroupID)
	s.documentedAs(t, scheduleListItem, "get", "200", otherResponse)
	s.documentedAs(t, scheduleListItem, "get", "200", unknownResponse)
	if otherResponse.Body.String() != unknownResponse.Body.String() || otherResponse.Body.String() != `{"items":[],"nextCursor":null}` {
		t.Errorf("another member's group %s, unknown group %s; want the same empty page", otherResponse.Body.String(), unknownResponse.Body.String())
	}

	response, page := s.listAs(t, linhID, "groupId="+strings.ToUpper(groupID))
	s.documentedAs(t, scheduleListItem, "get", "200", response)
	if !slices.Equal(page.ids, []string{f.group}) {
		t.Errorf("filtered by Saigon Weekend = %v, want only %s", page.ids, f.group)
	}
}

// FEAT-004-T06.4-AC-05: leaving the group removes its schedules from the list,
// the creator's own included, and ineligible accounts are refused.
func TestListSchedulesAfterMembersLeaveTheGroup(t *testing.T) {
	s := newGroupViewServer(t)
	f := s.seedList(t)

	s.exec(`UPDATE travel_groups SET organizer_account_id = $2 WHERE id = $1`, groupID, minhID)
	s.exec(`DELETE FROM group_memberships WHERE group_id = $1 AND account_id = $2`, groupID, linhID)
	if _, page := s.listAs(t, linhID, ""); !slices.Equal(page.ids, []string{f.second, f.first}) {
		t.Errorf("Linh after leaving = %v, want only her two individual schedules", page.ids)
	}
	response, page := s.listAs(t, linhID, "groupId="+groupID)
	s.documentedAs(t, scheduleListItem, "get", "200", response)
	if len(page.ids) != 0 {
		t.Errorf("Linh filtered by the group she left = %v, want an empty page", page.ids)
	}

	s.exec(`UPDATE travel_groups SET organizer_account_id = $2 WHERE id = $1`, groupID, anID)
	s.exec(`DELETE FROM group_memberships WHERE group_id = $1 AND account_id = $2`, groupID, minhID)
	if _, page := s.listAs(t, minhID, ""); slices.Contains(page.ids, f.group) {
		t.Errorf("Minh, the creator, after leaving = %v, want no entry of the group", page.ids)
	}
	if _, page := s.listAs(t, minhID, "groupId="+groupID); len(page.ids) != 0 {
		t.Errorf("Minh filtered by the group he left = %v, want an empty page", page.ids)
	}

	s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, anID)
	for _, account := range []string{anID, adminID} {
		response := s.send(t, http.MethodGet, "/schedules", account)
		s.documentedAs(t, scheduleListItem, "get", "403", response)
	}
	s.documentedAs(t, scheduleListItem, "get", "401", s.send(t, http.MethodGet, "/schedules", ""))
}

// FEAT-004-T06.4-AC-06: a group entry names the group and shows the status the
// view shows, and no body carries a cap.
func TestListSchedulesShowsTheCurrentStatusOfGroupSchedulesWithoutCaps(t *testing.T) {
	s := newGroupViewServer(t)
	f := s.seedList(t)

	entry := func() map[string]any {
		t.Helper()
		response, page := s.listAs(t, linhID, "")
		s.documentedAs(t, scheduleListItem, "get", "200", response)
		for i, id := range page.ids {
			if id == f.group {
				return page.body["items"].([]any)[i].(map[string]any)
			}
		}
		t.Fatalf("the group schedule is not listed: %v", page.ids)
		return nil
	}
	viewStatus := func() any {
		return decode(t, s.viewIn(t, linhID, f.group, "en"))["budgetStatus"]
	}

	got := entry()
	if !reflect.DeepEqual(got["group"], map[string]any{"groupId": groupID, "name": "Saigon Weekend"}) || got["creatorDisplayName"] != "Minh" || got["scope"] != "group" {
		t.Errorf("entry group %v, creator %v, scope %v; want Saigon Weekend, Minh and group", got["group"], got["creatorDisplayName"], got["scope"])
	}
	if !reflect.DeepEqual(got["budgetStatus"], wantStatus("withinLimits", 3_000_000, []any{}, []any{})) {
		t.Errorf("status = %v, want withinLimits", got["budgetStatus"])
	}

	s.setGroupBudget(t, linhID, 2_500_000)
	got = entry()
	if !reflect.DeepEqual(got["budgetStatus"], wantStatus("overBudget", 2_500_000, []any{"groupBudget"}, []any{})) || !reflect.DeepEqual(got["budgetStatus"], viewStatus()) {
		t.Errorf("status after the cut = %v, want overBudget with groupBudget, the view's %v", got["budgetStatus"], viewStatus())
	}

	s.setGroupBudget(t, linhID, 3_000_000)
	s.setMyCap(t, minhID, 800_000)
	s.setMyCap(t, anID, 400_000)
	response, page := s.listAs(t, linhID, "")
	got = entry()
	if !reflect.DeepEqual(got["budgetStatus"], wantStatus("overBudget", 3_000_000, []any{"applicableCap"}, []any{linhID, minhID, anID})) || !reflect.DeepEqual(got["budgetStatus"], viewStatus()) {
		t.Errorf("status with caps = %v, want overBudget with applicableCap for all three, the view's %v", got["budgetStatus"], viewStatus())
	}
	for _, leak := range []string{"800000", "400000"} {
		if strings.Contains(response.Body.String(), leak) {
			t.Errorf("the list contains %s: %s", leak, response.Body.String())
		}
	}
	for i, id := range page.ids {
		if id == f.group {
			continue
		}
		item := page.body["items"].([]any)[i].(map[string]any)
		if item["scope"] != "individual" || item["group"] != nil || item["budgetStatus"] != nil {
			t.Errorf("individual entry %v, want no group and no status", item)
		}
	}
}

// FEAT-004-T06.4-AC-08: the list does not need an active release.
func TestListSchedulesWithoutAnActiveRelease(t *testing.T) {
	s := newGroupViewServer(t)
	f := s.seedList(t)
	s.exec(`UPDATE checked_releases SET is_active = false`)

	response, page := s.listAs(t, linhID, "")

	s.documentedAs(t, scheduleListItem, "get", "200", response)
	if !slices.Equal(page.ids, []string{f.second, f.group, f.first}) {
		t.Fatalf("list = %v, want Linh's three schedules", page.ids)
	}
}

// statementOf reads a named statement of the authored planning SQL, without its
// comments, and numbers its named arguments in the order given, so the plan is
// the plan of the SQL the server runs.
func statementOf(t *testing.T, name string, arguments ...string) string {
	t.Helper()
	raw, err := os.ReadFile("../../../db/queries/planning/schedules.sql")
	if err != nil {
		t.Fatal(err)
	}
	var code []string
	inside := false
	for _, line := range strings.Split(string(raw), "\n") {
		switch {
		case strings.HasPrefix(line, "-- name: "+name+" "):
			inside = true
		case strings.HasPrefix(line, "-- name:"):
			inside = false
		case inside && !strings.HasPrefix(strings.TrimSpace(line), "--"):
			code = append(code, line)
		}
	}
	if len(code) == 0 {
		t.Fatalf("statement %s not found", name)
	}
	text := strings.Join(code, "\n")
	for i, argument := range arguments {
		text = strings.ReplaceAll(text, "sqlc.arg("+argument+")", "$"+itoa(i+1))
	}
	if strings.Contains(text, "sqlc.") {
		t.Fatalf("statement %s has an argument that was not numbered:\n%s", name, text)
	}
	return text
}

// FEAT-004-T06.4-AC-09: with sequential scans off, the list reads the schedules
// of a member of several groups through the two D-08 indexes.
func TestListSchedulesReadsTheListIndexes(t *testing.T) {
	s := newGroupViewServer(t)
	s.exec(`INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
		SELECT ('30000000-0000-0000-0000-' || lpad(n::text, 12, '0'))::uuid, 'plan' || n || '@example.test', 'Plan', 'member', 'active', 'hash', now()
		FROM generate_series(1, 20) AS n`)
	s.seedGroupsOf(t, linhID, "Plan group",
		"40000000-0000-0000-0000-000000000001", "40000000-0000-0000-0000-000000000002",
		"40000000-0000-0000-0000-000000000003", "40000000-0000-0000-0000-000000000004")
	var releaseID string
	if err := s.conn.QueryRow(s.ctx, `SELECT id::text FROM checked_releases LIMIT 1`).Scan(&releaseID); err != nil {
		t.Fatal(err)
	}
	// Linh and twenty other creators each hold individual schedules, and four
	// groups hold group schedules, so one list is a small part of the table.
	s.exec(`INSERT INTO planning_sessions (id, creator_id, group_id, mode, state, input_revision, draft_revision, request, created_at, updated_at)
		SELECT ('50000000-0000-0000-0000-' || lpad(k::text, 12, '0'))::uuid,
			CASE WHEN k % 4 = 0 THEN $1::uuid ELSE ('30000000-0000-0000-0000-' || lpad((k % 20 + 1)::text, 12, '0'))::uuid END,
			NULL, 'manual', 'saved', 1, 1, '{}', timestamptz '2026-11-01 00:00:00+00', timestamptz '2026-11-01 00:00:00+00'
		FROM generate_series(1, 2000) AS k`, linhID)
	err := pgx.BeginFunc(s.ctx, s.conn, func(tx pgx.Tx) error {
		for _, statement := range []string{
			`INSERT INTO schedules (id, session_id, creator_id, group_id, mode, current_revision_no, created_at, updated_at)
			 SELECT p.id, p.id, p.creator_id,
				CASE WHEN k % 3 = 0 THEN ('40000000-0000-0000-0000-' || lpad((k % 4 + 1)::text, 12, '0'))::uuid END,
				'manual', 1, timestamptz '2026-12-01 00:00:00+00' + k * interval '1 minute', timestamptz '2026-12-01 00:00:00+00' + k * interval '1 minute'
			 FROM planning_sessions p, generate_series(1, 2000) AS k WHERE p.id = ('50000000-0000-0000-0000-' || lpad(k::text, 12, '0'))::uuid`,
			`INSERT INTO schedule_revisions (schedule_id, revision_no, accepted_by, accepted_at, checked_release_id, origin_place_id,
				start_date, end_date, day_windows, budget_vnd, warnings, weather_evidence)
			 SELECT id, 1, creator_id, created_at, '` + releaseID + `', 'p017', date '2026-12-12', date '2026-12-12', '[]', 1000000, '[]', '{"places":[]}' FROM schedules`,
		} {
			if _, err := tx.Exec(s.ctx, statement); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed schedules: %v", err)
	}
	s.exec(`ANALYZE schedules`)

	groupIDs := []string{
		"40000000-0000-0000-0000-000000000001", "40000000-0000-0000-0000-000000000002", "40000000-0000-0000-0000-000000000003",
	}
	for name, run := range map[string]struct {
		statement string
		args      []any
	}{
		"first page": {statementOf(t, "ListReadableSchedulesFirstPage", "account_id", "group_ids", "include_individual", "page_size"),
			[]any{linhID, groupIDs, true, 21}},
		"after a position": {statementOf(t, "ListReadableSchedulesAfter", "account_id", "group_ids", "include_individual", "page_size", "after_created_at", "after_id"),
			[]any{linhID, groupIDs, true, 21, "2026-12-01 20:00:00+00", "50000000-0000-0000-0000-000000000001"}},
	} {
		var plan []string
		err := pgx.BeginFunc(s.ctx, s.conn, func(tx pgx.Tx) error {
			if _, err := tx.Exec(s.ctx, `SET LOCAL enable_seqscan = off`); err != nil {
				return err
			}
			rows, err := tx.Query(s.ctx, `EXPLAIN (COSTS OFF) `+run.statement, run.args...)
			if err != nil {
				return err
			}
			plan, err = pgx.CollectRows(rows, pgx.RowTo[string])
			return err
		})
		if err != nil {
			t.Fatalf("%s: explain: %v", name, err)
		}
		joined := strings.Join(plan, "\n")
		// Each branch must search its index by the key, not scan the whole index
		// and filter: with sequential scans off a full index scan is possible too.
		for index, key := range map[string]string{
			"schedules_creator_created_idx": `creator_id = `,
			"schedules_group_created_idx":   `group_id = `,
		} {
			keyed := regexp.MustCompile(index + ` on schedules \w+\s+Index Cond: \(` + key)
			if !keyed.MatchString(joined) {
				t.Errorf("%s: the plan does not search schedules through %s by %q:\n%s", name, index, strings.TrimSpace(key), joined)
			}
		}
		if strings.Contains(joined, "Seq Scan on schedules") {
			t.Errorf("%s: the plan scans schedules sequentially:\n%s", name, joined)
		}
	}
}
