package planningapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const (
	stopOneID = "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24"
	stopTwoID = "7c9e1a3b-5d7f-4b9c-8e2a-4f6b8d0c2e35"
	savedID   = "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e"
)

// readerCall is one call of the session operations.
type readerCall struct {
	operation string
	actor     planning.Actor
	id        string
	language  planning.Language
	query     planning.ListQuery
	edit      *planning.DraftEditRequest
	change    *planning.InputsChange
}

// fakeReader answers the session operations with a canned result and records
// every call.
type fakeReader struct {
	calls      []readerCall
	page       planning.SessionPage
	session    planning.Session
	evaluation planning.SessionEvaluation
	err        error
}

func (f *fakeReader) List(_ context.Context, actor planning.Actor, query planning.ListQuery) (planning.SessionPage, error) {
	f.calls = append(f.calls, readerCall{operation: "list", actor: actor, query: query})
	return f.page, f.err
}

func (f *fakeReader) Get(_ context.Context, actor planning.Actor, id string, language planning.Language) (planning.Session, error) {
	f.calls = append(f.calls, readerCall{operation: "get", actor: actor, id: id, language: language})
	return f.session, f.err
}

func (f *fakeReader) Evaluate(_ context.Context, actor planning.Actor, id string, language planning.Language) (planning.SessionEvaluation, error) {
	f.calls = append(f.calls, readerCall{operation: "evaluate", actor: actor, id: id, language: language})
	return f.evaluation, f.err
}

func (f *fakeReader) Cancel(_ context.Context, actor planning.Actor, id string, language planning.Language) (planning.Session, error) {
	f.calls = append(f.calls, readerCall{operation: "cancel", actor: actor, id: id, language: language})
	return f.session, f.err
}

func (f *fakeReader) ReplaceDraft(_ context.Context, actor planning.Actor, id string, request planning.DraftEditRequest) (planning.Session, error) {
	f.calls = append(f.calls, readerCall{operation: "replaceDraft", actor: actor, id: id, language: request.Language, edit: &request})
	if f.err == nil && len(request.Issues) > 0 {
		return planning.Session{}, &planning.InvalidInputError{Issues: request.Issues}
	}
	return f.session, f.err
}

func (f *fakeReader) ChangeInputs(_ context.Context, actor planning.Actor, id string, change planning.InputsChange) (planning.Session, error) {
	f.calls = append(f.calls, readerCall{operation: "changeInputs", actor: actor, id: id, language: change.Language, change: &change})
	if f.err == nil && len(change.Issues) > 0 {
		return planning.Session{}, &planning.InvalidInputError{Issues: change.Issues}
	}
	return f.session, f.err
}

// readRig is a router over the session routes and a recording reader.
type readRig struct {
	router *gin.Engine
	tokens accounts.AccessTokens
	reader *fakeReader
}

func newReadRig(authority accounts.Authority) *readRig {
	gin.SetMode(gin.TestMode)
	r := &readRig{tokens: accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32)), reader: &fakeReader{session: fixtureSession()}}
	r.router = httpapi.NewRouter("")
	RegisterRoutes(r.router, Services{
		Authorization: accounts.Authorization{Tokens: r.tokens, Store: authorityStub{authority}},
		Sessions:      r.reader,
	})
	return r
}

// send sends the request as the account, or signed out when it is empty.
func (r *readRig) send(t *testing.T, method, target, account string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, target, nil)
	if account != "" {
		raw, err := r.tokens.Issue(account, 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+raw)
	}
	for _, header := range headers {
		name, value, _ := strings.Cut(header, ": ")
		request.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	r.router.ServeHTTP(response, request)
	return response
}

var linhActor = planning.Actor{AccountID: linhID, Role: "member", Status: "active"}

