//go:build integration

package planningintegration

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func seedSuccessorRevision(t *testing.T, s *startServer, scheduleID, editorID string, revisionNo int, participantEstimate int64, stopID string) {
	t.Helper()
	s.exec(`
		INSERT INTO schedule_revisions
			(schedule_id, revision_no, accepted_by, accepted_at, checked_release_id, origin_place_id,
			 start_date, end_date, day_windows, budget_vnd, warnings, weather_evidence, originating_run_id)
		SELECT schedule_id, $2, $3, accepted_at + interval '1 minute', checked_release_id, origin_place_id,
			   start_date, end_date, day_windows, budget_vnd, warnings, weather_evidence, originating_run_id
		FROM schedule_revisions
		WHERE schedule_id = $1 AND revision_no = 1
	`, scheduleID, revisionNo, editorID)
	s.exec(`
		INSERT INTO schedule_participants (schedule_id, revision_no, account_id, personal_cap_vnd, estimated_spend_vnd)
		SELECT schedule_id, $2, account_id, personal_cap_vnd, $3
		FROM schedule_participants
		WHERE schedule_id = $1 AND revision_no = 1
	`, scheduleID, revisionNo, participantEstimate)
	s.exec(`
		INSERT INTO schedule_stops (schedule_id, revision_no, stop_id, day_date, position, starts_at, ends_at, checked_release_id, place_id)
		SELECT schedule_id, $2, $3, day_date, position, starts_at, ends_at, checked_release_id, place_id
		FROM schedule_stops
		WHERE schedule_id = $1 AND revision_no = 1
	`, scheduleID, revisionNo, stopID)
	s.exec(`
		INSERT INTO schedule_stop_options (schedule_id, revision_no, stop_id, account_id, option_id, checked_release_id, place_id, quantity)
		SELECT schedule_id, $2, $3, account_id, option_id, checked_release_id, place_id, quantity
		FROM schedule_stop_options
		WHERE schedule_id = $1 AND revision_no = 1
	`, scheduleID, revisionNo, stopID)
	s.exec(`UPDATE schedules SET current_revision_no = $2, updated_at = updated_at + interval '1 minute' WHERE id = $1`, scheduleID, revisionNo)
}

func TestPlanningSchedulesAdapterPinsRevisionsAndSaveReplay(t *testing.T) {
	s := newGroupViewServer(t)
	scheduleID, _ := s.savedGroupSchedule(t, linhID)
	const rev2StopID = "11111111-2222-4333-8444-555555555555"
	seedSuccessorRevision(t, s, scheduleID, anID, 2, 1_250_000, rev2StopID)

	store := postgres.PlanningSchedules{Pool: s.pool}
	ctx := context.Background()

	current, err := store.ReadSchedule(ctx, scheduleID)
	if err != nil {
		t.Fatalf("ReadSchedule: %v", err)
	}
	if current.RevisionNo != 2 {
		t.Errorf("current.RevisionNo = %d, want 2", current.RevisionNo)
	}
	if len(current.Participants) != 1 || current.Participants[0].EstimateVnd != 1_250_000 {
		t.Errorf("current.Participants = %+v, want estimate 1250000", current.Participants)
	}
	if len(current.Stops) != 1 || current.Stops[0].StopID != rev2StopID {
		t.Errorf("current.Stops = %+v, want stop %s", current.Stops, rev2StopID)
	}

	rev1, err := store.ReadScheduleRevision(ctx, scheduleID, 1)
	if err != nil {
		t.Fatalf("ReadScheduleRevision(1): %v", err)
	}
	if rev1.RevisionNo != 1 {
		t.Errorf("rev1.RevisionNo = %d, want 1", rev1.RevisionNo)
	}
	if len(rev1.Participants) != 1 || rev1.Participants[0].EstimateVnd != 900_000 {
		t.Errorf("rev1.Participants = %+v, want estimate 900000", rev1.Participants)
	}
	if len(rev1.Stops) != 1 || rev1.Stops[0].StopID == rev2StopID {
		t.Errorf("rev1.Stops = %+v, want original revision 1 stop", rev1.Stops)
	}

	mapping, found, err := store.FindSaveRequest(ctx, minhID, groupViewKey)
	if err != nil || !found {
		t.Fatalf("FindSaveRequest = (%+v, %v, %v), want found", mapping, found, err)
	}
	if mapping.RevisionNo != 1 {
		t.Errorf("mapping.RevisionNo = %d, want 1", mapping.RevisionNo)
	}

	rows, err := store.ListSchedules(ctx, planning.ScheduleListRequest{
		AccountID: anID, GroupIDs: []string{groupID}, Limit: 10,
	})
	if err != nil {
		t.Fatalf("ListSchedules: %v", err)
	}
	if len(rows) != 1 || len(rows[0].Participants) != 1 || rows[0].Participants[0].EstimateVnd != 1_250_000 {
		t.Errorf("ListSchedules rows = %+v, want 1 row with rev 2 estimate 1250000", rows)
	}
}

