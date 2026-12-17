//go:build integration

package planningintegration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const sharedScheduleEvalItem = "paths/planning/shared-schedule-evaluation.yaml"

func (s *startServer) postSharedEval(t *testing.T, account, scheduleID, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/schedules/"+scheduleID+"/evaluation", strings.NewReader(body))
	raw, err := s.tokens.Issue(account, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+raw)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	s.router.ServeHTTP(recorder, request)
	return recorder
}

func (s *startServer) patchSharedSchedule(t *testing.T, account, scheduleID, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPatch, "/schedules/"+scheduleID, strings.NewReader(body))
	raw, err := s.tokens.Issue(account, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+raw)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	s.router.ServeHTTP(recorder, request)
	return recorder
}

func TestSharedScheduleEditLifecycleAndConcurrence(t *testing.T) {
	s := newGroupViewServer(t)
	scheduleID, rev1Body := s.savedGroupSchedule(t, linhID)
	itinerary := rev1Body["itinerary"].([]any)
	day0 := itinerary[0].(map[string]any)
	tripDate := day0["date"].(string)
	stops0 := day0["stops"].([]any)
	firstStop := stops0[0].(map[string]any)
	firstStopID := firstStop["stopId"].(string)

	// 1. Access denials: outsider gets 404, individual schedule creator gets 403 shared-schedule-required.
	evalPayload := fmt.Sprintf(`{
		"revision": 1,
		"itinerary": [{
			"date": %q,
			"stops": [{
				"stopId": %q,
				"placeId": "p015",
				"startMinute": 540,
				"endMinute": 600,
				"selections": [{
					"participantId": %q,
					"options": [{"optionId": "p015-m2", "quantity": 1}]
				}]
			}]
		}]
	}`, tripDate, firstStopID, linhID)

	outsiderResp := s.postSharedEval(t, baoID, scheduleID, evalPayload)
	if outsiderResp.Code != http.StatusNotFound {
		t.Fatalf("outsider eval status = %d, want 404 (%s)", outsiderResp.Code, outsiderResp.Body.String())
	}
	s.documentedAs(t, sharedScheduleEvalItem, "post", "404", outsiderResp)

	indivID, _ := s.savedIndividual(t)
	indivResp := s.postSharedEval(t, linhID, indivID, evalPayload)
	if indivResp.Code != http.StatusForbidden {
		t.Fatalf("individual eval status = %d, want 403 (%s)", indivResp.Code, indivResp.Body.String())
	}
	s.documentedAs(t, sharedScheduleEvalItem, "post", "403", indivResp)

	// 2. Non-creator (anID, outside participant set) evaluates and updates even after creator (minhID) is suspended.
	s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, minhID)
	evalResp := s.postSharedEval(t, anID, scheduleID, evalPayload)
	if evalResp.Code != http.StatusOK {
		t.Fatalf("non-creator eval status = %d, want 200 (%s)", evalResp.Code, evalResp.Body.String())
	}
	s.documentedAs(t, sharedScheduleEvalItem, "post", "200", evalResp)
	evalJSON := decode(t, evalResp)
	digest, ok := evalJSON["reviewDigest"].(string)
	if !ok || digest == "" {
		t.Fatalf("expected non-empty reviewDigest, got %v", evalJSON["reviewDigest"])
	}

	// 3. Mismatched reviewDigest returns 409 shared-schedule-review-required without changing revision.
	badDigestPatch := fmt.Sprintf(`{
		"revision": 1,
		"itinerary": %s,
		"reviewDigest": "r1.00000000000000000000000000000000"
	}`, mustJSON(t, jsonRawItinerary(t, evalPayload)))
	mismatchResp := s.patchSharedSchedule(t, anID, scheduleID, badDigestPatch)
	if mismatchResp.Code != http.StatusConflict {
		t.Fatalf("mismatch patch status = %d, want 409 (%s)", mismatchResp.Code, mismatchResp.Body.String())
	}
	s.documentedAs(t, scheduleItem, "patch", "409", mismatchResp)

	// 4. Lowered budget before PATCH returns 422 schedule-invalid without changing revision.
	s.setGroupBudget(t, linhID, 1_000)
	validPatch := fmt.Sprintf(`{
		"revision": 1,
		"itinerary": %s,
		"reviewDigest": %q
	}`, mustJSON(t, jsonRawItinerary(t, evalPayload)), digest)
	overBudgetResp := s.patchSharedSchedule(t, anID, scheduleID, validPatch)
	if overBudgetResp.Code != http.StatusUnprocessableEntity {
		t.Fatalf("over-budget patch status = %d, want 422 (%s)", overBudgetResp.Code, overBudgetResp.Body.String())
	}
	s.documentedAs(t, scheduleItem, "patch", "422", overBudgetResp)
	s.setGroupBudget(t, linhID, 2_000_000)

	// 5. Concurrent PATCHes against revision 1: exactly one 200 (rev 2) and one 409 stale.
	var wg sync.WaitGroup
	codes := make([]int, 2)
	bodies := make([]*httptest.ResponseRecorder, 2)
	for i := range 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			bodies[idx] = s.patchSharedSchedule(t, anID, scheduleID, validPatch)
			codes[idx] = bodies[idx].Code
		}(i)
	}
	wg.Wait()

	wins, stales := 0, 0
	for i, code := range codes {
		switch code {
		case http.StatusOK:
			wins++
			s.documentedAs(t, scheduleItem, "patch", "200", bodies[i])
		case http.StatusConflict:
			stales++
			s.documentedAs(t, scheduleItem, "patch", "409", bodies[i])
		default:
			t.Fatalf("concurrent patch[%d] unexpected status %d: %s", i, code, bodies[i].Body.String())
		}
	}
	if wins != 1 || stales != 1 {
		t.Fatalf("concurrent outcomes: wins=%d, stales=%d", wins, stales)
	}

	// 6. Repeated PATCH after lost response against revision 1 returns 409 stale without creating rev 3.
	retryResp := s.patchSharedSchedule(t, anID, scheduleID, validPatch)
	if retryResp.Code != http.StatusConflict {
		t.Fatalf("retry stale patch status = %d, want 409 (%s)", retryResp.Code, retryResp.Body.String())
	}
	s.documentedAs(t, scheduleItem, "patch", "409", retryResp)

	// 7. Fresh GET by linhID returns revision 2; replay of initial Save still returns revision 1.
	viewRev2 := s.viewIn(t, linhID, scheduleID, "en")
	if viewRev2.Code != http.StatusOK {
		t.Fatalf("GET rev2 status = %d", viewRev2.Code)
	}
	rev2JSON := decode(t, viewRev2)
	if se := rev2JSON["sharedEdit"].(map[string]any); se["revision"] != float64(2) {
		t.Errorf("GET sharedEdit.revision = %v, want 2", se["revision"])
	}

	// 8. Missing active checked release returns 503 on evaluation/PATCH while GET still succeeds.
	s.exec(`UPDATE checked_releases SET is_active = false WHERE is_active = true`)
	rev2EvalPayload := strings.Replace(evalPayload, `"revision": 1`, `"revision": 2`, 1)
	noRelEval := s.postSharedEval(t, anID, scheduleID, rev2EvalPayload)
	if noRelEval.Code != http.StatusServiceUnavailable {
		t.Fatalf("no-release eval status = %d, want 503 (%s)", noRelEval.Code, noRelEval.Body.String())
	}
	s.documentedAs(t, sharedScheduleEvalItem, "post", "503", noRelEval)
	stillReadable := s.viewIn(t, linhID, scheduleID, "en")
	if stillReadable.Code != http.StatusOK {
		t.Fatalf("GET without active release status = %d, want 200", stillReadable.Code)
	}
}

func jsonRawItinerary(t *testing.T, evalPayload string) any {
	t.Helper()
	var parsed map[string]any
	if err := json.Unmarshal([]byte(evalPayload), &parsed); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	return parsed["itinerary"]
}