func fixtureSession() planning.Session {
	budget, price, relation := int64(1_000_000), planning.Vnd(5000), "addOn"
	cathedral, plaza := "Saigon Notre-Dame Cathedral Basilica", "Nguyen Hue Walking Street"
	evaluated := time.Date(2026, time.December, 7, 3, 0, 0, 0, time.UTC)
	return planning.Session{
		ID: sessionID, Mode: planning.ManualMode, State: planning.StateOpen,
		CreatedAt: time.Date(2026, time.December, 7, 2, 55, 0, 0, time.UTC), UpdatedAt: evaluated,
		InputRevision: 2, DraftRevision: 5,
		Itinerary: []planning.ItineraryDayView{{Date: planning.NewLocalDate(2026, time.December, 12), Stops: []planning.StopView{
			{
				ID: stopOneID, Place: planning.PlaceView{ID: "p015", NameVI: "Nhà thờ Đức Bà Sài Gòn", NameEN: &cathedral, Outdoor: true, Available: true},
				StartMinute: 540, EndMinute: 630,
				Selections: []planning.SelectionView{{ParticipantID: linhID, Options: []planning.SelectedOptionView{
					{ID: "p015-m2", Name: "Gửi xe máy", PriceVnd: &price, VisitChargeRelation: &relation, Available: true},
					{ID: "p002-m2", Name: "Vé giảm 50%"},
				}}},
			},
			{ID: stopTwoID, Place: planning.PlaceView{ID: "p900", NameVI: "Nơi cũ"}, StartMinute: 660, EndMinute: 720},
		}}},
		Scope: planning.IndividualTrip,
		Days:  []planning.TripDay{{Date: planning.NewLocalDate(2026, time.December, 12), OpensAtMinute: 480, ClosesAtMinute: 1260}},
		StartingPlace: planning.PlaceView{
			ID: "p017", NameVI: "Phố đi bộ Nguyễn Huệ", NameEN: &plaza, Outdoor: true, Available: true,
		},
		IndividualBudgetVnd: &budget,
		Participants:        []planning.SessionParticipant{{ID: linhID, DisplayName: "Linh", IsCreator: true}},
		EvaluationStatus:    planning.EvaluationAvailable,
		Evaluation: &planning.EvaluationResult{
			EvaluatedAt: evaluated, ReleaseVersion: "hcm-r1", Saveable: true, EstimateDigest: "e1.abc",
			Budget: &planning.Budget{Kind: planning.IndividualBudget, AmountVnd: 1_000_000},
		},
	}
}

func jsonOf(t *testing.T, response *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", response.Body.String(), err)
	}
	return body
}

// requireOK checks a 200 JSON response with Cache-Control: no-store.
func requireOK(t *testing.T, response *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	return jsonOf(t, response)
}

var sessionRoutes = map[string][2]string{
	"list":     {http.MethodGet, "/planning-sessions"},
	"get":      {http.MethodGet, "/planning-sessions/" + sessionID},
	"evaluate": {http.MethodGet, "/planning-sessions/" + sessionID + "/evaluation"},
	"cancel":   {http.MethodPost, "/planning-sessions/" + sessionID + "/cancellation"},
}