func TestViewAndReplayAgainstSuccessorRevisionInPostgres(t *testing.T) {
	s := newGroupViewServer(t)
	session := s.groupDraft(t, minhID, []string{linhID}, "p015", optionP015D3)
	review := s.reviewAs(t, minhID, session)
	if !review.saveable {
		t.Fatal("draft is not saveable")
	}
	createResp := s.save(t, minhID, groupViewKey, review.body(), "Accept-Language: en")
	if createResp.Code != http.StatusCreated {
		t.Fatalf("save = %d %s", createResp.Code, createResp.Body.String())
	}
	savedBody := decode(t, createResp)
	scheduleID := savedBody["scheduleId"].(string)

	const rev2StopID = "22222222-3333-4444-8555-666666666666"
	seedSuccessorRevision(t, s, scheduleID, anID, 2, 1_250_000, rev2StopID)

	// GET returns current revision 2 with sharedEdit.
	getResp := s.send(t, http.MethodGet, "/schedules/"+scheduleID, anID)
	s.documentedAs(t, scheduleItem, "get", "200", getResp)
	getBody := decode(t, getResp)
	se, _ := getBody["sharedEdit"].(map[string]any)
	if se["revision"] != float64(2) || se["state"] != "editable" {
		t.Errorf("GET sharedEdit = %v, want {revision:2 state:editable}", getBody["sharedEdit"])
	}
	if getBody["totalVnd"] != float64(1_250_000) {
		t.Errorf("GET totalVnd = %v, want 1250000", getBody["totalVnd"])
	}

	// Initial Save replay returns mapped revision 1, not revision 2.
	replayResp := s.save(t, minhID, groupViewKey, review.body(), "Accept-Language: en")
	if replayResp.Code != http.StatusOK {
		t.Fatalf("replay = %d %s", replayResp.Code, replayResp.Body.String())
	}
	replayBody := decode(t, replayResp)
	rse, _ := replayBody["sharedEdit"].(map[string]any)
	if rse["revision"] != float64(1) {
		t.Errorf("replay sharedEdit.revision = %v, want 1", replayBody["sharedEdit"])
	}
	if replayBody["totalVnd"] != float64(900_000) {
		t.Errorf("replay totalVnd = %v, want 900000", replayBody["totalVnd"])
	}

	// Digest mismatch with same key returns 409 idempotency-key-reused.
	badBody := strings.Replace(review.body(), review.digest, "e1.wrongdigest", 1)
	reusedResp := s.save(t, minhID, groupViewKey, badBody, "Accept-Language: en")
	if reusedResp.Code != http.StatusConflict || problemType(t, reusedResp) != reusedKeyReason {
		t.Errorf("reused key = %d %s, want 409 %s", reusedResp.Code, reusedResp.Body.String(), reusedKeyReason)
	}

	// Lower group budget and set personal cap; verify current budgetStatus and cap confidentiality.
	s.setGroupBudget(t, linhID, 1_000_000)
	s.setMyCap(t, linhID, 1_000_000)
	budgetResp := s.send(t, http.MethodGet, "/schedules/"+scheduleID, anID)
	s.documentedAs(t, scheduleItem, "get", "200", budgetResp)
	if status := statusOf(t, decode(t, budgetResp)); status["state"] != "overBudget" {
		t.Errorf("budgetStatus.state = %v, want overBudget", status["state"])
	}
	if strings.Contains(budgetResp.Body.String(), "personalCapVnd") {
		t.Errorf("response leaked personalCapVnd: %s", budgetResp.Body.String())
	}

	// List endpoint projects revision 2 overBudget status.
	listResp := s.send(t, http.MethodGet, "/schedules", anID)
	if listResp.Code != http.StatusOK {
		t.Fatalf("GET /schedules = %d %s", listResp.Code, listResp.Body.String())
	}
	listBody := decode(t, listResp)
	items, _ := listBody["items"].([]any)
	if len(items) != 1 || statusOf(t, items[0].(map[string]any))["state"] != "overBudget" {
		t.Errorf("list items = %v, want 1 overBudget item", listBody["items"])
	}

	// Deactivate checked releases; GET still succeeds.
	s.exec(`UPDATE checked_releases SET is_active = false`)
	noRelResp := s.send(t, http.MethodGet, "/schedules/"+scheduleID, anID)
	s.documentedAs(t, scheduleItem, "get", "200", noRelResp)

	// Case-equivalent 404 for non-member vs unknown schedule, and 403 for suspended member.
	outsiderResp := s.send(t, http.MethodGet, "/schedules/"+scheduleID, baoViewID)
	unknownResp := s.send(t, http.MethodGet, "/schedules/"+unknownScheduleID, baoViewID)
	if outsiderResp.Code != http.StatusNotFound || outsiderResp.Body.String() != unknownResp.Body.String() {
		t.Errorf("outsider vs unknown 404 mismatch: %s vs %s", outsiderResp.Body.String(), unknownResp.Body.String())
	}
	s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, anID)
	if suspResp := s.send(t, http.MethodGet, "/schedules/"+scheduleID, anID); suspResp.Code != http.StatusForbidden {
		t.Errorf("suspended status = %d, want 403", suspResp.Code)
	}
}

func TestConcurrentReadsPinRevisionDuringAdvance(t *testing.T) {
	s := newGroupViewServer(t)
	scheduleID, _ := s.savedGroupSchedule(t, linhID)
	const rev2StopID = "33333333-4444-4555-8666-777777777777"

	// Insert revision 2 rows without advancing current_revision_no yet.
	s.exec(`
		INSERT INTO schedule_revisions
			(schedule_id, revision_no, accepted_by, accepted_at, checked_release_id, origin_place_id,
			 start_date, end_date, day_windows, budget_vnd, warnings, weather_evidence, originating_run_id)
		SELECT schedule_id, 2, $2, accepted_at + interval '1 minute', checked_release_id, origin_place_id,
			   start_date, end_date, day_windows, budget_vnd, warnings, weather_evidence, originating_run_id
		FROM schedule_revisions WHERE schedule_id = $1 AND revision_no = 1
	`, scheduleID, anID)
	s.exec(`
		INSERT INTO schedule_participants (schedule_id, revision_no, account_id, personal_cap_vnd, estimated_spend_vnd)
		SELECT schedule_id, 2, account_id, personal_cap_vnd, 1250000
		FROM schedule_participants WHERE schedule_id = $1 AND revision_no = 1
	`, scheduleID)
	s.exec(`
		INSERT INTO schedule_stops (schedule_id, revision_no, stop_id, day_date, position, starts_at, ends_at, checked_release_id, place_id)
		SELECT schedule_id, 2, $2, day_date, position, starts_at, ends_at, checked_release_id, place_id
		FROM schedule_stops WHERE schedule_id = $1 AND revision_no = 1
	`, scheduleID, rev2StopID)
	s.exec(`
		INSERT INTO schedule_stop_options (schedule_id, revision_no, stop_id, account_id, option_id, checked_release_id, place_id, quantity)
		SELECT schedule_id, 2, $2, account_id, option_id, checked_release_id, place_id, quantity
		FROM schedule_stop_options WHERE schedule_id = $1 AND revision_no = 1
	`, scheduleID, rev2StopID)

	store := postgres.PlanningSchedules{Pool: s.pool}
	ctx := context.Background()
	var wg sync.WaitGroup
	errs := make(chan string, 32)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 5 {
				got, err := store.ReadSchedule(ctx, scheduleID)
				if err != nil {
					errs <- err.Error()
					return
				}
				if got.RevisionNo == 1 && (got.Participants[0].EstimateVnd != 900_000 || got.Stops[0].StopID == rev2StopID) {
					errs <- "mixed revision 1 read"
					return
				}
				if got.RevisionNo == 2 && (got.Participants[0].EstimateVnd != 1_250_000 || got.Stops[0].StopID != rev2StopID) {
					errs <- "mixed revision 2 read"
					return
				}
			}
		}()
	}
	s.exec(`UPDATE schedules SET current_revision_no = 2 WHERE id = $1`, scheduleID)
	wg.Wait()
	close(errs)
	for msg := range errs {
		t.Fatal(msg)
	}
}