// FEAT-004-T04.7-AC-02, AC-06: a session read returns the stored draft with
// the facts of each place and option, and an option the release no longer
// contains has no price and no relation.
func TestGetReturnsTheSessionWithItsDraft(t *testing.T) {
	r := newReadRig(member("active", "member"))

	body := requireOK(t, r.send(t, http.MethodGet, "/planning-sessions/"+sessionID, linhID, "Accept-Language: en"))

	for key, want := range map[string]any{
		"sessionId": sessionID, "mode": "manual", "state": "open", "scheduleId": nil,
		"createdAt": "2026-12-07T02:55:00Z", "updatedAt": "2026-12-07T03:00:00Z", "inputRevision": float64(2),
		"participantChoices": nil, "evaluationStatus": "available",
	} {
		if !reflect.DeepEqual(body[key], want) {
			t.Errorf("%s = %#v, want %#v", key, body[key], want)
		}
	}
	wantDraft := map[string]any{"draftRevision": float64(5), "itinerary": []any{map[string]any{"date": "2026-12-12", "stops": []any{
		map[string]any{
			"stopId": stopOneID, "startMinute": float64(540), "endMinute": float64(630),
			"place": map[string]any{"placeId": "p015", "nameVi": "Nhà thờ Đức Bà Sài Gòn", "nameEn": "Saigon Notre-Dame Cathedral Basilica", "indoorOutdoor": "outdoor", "available": true},
			"selections": []any{map[string]any{"participantId": linhID, "options": []any{
				map[string]any{"optionId": "p015-m2", "name": "Gửi xe máy", "priceVnd": float64(5000), "visitChargeRelation": "addOn", "available": true},
				map[string]any{"optionId": "p002-m2", "name": "Vé giảm 50%", "priceVnd": nil, "visitChargeRelation": nil, "available": false},
			}}},
		},
		map[string]any{
			"stopId": stopTwoID, "startMinute": float64(660), "endMinute": float64(720),
			"place":      map[string]any{"placeId": "p900", "nameVi": "Nơi cũ", "nameEn": nil, "indoorOutdoor": "indoor", "available": false},
			"selections": []any{},
		},
	}}}}
	if !reflect.DeepEqual(body["draft"], wantDraft) {
		t.Errorf("draft = %#v\nwant %#v", body["draft"], wantDraft)
	}
	evaluation, _ := body["evaluation"].(map[string]any)
	if evaluation["inputRevision"] != float64(2) || evaluation["draftRevision"] != float64(5) {
		t.Errorf("evaluation = %#v, want the session's revisions", evaluation)
	}
	if want := []readerCall{{operation: "get", actor: linhActor, id: sessionID, language: planning.English}}; !reflect.DeepEqual(r.reader.calls, want) {
		t.Errorf("calls = %+v, want %+v", r.reader.calls, want)
	}
}

// FEAT-004-T04.7-AC-04, AC-05: a closed or unavailable session is returned
// with no evaluation and the status that says why.
func TestGetReturnsAClosedAndAnUnavailableSession(t *testing.T) {
	for name, tc := range map[string]struct {
		mutate     func(*planning.Session)
		state      string
		status     string
		scheduleID any
	}{
		"cancelled": {func(s *planning.Session) {
			s.State, s.EvaluationStatus, s.Evaluation = planning.StateCancelled, planning.EvaluationClosed, nil
		}, "cancelled", "closed", nil},
		"saved": {func(s *planning.Session) {
			id := savedID
			s.State, s.ScheduleID, s.EvaluationStatus, s.Evaluation = planning.StateSaved, &id, planning.EvaluationClosed, nil
		}, "saved", "closed", savedID},
		"unavailable": {func(s *planning.Session) { s.EvaluationStatus, s.Evaluation = planning.EvaluationUnavailable, nil }, "open", "unavailable", nil},
	} {
		t.Run(name, func(t *testing.T) {
			r := newReadRig(member("active", "member"))
			tc.mutate(&r.reader.session)

			body := requireOK(t, r.send(t, http.MethodGet, "/planning-sessions/"+sessionID, linhID))

			if body["state"] != tc.state || body["evaluationStatus"] != tc.status || body["evaluation"] != nil || !reflect.DeepEqual(body["scheduleId"], tc.scheduleID) {
				t.Errorf("state %v, status %v, evaluation %v, scheduleId %v", body["state"], body["evaluationStatus"], body["evaluation"], body["scheduleId"])
			}
		})
	}
}

// A group session names its group and the members it can select from, and no
// field carries a cap or an email address.
func TestGetReturnsTheGroupAndItsMemberChoices(t *testing.T) {
	r := newReadRig(member("active", "member"))
	r.reader.session.Scope, r.reader.session.IndividualBudgetVnd = planning.GroupTrip, nil
	r.reader.session.Group = &planning.StartedGroup{ID: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", Name: "Saigon Weekend"}
	r.reader.session.Choices = &planning.GroupChoices{
		Eligible:    []planning.GroupChoice{{AccountID: linhID, DisplayName: "Linh", IsOrganizer: true}},
		Unavailable: []planning.GroupChoice{{AccountID: "c7e9a1b3-5d7f-4a2c-9e4b-6f8a0c2e4d57", DisplayName: "An"}},
	}

	body := requireOK(t, r.send(t, http.MethodGet, "/planning-sessions/"+sessionID, linhID))

	inputs, _ := body["inputs"].(map[string]any)
	if want := map[string]any{"groupId": "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", "name": "Saigon Weekend"}; !reflect.DeepEqual(inputs["group"], want) || inputs["scope"] != "group" || inputs["individualBudgetVnd"] != nil {
		t.Errorf("inputs = %#v", inputs)
	}
	want := map[string]any{
		"eligibleMembers":    []any{map[string]any{"memberId": linhID, "displayName": "Linh", "isOrganizer": true}},
		"unavailableMembers": []any{map[string]any{"memberId": "c7e9a1b3-5d7f-4a2c-9e4b-6f8a0c2e4d57", "displayName": "An"}},
	}
	if !reflect.DeepEqual(body["participantChoices"], want) {
		t.Errorf("participantChoices = %#v, want %#v", body["participantChoices"], want)
	}
}

// FEAT-004-T04.7-AC-02: the evaluation carries the session's revisions.
func TestEvaluationReturnsTheEvaluationWithTheSessionsRevisions(t *testing.T) {
	r := newReadRig(member("active", "member"))
	r.reader.evaluation = planning.SessionEvaluation{
		InputRevision: 2, DraftRevision: 5,
		Result: planning.EvaluationResult{
			EvaluatedAt: time.Date(2026, time.December, 7, 3, 0, 0, 0, time.UTC), ReleaseVersion: "hcm-r1", Saveable: true, EstimateDigest: "e1.abc",
			Budget: &planning.Budget{Kind: planning.GroupBudget, AmountVnd: 2_500_000},
		},
	}

	body := requireOK(t, r.send(t, http.MethodGet, "/planning-sessions/"+sessionID+"/evaluation", linhID, "Accept-Language: fr, en;q=0.5"))

	if body["inputRevision"] != float64(2) || body["draftRevision"] != float64(5) || body["estimateDigest"] != "e1.abc" || body["saveable"] != true {
		t.Errorf("evaluation = %#v", body)
	}
	if want := map[string]any{"kind": "group", "amountVnd": float64(2_500_000)}; !reflect.DeepEqual(body["budget"], want) {
		t.Errorf("budget = %#v, want %#v", body["budget"], want)
	}
	if want := []readerCall{{operation: "evaluate", actor: linhActor, id: sessionID, language: planning.English}}; !reflect.DeepEqual(r.reader.calls, want) {
		t.Errorf("calls = %+v, want %+v", r.reader.calls, want)
	}
}

// FEAT-004-T04.7-AC-04: a cancellation returns the closed session.
func TestCancellationReturnsTheCancelledSession(t *testing.T) {
	r := newReadRig(member("active", "member"))
	r.reader.session.State, r.reader.session.EvaluationStatus, r.reader.session.Evaluation = planning.StateCancelled, planning.EvaluationClosed, nil

	body := requireOK(t, r.send(t, http.MethodPost, "/planning-sessions/"+sessionID+"/cancellation", linhID))

	if body["state"] != "cancelled" || body["evaluationStatus"] != "closed" || body["evaluation"] != nil || body["sessionId"] != sessionID {
		t.Errorf("session = %#v", body)
	}
	if want := []readerCall{{operation: "cancel", actor: linhActor, id: sessionID, language: planning.Vietnamese}}; !reflect.DeepEqual(r.reader.calls, want) {
		t.Errorf("calls = %+v, want %+v", r.reader.calls, want)
	}
}

// FEAT-004-T04.7-AC-03, AC-04, AC-05: each refusal of the session operations
// is its documented problem, with Cache-Control: no-store.
func TestSessionOperationsAnswerRefusalsWithTheirProblems(t *testing.T) {
	cancelled, saved := planning.StateCancelled, planning.StateSaved
	schedule := savedID
	for name, tc := range map[string]struct {
		err    error
		status int
		kind   string
		extra  map[string]any
	}{
		"not found":  {planning.ErrSessionNotFound, http.StatusNotFound, "planning-session-not-found", nil},
		"cancelled":  {&planning.SessionClosedError{State: cancelled}, http.StatusConflict, "planning-session-closed", map[string]any{"state": "cancelled", "scheduleId": nil}},
		"saved":      {&planning.SessionClosedError{State: saved, ScheduleID: &schedule}, http.StatusConflict, "planning-session-closed", map[string]any{"state": "saved", "scheduleId": savedID}},
		"no release": {planning.ErrReleaseUnavailable, http.StatusServiceUnavailable, "places-unavailable", nil},
		"denied":     {planning.ErrAccessDenied, http.StatusForbidden, "access-denied", nil},
		"failure":    {errors.New("database is down"), http.StatusInternalServerError, "internal-error", nil},
	} {
		for operation, route := range sessionRoutes {
			if operation == "list" {
				continue
			}
			t.Run(name+"/"+operation, func(t *testing.T) {
				r := newReadRig(member("active", "member"))
				r.reader.err = tc.err

				response := r.send(t, route[0], route[1], linhID)

				p := requireProblem(t, response, tc.status)
				if p.Type != tc.kind {
					t.Fatalf("type = %q, want %q", p.Type, tc.kind)
				}
				body := jsonOf(t, response)
				for key, want := range tc.extra {
					if !reflect.DeepEqual(body[key], want) {
						t.Errorf("%s = %#v, want %#v", key, body[key], want)
					}
				}
				if strings.Contains(response.Body.String(), "database is down") {
					t.Errorf("the failure leaked: %s", response.Body.String())
				}
			})
		}
	}
}

// FEAT-004-T04.7-AC-03: every answer for an unknown session is the same
// fixed body, whatever the operation.
func TestNotFoundBodyIsTheSameForEveryOperation(t *testing.T) {
	var bodies []string
	for operation, route := range sessionRoutes {
		if operation == "list" {
			continue
		}
		r := newReadRig(member("active", "member"))
		r.reader.err = planning.ErrSessionNotFound
		response := r.send(t, route[0], route[1], linhID)
		requireProblem(t, response, http.StatusNotFound)
		bodies = append(bodies, response.Body.String())
	}
	for _, body := range bodies[1:] {
		if body != bodies[0] {
			t.Fatalf("bodies differ:\n%s\n%s", bodies[0], body)
		}
	}
}

// FEAT-004-T04.7-AC-03: a signed-out request is unauthorized and an account
// that is not an active member is denied, before any session lookup.
func TestSessionOperationsDenyBeforeAnyLookup(t *testing.T) {
	for operation, route := range sessionRoutes {
		t.Run(operation+"/signed out", func(t *testing.T) {
			r := newReadRig(member("active", "member"))
			response := r.send(t, route[0], route[1], "")
			if p := requireProblem(t, response, http.StatusUnauthorized); p.Type != "invalid-access-token" {
				t.Fatalf("type = %q", p.Type)
			}
			if len(r.reader.calls) != 0 {
				t.Fatalf("calls = %+v, want none", r.reader.calls)
			}
		})
		for who, authority := range map[string]accounts.Authority{
			"administrator": member("active", "admin"), "business": member("active", "business"), "suspended": member("suspended", "member"),
		} {
			t.Run(operation+"/"+who, func(t *testing.T) {
				r := newReadRig(authority)
				response := r.send(t, route[0], route[1], linhID)
				if p := requireProblem(t, response, http.StatusForbidden); p.Type != "access-denied" {
					t.Fatalf("type = %q", p.Type)
				}
				if len(r.reader.calls) != 0 {
					t.Fatalf("calls = %+v, want none", r.reader.calls)
				}
			})
		}
	}
}

// FEAT-004-T04.7-AC-01: the list returns each session's summary and the
// cursor of the next page, or null on the last page.
func TestListReturnsAPageOfSummaries(t *testing.T) {
	r := newReadRig(member("active", "member"))
	cursor := planning.EncodeListCursor(planning.ListPosition{UpdatedAt: time.Date(2026, time.December, 7, 3, 0, 0, 123456000, time.UTC), ID: sessionID})
	r.reader.page = planning.SessionPage{
		Items: []planning.SessionSummary{
			{
				ID: sessionID, Mode: planning.ManualMode, Scope: planning.GroupTrip, Group: &planning.StartedGroup{ID: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", Name: "Saigon Weekend"},
				StartDate: planning.NewLocalDate(2026, time.December, 12), EndDate: planning.NewLocalDate(2026, time.December, 13),
				UpdatedAt: time.Date(2026, time.December, 7, 3, 0, 0, 0, time.UTC),
			},
			{
				ID: savedID, Mode: planning.ManualMode, Scope: planning.IndividualTrip,
				StartDate: planning.NewLocalDate(2026, time.December, 14), EndDate: planning.NewLocalDate(2026, time.December, 14),
				UpdatedAt: time.Date(2026, time.December, 6, 3, 0, 0, 0, time.UTC),
			},
		},
		NextCursor: cursor,
	}

	body := requireOK(t, r.send(t, http.MethodGet, "/planning-sessions?limit=2", linhID))

	want := []any{
		map[string]any{
			"sessionId": sessionID, "mode": "manual", "scope": "group", "startDate": "2026-12-12", "endDate": "2026-12-13", "updatedAt": "2026-12-07T03:00:00Z",
			"group": map[string]any{"groupId": "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", "name": "Saigon Weekend"},
		},
		map[string]any{
			"sessionId": savedID, "mode": "manual", "scope": "individual", "startDate": "2026-12-14", "endDate": "2026-12-14", "updatedAt": "2026-12-06T03:00:00Z", "group": nil,
		},
	}
	if !reflect.DeepEqual(body["items"], want) || body["nextCursor"] != cursor {
		t.Errorf("body = %#v, want items %#v and cursor %q", body, want, cursor)
	}
	if len(r.reader.calls) != 1 || r.reader.calls[0].query.Limit != 2 || r.reader.calls[0].query.After != nil {
		t.Errorf("calls = %+v, want one list of limit 2 from the start", r.reader.calls)
	}

	r.reader.page = planning.SessionPage{}
	body = requireOK(t, r.send(t, http.MethodGet, "/planning-sessions", linhID))
	if !reflect.DeepEqual(body["items"], []any{}) || body["nextCursor"] != nil {
		t.Errorf("empty page = %#v, want an empty list and a null cursor", body)
	}
	if last := r.reader.calls[len(r.reader.calls)-1]; last.query.Limit != 20 {
		t.Errorf("default limit = %d, want 20", last.query.Limit)
	}
}

// FEAT-004-T04.7-AC-01: a cursor from the previous page is decoded and passed
// on as a position.
func TestListPassesTheCursorPositionOn(t *testing.T) {
	r := newReadRig(member("active", "member"))
	position := planning.ListPosition{UpdatedAt: time.Date(2026, time.December, 7, 3, 0, 0, 123456000, time.UTC), ID: sessionID}

	requireOK(t, r.send(t, http.MethodGet, "/planning-sessions?limit=1&cursor="+url.QueryEscape(planning.EncodeListCursor(position)), linhID))

	if len(r.reader.calls) != 1 || r.reader.calls[0].query.After == nil || *r.reader.calls[0].query.After != position || r.reader.calls[0].query.Limit != 1 {
		t.Errorf("calls = %+v, want a list of limit 1 after %+v", r.reader.calls, position)
	}
}

// FEAT-004-T04.7-AC-01: every rejected list parameter is named with its
// reason, and nothing is read.
func TestListRejectsInvalidParameters(t *testing.T) {
	valid := planning.EncodeListCursor(planning.ListPosition{UpdatedAt: time.Date(2026, time.December, 7, 3, 0, 0, 0, time.UTC), ID: sessionID})
	for name, tc := range map[string]struct {
		query string
		want  map[string]string
	}{
		"limit zero":         {"limit=0", map[string]string{"limit": "outOfRange"}},
		"limit above range":  {"limit=51", map[string]string{"limit": "outOfRange"}},
		"limit negative":     {"limit=-1", map[string]string{"limit": "outOfRange"}},
		"limit not a number": {"limit=abc", map[string]string{"limit": "invalidFormat"}},
		"limit empty":        {"limit=", map[string]string{"limit": "invalidFormat"}},
		"limit repeated":     {"limit=1&limit=2", map[string]string{"limit": "repeated"}},
		"cursor malformed":   {"cursor=%2A%2A%2A", map[string]string{"cursor": "invalidFormat"}},
		"cursor empty":       {"cursor=", map[string]string{"cursor": "invalidFormat"}},
		"cursor repeated":    {"cursor=" + valid + "&cursor=" + valid, map[string]string{"cursor": "repeated"}},
		"cursor too long":    {"cursor=" + strings.Repeat("A", 513), map[string]string{"cursor": "outOfRange"}},
		"unknown parameter":  {"state=cancelled", map[string]string{"state": "unknownParameter"}},
		"several at once":    {"limit=0&cursor=%2A&foo=1", map[string]string{"limit": "outOfRange", "cursor": "invalidFormat", "foo": "unknownParameter"}},
		"bad encoding":       {"limit=%zz", map[string]string{"limit": "invalidFormat"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newReadRig(member("active", "member"))

			response := r.send(t, http.MethodGet, "/planning-sessions?"+tc.query, linhID)

			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body %s", response.Code, response.Body.String())
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
			if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/problem+json") {
				t.Errorf("Content-Type = %q", got)
			}
			var body struct {
				Type              string `json:"type"`
				Title             string `json:"title"`
				Status            int    `json:"status"`
				Detail            string `json:"detail"`
				InvalidParameters []struct {
					Name, Code, Message string
				} `json:"invalidParameters"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Type != "urn:tripmind:problem:invalid-planning-query" || body.Status != 400 || body.Title == "" || body.Detail == "" {
				t.Errorf("problem = %+v", body)
			}
			got := map[string]string{}
			for _, parameter := range body.InvalidParameters {
				if parameter.Message == "" {
					t.Errorf("parameter %s has no message", parameter.Name)
				}
				got[parameter.Name] = parameter.Code
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("invalid parameters = %v, want %v", got, tc.want)
			}
			if len(r.reader.calls) != 0 {
				t.Errorf("calls = %+v, want none", r.reader.calls)
			}
		})
	}
}

// The limit bounds are accepted.
func TestListAcceptsTheLimitBounds(t *testing.T) {
	for limit, want := range map[string]int{"1": 1, "50": 50, "007": 7} {
		r := newReadRig(member("active", "member"))
		requireOK(t, r.send(t, http.MethodGet, "/planning-sessions?limit="+limit, linhID))
		if len(r.reader.calls) != 1 || r.reader.calls[0].query.Limit != want {
			t.Errorf("limit=%s: calls = %+v, want limit %d", limit, r.reader.calls, want)
		}
	}
}
