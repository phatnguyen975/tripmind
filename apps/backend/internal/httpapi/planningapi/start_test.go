package planningapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const (
	linhID    = "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81"
	sessionID = "3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13"
)

var ict = time.FixedZone("ICT", 7*60*60)

// startNow is 10:00 on 2026-12-07 in Ho Chi Minh City, 03:00 UTC.
func startNow() time.Time { return time.Date(2026, time.December, 7, 10, 0, 0, 0, ict) }

type authorityStub struct{ authority accounts.Authority }

func (s authorityStub) FindCurrentAuthority(context.Context, string) (accounts.Authority, error) {
	return s.authority, nil
}

func member(status, role string) accounts.Authority {
	return accounts.Authority{AccountID: linhID, Role: role, Status: status, AuthVersion: 1}
}

// The sources of planning, each recording its calls.
type releaseSource struct {
	mu       sync.Mutex
	err      error
	requests int
}

func (s *releaseSource) Read(context.Context, places.PlanningFactsRequest) (places.PlanningFactsResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests++
	if s.err != nil {
		return places.PlanningFactsResult{}, s.err
	}
	name := "Nguyen Hue Walking Street"
	return places.PlanningFactsResult{
		Release: places.Release{ID: "r1", Version: "hcm-r1"},
		Places: map[string]places.PlanningPlace{
			"p017": {ID: "p017", NameVI: "Phố đi bộ Nguyễn Huệ", NameEN: &name, Outdoor: true, Latitude: 10.774112, Longitude: 106.703619},
		},
		TravelMinutes: map[places.TravelLeg]int{},
	}, nil
}

type calendarSource struct{ requests int }

func (s *calendarSource) ActiveHolidayCalendars(context.Context, []int) ([]planning.HolidayCalendarRelease, error) {
	s.requests++
	return nil, nil
}

type groupSource struct {
	requests int
	inputs   planning.GroupInputs
}

func (s *groupSource) Read(context.Context, planning.Actor, string) (planning.GroupInputs, error) {
	s.requests++
	return s.inputs, nil
}

// choicesSource is the group reader of a start, recording its calls.
type choicesSource struct {
	requests int
	choices  planning.GroupChoices
	err      error
}

func (s *choicesSource) Read(context.Context, planning.Actor, string) (planning.GroupChoices, error) {
	s.requests++
	return s.choices, s.err
}

type forecastSource struct{ requests int }

func (s *forecastSource) Forecast(context.Context, float64, float64) (planning.CellForecast, error) {
	s.requests++
	return planning.CellForecast{}, nil
}

type sessionStore struct {
	started []planning.NewSession
	err     error
}

func (s *sessionStore) StartSession(_ context.Context, session planning.NewSession) (planning.StoredSession, error) {
	s.started = append(s.started, session)
	return planning.StoredSession{ID: sessionID, CreatorDisplayName: "Linh"}, s.err
}

// rig is a router over the real start operation and recording sources.
type rig struct {
	router    *gin.Engine
	tokens    accounts.AccessTokens
	releases  *releaseSource
	calendars *calendarSource
	groups    *groupSource
	choices   *choicesSource
	forecasts *forecastSource
	store     *sessionStore
}

func newRig(authority accounts.Authority) *rig {
	gin.SetMode(gin.TestMode)
	r := &rig{
		tokens:   accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32)),
		releases: &releaseSource{}, calendars: &calendarSource{}, groups: &groupSource{}, choices: &choicesSource{},
		forecasts: &forecastSource{}, store: &sessionStore{},
	}
	r.router = httpapi.NewRouter("")
	RegisterRoutes(r.router, Services{
		Authorization: accounts.Authorization{Tokens: r.tokens, Store: authorityStub{authority}},
		Start: planning.SessionStart{
			Evaluator: planning.Evaluator{
				Evidence: planning.Evidence{Releases: r.releases, Calendars: r.calendars},
				Groups:   r.groups, Forecasts: r.forecasts, Now: startNow,
			},
			Store: r.store, Choices: r.choices,
		},
	})
	return r
}

// calls counts every read and write of a source of planning.
func (r *rig) calls() int {
	return r.releases.requests + r.calendars.requests + r.groups.requests + r.choices.requests + r.forecasts.requests + len(r.store.started)
}

// post sends POST /planning-sessions as the signed-in account, or signed out
// when it is empty. A header is added per "Name: value" entry.
func (r *rig) post(t *testing.T, account, contentType, body string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/planning-sessions", strings.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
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

const individualBody = `{"scope":"individual","days":[` +
	`{"date":"2026-12-12","opensAtMinute":480,"closesAtMinute":1260},` +
	`{"date":"2026-12-13","opensAtMinute":480,"closesAtMinute":1260}],` +
	`"startingPlaceId":"p017","individualBudgetVnd":1000000}`

type problem struct {
	Type   string                      `json:"type"`
	Status int                         `json:"status"`
	Errors []httpapi.RequestFieldIssue `json:"errors"`
}

func problemOf(t *testing.T, response *httptest.ResponseRecorder) problem {
	t.Helper()
	var p problem
	if err := json.Unmarshal(response.Body.Bytes(), &p); err != nil {
		t.Fatalf("problem body %q: %v", response.Body.String(), err)
	}
	p.Type = strings.TrimPrefix(p.Type, "urn:tripmind:problem:")
	return p
}

// requireProblem checks the status, media type and Cache-Control of a problem
// and returns its type.
func requireProblem(t *testing.T, response *httptest.ResponseRecorder, status int) problem {
	t.Helper()
	if response.Code != status {
		t.Fatalf("status = %d, want %d; body %s", response.Code, status, response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/problem+json") {
		t.Fatalf("Content-Type = %q, want application/problem+json", got)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	return problemOf(t, response)
}

// FEAT-004-T04.5-AC-01: the start returns 201 with the open session, its
// location and its first evaluation.
func TestStartReturnsTheCreatedSession(t *testing.T) {
	r := newRig(member("active", "member"))
	response := r.post(t, linhID, "application/json", individualBody, "Accept-Language: en")
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Location"); got != "/planning-sessions/"+sessionID {
		t.Fatalf("Location = %q, want /planning-sessions/%s", got, sessionID)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("Content-Type = %q", got)
	}

	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{
		"sessionId": sessionID, "mode": "manual", "state": "open", "scheduleId": nil,
		"createdAt": "2026-12-07T03:00:00Z", "updatedAt": "2026-12-07T03:00:00Z", "inputRevision": float64(1),
		"participantChoices": nil, "evaluationStatus": "available",
	} {
		if !reflect.DeepEqual(body[key], want) {
			t.Errorf("%s = %#v, want %#v", key, body[key], want)
		}
	}
	wantInputs := map[string]any{
		"scope": "individual", "group": nil,
		"days": []any{
			map[string]any{"date": "2026-12-12", "opensAtMinute": float64(480), "closesAtMinute": float64(1260)},
			map[string]any{"date": "2026-12-13", "opensAtMinute": float64(480), "closesAtMinute": float64(1260)},
		},
		"startingPlace": map[string]any{
			"placeId": "p017", "nameVi": "Phố đi bộ Nguyễn Huệ", "nameEn": "Nguyen Hue Walking Street", "indoorOutdoor": "outdoor", "available": true,
		},
		"individualBudgetVnd": float64(1_000_000),
		"participants":        []any{map[string]any{"participantId": linhID, "displayName": "Linh", "isCreator": true}},
	}
	if !reflect.DeepEqual(body["inputs"], wantInputs) {
		t.Errorf("inputs = %#v\nwant %#v", body["inputs"], wantInputs)
	}
	if want := map[string]any{"draftRevision": float64(1), "itinerary": []any{}}; !reflect.DeepEqual(body["draft"], want) {
		t.Errorf("draft = %#v, want %#v", body["draft"], want)
	}
	evaluation, _ := body["evaluation"].(map[string]any)
	if evaluation["inputRevision"] != float64(1) || evaluation["draftRevision"] != float64(1) ||
		!reflect.DeepEqual(evaluation["release"], map[string]any{"version": "hcm-r1"}) ||
		!reflect.DeepEqual(evaluation["budget"], map[string]any{"kind": "individual", "amountVnd": float64(1_000_000)}) {
		t.Errorf("evaluation = %#v", evaluation)
	}
	for _, key := range []string{"stops", "violations", "warnings", "participants"} {
		if _, isList := evaluation[key].([]any); !isList {
			t.Errorf("evaluation.%s = %#v, want a list, never null", key, evaluation[key])
		}
	}
}

// endsAfterFirstRead answers like the wrapped source once and then reports no
// active release, as when an import deactivates the release between reads.
type endsAfterFirstRead struct {
	inner *releaseSource
	reads int
}

func (e *endsAfterFirstRead) Read(ctx context.Context, request places.PlanningFactsRequest) (places.PlanningFactsResult, error) {
	e.reads++
	if e.reads > 1 {
		return places.PlanningFactsResult{}, places.ErrUnavailable
	}
	return e.inner.Read(ctx, request)
}

// FEAT-004-T04.5-AC-01: a session whose release ended before its evaluation
// is returned with the unavailable status and no evaluation.
func TestStartReturnsNoEvaluationWhileNoReleaseIsActive(t *testing.T) {
	r := newRig(member("active", "member"))
	r.router = httpapi.NewRouter("")
	RegisterRoutes(r.router, Services{
		Authorization: accounts.Authorization{Tokens: r.tokens, Store: authorityStub{member("active", "member")}},
		Start: planning.SessionStart{
			Evaluator: planning.Evaluator{
				Evidence: planning.Evidence{Releases: &endsAfterFirstRead{inner: r.releases}, Calendars: r.calendars},
				Groups:   r.groups, Forecasts: r.forecasts, Now: startNow,
			},
			Store: r.store,
		},
	})
	response := r.post(t, linhID, "application/json", individualBody)
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", response.Code, response.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["evaluationStatus"] != "unavailable" || body["evaluation"] != nil {
		t.Fatalf("evaluationStatus = %v, evaluation = %v; want unavailable and null", body["evaluationStatus"], body["evaluation"])
	}
}

// FEAT-004-T04.5-AC-02: a signed-out request and an invalid token are
// unauthorized, and an account that is not an active member is denied, with no
// read or write of any source.
func TestStartDeniesBeforeAnyLookup(t *testing.T) {
	t.Run("signed out", func(t *testing.T) {
		r := newRig(member("active", "member"))
		response := r.post(t, "", "application/json", individualBody)
		if p := requireProblem(t, response, http.StatusUnauthorized); p.Type != "invalid-access-token" {
			t.Fatalf("problem = %q, want invalid-access-token", p.Type)
		}
		if got := response.Header().Get("WWW-Authenticate"); got != "Bearer" {
			t.Fatalf("WWW-Authenticate = %q, want Bearer", got)
		}
		if r.calls() != 0 {
			t.Fatalf("calls = %d, want 0", r.calls())
		}
	})
	t.Run("invalid token", func(t *testing.T) {
		r := newRig(member("active", "member"))
		response := r.post(t, "", "application/json", individualBody, "Authorization: Bearer not-a-token")
		if p := requireProblem(t, response, http.StatusUnauthorized); p.Type != "invalid-access-token" {
			t.Fatalf("problem = %q, want invalid-access-token", p.Type)
		}
		if r.calls() != 0 {
			t.Fatalf("calls = %d, want 0", r.calls())
		}
	})
	for name, authority := range map[string]accounts.Authority{
		"suspended": member("suspended", "member"), "pending": member("pending_activation", "member"),
		"business": member("active", "business"), "administrator": member("active", "admin"),
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(authority)
			response := r.post(t, linhID, "application/json", individualBody)
			if p := requireProblem(t, response, http.StatusForbidden); p.Type != "access-denied" {
				t.Fatalf("problem = %q, want access-denied", p.Type)
			}
			if r.calls() != 0 {
				t.Fatalf("calls = %d, want 0", r.calls())
			}
		})
	}
}

// FEAT-004-T04.5-AC-04: the body is checked for its media type and JSON before
// the release is read.
func TestStartRejectsTheBodyBeforeReadingTheRelease(t *testing.T) {
	for name, c := range map[string]struct {
		contentType, body string
		status            int
		kind              string
	}{
		"wrong media type": {"text/plain", individualBody, http.StatusUnsupportedMediaType, "unsupported-media-type"},
		"no media type":    {"", individualBody, http.StatusUnsupportedMediaType, "unsupported-media-type"},
		"malformed JSON":   {"application/json", `{"scope":`, http.StatusBadRequest, "invalid-json"},
		"trailing data":    {"application/json", individualBody + `{}`, http.StatusBadRequest, "invalid-json"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(member("active", "member"))
			r.releases.err = places.ErrUnavailable
			response := r.post(t, linhID, c.contentType, c.body)
			if p := requireProblem(t, response, c.status); p.Type != c.kind {
				t.Fatalf("problem = %q, want %s", p.Type, c.kind)
			}
			if r.calls() != 0 {
				t.Fatalf("calls = %d, want 0", r.calls())
			}
		})
	}
}

// FEAT-004-T04.5-AC-04: with no active release a start is unavailable, valid
// or not, and nothing is stored.
func TestStartIsUnavailableWithoutAnActiveRelease(t *testing.T) {
	for name, body := range map[string]string{
		"valid":          individualBody,
		"invalid budget": strings.Replace(individualBody, `"individualBudgetVnd":1000000`, `"individualBudgetVnd":999`, 1),
		"unknown field":  strings.Replace(individualBody, `"scope"`, `"extra":1,"scope"`, 1),
		"not an array":   `{"scope":"individual","days":"soon","startingPlaceId":"p017"}`,
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(member("active", "member"))
			r.releases.err = places.ErrUnavailable
			response := r.post(t, linhID, "application/json", body)
			if p := requireProblem(t, response, http.StatusServiceUnavailable); p.Type != "places-unavailable" {
				t.Fatalf("problem = %q, want places-unavailable", p.Type)
			}
			if len(r.store.started) != 0 {
				t.Fatalf("sessions stored = %d, want 0", len(r.store.started))
			}
		})
	}
}

// FEAT-004-T04.5-AC-03: each invalid input is a 422 with the pointer of the
// offending field, and nothing is stored.
func TestStartRejectsInvalidInputsWithTheirPointers(t *testing.T) {
	const day = `{"date":"2026-12-12","opensAtMinute":480,"closesAtMinute":1260}`
	body := func(fields string) string { return `{` + fields + `}` }
	valid := map[string]string{
		"scope": `"scope":"individual"`, "days": `"days":[` + day + `]`, "place": `"startingPlaceId":"p017"`, "budget": `"individualBudgetVnd":1000000`,
	}
	without := func(omit string) string {
		var fields []string
		for _, key := range []string{"scope", "days", "place", "budget"} {
			if key != omit {
				fields = append(fields, valid[key])
			}
		}
		return body(strings.Join(fields, ","))
	}
	with := func(key, replacement string) string {
		var fields []string
		for _, k := range []string{"scope", "days", "place", "budget"} {
			if k == key {
				fields = append(fields, replacement)
			} else {
				fields = append(fields, valid[k])
			}
		}
		return body(strings.Join(fields, ","))
	}
	cases := []struct {
		name, body string
		want       []httpapi.RequestFieldIssue
	}{
		{"missing scope", without("scope"), []httpapi.RequestFieldIssue{{Pointer: "/scope", Code: "required"}}},
		{"unknown scope", with("scope", `"scope":"solo"`), []httpapi.RequestFieldIssue{{Pointer: "/scope", Code: "invalid"}}},
		{"scope of the wrong type", with("scope", `"scope":1`), []httpapi.RequestFieldIssue{{Pointer: "/scope", Code: "invalid"}}},
		{"missing days", without("days"), []httpapi.RequestFieldIssue{{Pointer: "/days", Code: "required"}}},
		{"days of the wrong type", with("days", `"days":"soon"`), []httpapi.RequestFieldIssue{{Pointer: "/days", Code: "invalid"}}},
		{"empty days", with("days", `"days":[]`), []httpapi.RequestFieldIssue{{Pointer: "/days", Code: "invalid"}}},
		{"day of the wrong type", with("days", `"days":[1]`), []httpapi.RequestFieldIssue{{Pointer: "/days/0", Code: "invalid"}}},
		{"missing date", with("days", `"days":[{"opensAtMinute":480,"closesAtMinute":1260}]`), []httpapi.RequestFieldIssue{{Pointer: "/days/0/date", Code: "required"}}},
		{"malformed date", with("days", `"days":[{"date":"12/12/2026","opensAtMinute":480,"closesAtMinute":1260}]`), []httpapi.RequestFieldIssue{{Pointer: "/days/0/date", Code: "invalid"}}},
		{"impossible date", with("days", `"days":[{"date":"2026-02-30","opensAtMinute":480,"closesAtMinute":1260}]`), []httpapi.RequestFieldIssue{{Pointer: "/days/0/date", Code: "invalid"}}},
		{"fractional minute", with("days", `"days":[{"date":"2026-12-12","opensAtMinute":480.5,"closesAtMinute":1260}]`), []httpapi.RequestFieldIssue{{Pointer: "/days/0/opensAtMinute", Code: "invalid"}}},
		{"text minute", with("days", `"days":[{"date":"2026-12-12","opensAtMinute":480,"closesAtMinute":"late"}]`), []httpapi.RequestFieldIssue{{Pointer: "/days/0/closesAtMinute", Code: "invalid"}}},
		{"missing minute", with("days", `"days":[{"date":"2026-12-12","opensAtMinute":480}]`), []httpapi.RequestFieldIssue{{Pointer: "/days/0/closesAtMinute", Code: "required"}}},
		{"unknown day field", with("days", `"days":[{"date":"2026-12-12","opensAtMinute":480,"closesAtMinute":1260,"note":"x"}]`), []httpapi.RequestFieldIssue{{Pointer: "/days/0/note", Code: "invalid"}}},
		{"missing starting place", without("place"), []httpapi.RequestFieldIssue{{Pointer: "/startingPlaceId", Code: "required"}}},
		{"starting place of the wrong type", with("place", `"startingPlaceId":17`), []httpapi.RequestFieldIssue{{Pointer: "/startingPlaceId", Code: "invalid"}}},
		{"starting place outside the release", with("place", `"startingPlaceId":"p999"`), []httpapi.RequestFieldIssue{{Pointer: "/startingPlaceId", Code: "invalid"}}},
		{"missing budget", without("budget"), []httpapi.RequestFieldIssue{{Pointer: "/individualBudgetVnd", Code: "required"}}},
		{"budget of 999", with("budget", `"individualBudgetVnd":999`), []httpapi.RequestFieldIssue{{Pointer: "/individualBudgetVnd", Code: "invalid"}}},
		{"budget of text", with("budget", `"individualBudgetVnd":"1000000"`), []httpapi.RequestFieldIssue{{Pointer: "/individualBudgetVnd", Code: "invalid"}}},
		{"null budget", with("budget", `"individualBudgetVnd":null`), []httpapi.RequestFieldIssue{{Pointer: "/individualBudgetVnd", Code: "invalid"}}},
		{"fractional budget", with("budget", `"individualBudgetVnd":1000.5`), []httpapi.RequestFieldIssue{{Pointer: "/individualBudgetVnd", Code: "invalid"}}},
		{"group ID with an individual trip", body(valid["scope"] + `,"groupId":"0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",` + valid["days"] + `,` + valid["place"] + `,` + valid["budget"]),
			[]httpapi.RequestFieldIssue{{Pointer: "/groupId", Code: "invalid"}}},
		{"group ID of the wrong type", body(valid["scope"] + `,"groupId":5,` + valid["days"] + `,` + valid["place"] + `,` + valid["budget"]),
			[]httpapi.RequestFieldIssue{{Pointer: "/groupId", Code: "invalid"}}},
		{"unknown field", body(valid["scope"] + `,` + valid["days"] + `,` + valid["place"] + `,` + valid["budget"] + `,"currency":"VND"`),
			[]httpapi.RequestFieldIssue{{Pointer: "/currency", Code: "invalid"}}},
		{"unknown field with a slash", body(valid["scope"] + `,` + valid["days"] + `,` + valid["place"] + `,` + valid["budget"] + `,"a/b":1`),
			[]httpapi.RequestFieldIssue{{Pointer: "/a~1b", Code: "invalid"}}},
		{"body that is not an object", `[]`, []httpapi.RequestFieldIssue{
			{Pointer: "", Code: "invalid"}, {Pointer: "/scope", Code: "required"}, {Pointer: "/days", Code: "required"}, {Pointer: "/startingPlaceId", Code: "required"},
		}},
		{"non-consecutive dates", with("days", `"days":[`+day+`,{"date":"2026-12-14","opensAtMinute":480,"closesAtMinute":1260}]`), []httpapi.RequestFieldIssue{{Pointer: "/days/1/date", Code: "invalid"}}},
		{"two problems at once", body(valid["scope"] + `,` + valid["days"] + `,` + valid["place"] + `,"individualBudgetVnd":999,"extra":true`),
			[]httpapi.RequestFieldIssue{{Pointer: "/extra", Code: "invalid"}, {Pointer: "/individualBudgetVnd", Code: "invalid"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(member("active", "member"))
			response := r.post(t, linhID, "application/json", c.body)
			p := requireProblem(t, response, http.StatusUnprocessableEntity)
			if p.Type != "invalid-input" {
				t.Fatalf("problem = %q, want invalid-input", p.Type)
			}
			got := make([]httpapi.RequestFieldIssue, len(p.Errors))
			for i, e := range p.Errors {
				got[i] = httpapi.RequestFieldIssue{Pointer: e.Pointer, Code: e.Code}
				if e.Message == "" {
					t.Errorf("issue %+v has no message", e)
				}
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("issues = %+v, want %+v", got, c.want)
			}
			if len(r.store.started) != 0 {
				t.Fatalf("sessions stored = %d, want 0", len(r.store.started))
			}
		})
	}
}

// FEAT-004-T04.5-AC-03: the bounds of AC-006 are stored as sent.
func TestStartStoresTheInputsAtTheirBounds(t *testing.T) {
	r := newRig(member("active", "member"))
	body := `{"scope":"individual","days":[{"date":"2026-12-07","opensAtMinute":1080,"closesAtMinute":1560}],"startingPlaceId":"p017","individualBudgetVnd":1000000000}`
	response := r.post(t, linhID, "application/json", body)
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", response.Code, response.Body.String())
	}
	if len(r.store.started) != 1 {
		t.Fatalf("sessions stored = %d, want 1", len(r.store.started))
	}
	stored := r.store.started[0]
	if want := []planning.DayDocument{{Date: "2026-12-07", OpensAtMinute: 1080, ClosesAtMinute: 1560}}; !reflect.DeepEqual(stored.Request.Days, want) ||
		*stored.Request.IndividualBudgetVnd != 1_000_000_000 {
		t.Fatalf("stored request = %+v", stored.Request)
	}
}

// FEAT-004-T04.5-AC-05, AC-06: the open-session limit is a 409, and a failure
// of the store is a generic 500 that reveals nothing.
func TestStartMapsTheStoreFailures(t *testing.T) {
	t.Run("open session limit", func(t *testing.T) {
		r := newRig(member("active", "member"))
		r.store.err = planning.ErrOpenSessionLimit
		p := requireProblem(t, r.post(t, linhID, "application/json", individualBody), http.StatusConflict)
		if p.Type != "open-session-limit" {
			t.Fatalf("problem = %q, want open-session-limit", p.Type)
		}
	})
	t.Run("account no longer eligible", func(t *testing.T) {
		r := newRig(member("active", "member"))
		r.store.err = planning.ErrAccessDenied
		p := requireProblem(t, r.post(t, linhID, "application/json", individualBody), http.StatusForbidden)
		if p.Type != "access-denied" {
			t.Fatalf("problem = %q, want access-denied", p.Type)
		}
	})
	t.Run("unexpected failure", func(t *testing.T) {
		r := newRig(member("active", "member"))
		r.store.err = errors.New(`pq: relation "planning_sessions" does not exist`)
		response := r.post(t, linhID, "application/json", individualBody)
		if p := requireProblem(t, response, http.StatusInternalServerError); p.Type != "internal-error" {
			t.Fatalf("problem = %q, want internal-error", p.Type)
		}
		if strings.Contains(response.Body.String(), "planning_sessions") {
			t.Fatalf("response reveals %q", response.Body.String())
		}
	})
}

// FEAT-004-T04.5-AC-06: the language of the evaluation's messages follows
// Accept-Language by primary subtag and quality, and defaults to Vietnamese.
func TestLanguageOfFollowsAcceptLanguage(t *testing.T) {
	for header, want := range map[string]planning.Language{
		"":                       planning.Vietnamese,
		"en":                     planning.English,
		"en-US":                  planning.English,
		"EN-gb":                  planning.English,
		"vi":                     planning.Vietnamese,
		"vi-VN,en;q=0.5":         planning.Vietnamese,
		"en;q=0.5, vi;q=0.9":     planning.Vietnamese,
		"fr, en;q=0.8":           planning.English,
		"fr, de":                 planning.Vietnamese,
		"*":                      planning.Vietnamese,
		"en;q=0, vi;q=0.1":       planning.Vietnamese,
		"en;q=0":                 planning.Vietnamese,
		"*, en;q=0.4":            planning.English,
		"en;q=abc":               planning.Vietnamese,
		";;;,,,":                 planning.Vietnamese,
		"en;q=0.8, vi;q=0.8":     planning.English,
		"vi;q=0.8, en;q=0.8":     planning.Vietnamese,
		"en;q=1.5, vi":           planning.Vietnamese,
		strings.Repeat("x", 600): planning.Vietnamese,
	} {
		if got := languageOf(header); got != want {
			t.Errorf("languageOf(%q) = %q, want %q", header, got, want)
		}
	}
}

// FEAT-004-T04.5-AC-06: every response of the operation, whatever its status,
// prevents shared caching.
func TestStartResponsesAreNeverCached(t *testing.T) {
	cases := []struct {
		name   string
		status int
		send   func(*testing.T, *rig) *httptest.ResponseRecorder
	}{
		{"201", http.StatusCreated, func(t *testing.T, r *rig) *httptest.ResponseRecorder {
			return r.post(t, linhID, "application/json", individualBody)
		}},
		{"401", http.StatusUnauthorized, func(t *testing.T, r *rig) *httptest.ResponseRecorder {
			return r.post(t, "", "application/json", individualBody)
		}},
		{"403", http.StatusForbidden, func(t *testing.T, r *rig) *httptest.ResponseRecorder {
			r.router = newRig(member("suspended", "member")).router
			return r.post(t, linhID, "application/json", individualBody)
		}},
		{"415", http.StatusUnsupportedMediaType, func(t *testing.T, r *rig) *httptest.ResponseRecorder {
			return r.post(t, linhID, "text/plain", individualBody)
		}},
		{"400", http.StatusBadRequest, func(t *testing.T, r *rig) *httptest.ResponseRecorder {
			return r.post(t, linhID, "application/json", `{`)
		}},
		{"422", http.StatusUnprocessableEntity, func(t *testing.T, r *rig) *httptest.ResponseRecorder {
			return r.post(t, linhID, "application/json", `{}`)
		}},
		{"409", http.StatusConflict, func(t *testing.T, r *rig) *httptest.ResponseRecorder {
			r.store.err = planning.ErrOpenSessionLimit
			return r.post(t, linhID, "application/json", individualBody)
		}},
		{"500", http.StatusInternalServerError, func(t *testing.T, r *rig) *httptest.ResponseRecorder {
			r.store.err = errors.New("boom")
			return r.post(t, linhID, "application/json", individualBody)
		}},
		{"503", http.StatusServiceUnavailable, func(t *testing.T, r *rig) *httptest.ResponseRecorder {
			r.releases.err = places.ErrUnavailable
			return r.post(t, linhID, "application/json", individualBody)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			response := c.send(t, newRig(member("active", "member")))
			if response.Code != c.status {
				t.Fatalf("status = %d, want %d; body %s", response.Code, c.status, response.Body.String())
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
			if c.status >= 400 && !strings.HasPrefix(response.Header().Get("Content-Type"), "application/problem+json") {
				t.Fatalf("Content-Type = %q, want application/problem+json", response.Header().Get("Content-Type"))
			}
		})
	}
}

// FEAT-004-T04.5-AC-06: only the routes of this package are registered, and
// only for POST.
func TestPlanningSessionsRouteAcceptsOnlyPost(t *testing.T) {
	r := newRig(member("active", "member"))
	for _, method := range []string{http.MethodDelete, http.MethodPatch} {
		response := httptest.NewRecorder()
		r.router.ServeHTTP(response, httptest.NewRequest(method, "/planning-sessions", nil))
		if response.Code != http.StatusNotFound && response.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s /planning-sessions = %d, want it unrouted", method, response.Code)
		}
	}
	if !slices.ContainsFunc(r.router.Routes(), func(route gin.RouteInfo) bool {
		return route.Method == http.MethodPost && route.Path == "/planning-sessions"
	}) {
		t.Fatalf("routes = %v, want POST /planning-sessions", r.router.Routes())
	}
}

const (
	minhID        = "a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13"
	anID          = "c3d5f7a9-2c4e-4a6b-9d8f-1e3c5a7b9d24"
	saigonWeekend = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51"
)

// groupRig is Minh's router for "Saigon Weekend": Linh organizes it with Minh
// and An, its budget is 3,000,000 VND and Linh has a personal cap of 500,000.
func groupRig(status string) *rig {
	r := newRig(accounts.Authority{AccountID: minhID, Role: "member", Status: status, AuthVersion: 1})
	r.choices.choices = planning.GroupChoices{
		GroupID: saigonWeekend, Name: "Saigon Weekend",
		Eligible: []planning.GroupChoice{
			{AccountID: linhID, DisplayName: "Linh", IsOrganizer: true}, {AccountID: minhID, DisplayName: "Minh"}, {AccountID: anID, DisplayName: "An"},
		},
	}
	budget, cap := int64(3_000_000), int64(500_000)
	r.groups.inputs = planning.GroupInputs{GroupBudgetVnd: &budget, Members: []planning.GroupMember{
		{AccountID: linhID, DisplayName: "Linh", Eligible: true, PersonalCapVnd: &cap},
		{AccountID: minhID, DisplayName: "Minh", Eligible: true}, {AccountID: anID, DisplayName: "An", Eligible: true},
	}}
	return r
}

const groupBody = `{"scope":"group","groupId":"` + saigonWeekend + `","days":[` +
	`{"date":"2026-12-12","opensAtMinute":480,"closesAtMinute":1260}],"startingPlaceId":"p017"}`

// FEAT-004-T04.6-AC-01, AC-05: a group start returns the group, every eligible
// member and the member choices, under the group budget, and no cap value or
// email address appears anywhere in the body.
func TestStartReturnsTheGroupSession(t *testing.T) {
	r := groupRig("active")
	response := r.post(t, minhID, "application/json", groupBody)
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", response.Code, response.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	inputs, _ := body["inputs"].(map[string]any)
	if inputs["scope"] != "group" || inputs["individualBudgetVnd"] != nil ||
		!reflect.DeepEqual(inputs["group"], map[string]any{"groupId": saigonWeekend, "name": "Saigon Weekend"}) {
		t.Errorf("inputs = %#v", inputs)
	}
	wantParticipants := []any{
		map[string]any{"participantId": linhID, "displayName": "Linh", "isCreator": false},
		map[string]any{"participantId": minhID, "displayName": "Minh", "isCreator": true},
		map[string]any{"participantId": anID, "displayName": "An", "isCreator": false},
	}
	if !reflect.DeepEqual(inputs["participants"], wantParticipants) {
		t.Errorf("participants = %#v, want %#v", inputs["participants"], wantParticipants)
	}
	wantChoices := map[string]any{
		"eligibleMembers": []any{
			map[string]any{"memberId": linhID, "displayName": "Linh", "isOrganizer": true},
			map[string]any{"memberId": minhID, "displayName": "Minh", "isOrganizer": false},
			map[string]any{"memberId": anID, "displayName": "An", "isOrganizer": false},
		},
		"unavailableMembers": []any{},
	}
	if !reflect.DeepEqual(body["participantChoices"], wantChoices) {
		t.Errorf("participantChoices = %#v, want %#v", body["participantChoices"], wantChoices)
	}
	evaluation, _ := body["evaluation"].(map[string]any)
	if !reflect.DeepEqual(evaluation["budget"], map[string]any{"kind": "group", "amountVnd": float64(3_000_000)}) {
		t.Errorf("budget = %#v, want the group budget", evaluation["budget"])
	}
	for _, leak := range []string{"500000", "email", "@", "personalCap", "cap\""} {
		if strings.Contains(response.Body.String(), leak) {
			t.Errorf("the body contains %q: %s", leak, response.Body.String())
		}
	}
	if len(r.store.started) != 1 || r.store.started[0].GroupID == nil || *r.store.started[0].GroupID != saigonWeekend {
		t.Fatalf("stored sessions = %+v, want one for the group", r.store.started)
	}
}

// FEAT-004-T04.6-AC-04: an unavailable member is listed apart.
func TestStartReturnsUnavailableMembersApart(t *testing.T) {
	r := groupRig("active")
	r.choices.choices.Eligible = r.choices.choices.Eligible[:2]
	r.choices.choices.Unavailable = []planning.GroupChoice{{AccountID: anID, DisplayName: "An"}}
	response := r.post(t, minhID, "application/json", groupBody)
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", response.Code, response.Body.String())
	}
	var body struct {
		Choices struct {
			Unavailable []map[string]any `json:"unavailableMembers"`
		} `json:"participantChoices"`
		Inputs struct {
			Participants []map[string]any `json:"participants"`
		} `json:"inputs"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Inputs.Participants) != 2 || len(body.Choices.Unavailable) != 1 ||
		!reflect.DeepEqual(body.Choices.Unavailable[0], map[string]any{"memberId": anID, "displayName": "An"}) {
		t.Fatalf("participants %v, unavailable %v; want Linh and Minh, and An apart", body.Inputs.Participants, body.Choices.Unavailable)
	}
}

// FEAT-004-T04.6-AC-02: a group the requester cannot see is one 404 whatever
// the reason, a malformed ID is a 422, and an account that is not an active
// member is denied without any group read.
func TestStartGroupRefusals(t *testing.T) {
	t.Run("a group the requester cannot see is one response", func(t *testing.T) {
		outsider := groupRig("active")
		outsider.choices.err = planning.ErrGroupNotFound
		first := outsider.post(t, minhID, "application/json", groupBody)
		unknown := groupRig("active")
		unknown.choices.err = planning.ErrGroupNotFound
		second := unknown.post(t, minhID, "application/json", strings.Replace(groupBody, saigonWeekend, "5d1e8a2c-7b3f-4c9d-8e6a-1f2b3c4d5e6f", 1))
		if p := requireProblem(t, first, http.StatusNotFound); p.Type != "group-not-found" {
			t.Fatalf("problem = %q, want group-not-found", p.Type)
		}
		requireProblem(t, second, http.StatusNotFound)
		if first.Body.String() != second.Body.String() {
			t.Fatalf("bodies differ:\n%s\n%s", first.Body.String(), second.Body.String())
		}
		if len(outsider.store.started) != 0 {
			t.Fatalf("sessions stored = %d, want 0", len(outsider.store.started))
		}
	})
	t.Run("a malformed group ID", func(t *testing.T) {
		r := groupRig("active")
		response := r.post(t, minhID, "application/json", strings.Replace(groupBody, saigonWeekend, "not-a-group", 1))
		p := requireProblem(t, response, http.StatusUnprocessableEntity)
		if len(p.Errors) != 1 || p.Errors[0].Pointer != "/groupId" || r.choices.requests != 0 {
			t.Fatalf("issues = %+v after %d group reads; want /groupId alone and no read", p.Errors, r.choices.requests)
		}
	})
	t.Run("a group ID that is missing", func(t *testing.T) {
		r := groupRig("active")
		response := r.post(t, minhID, "application/json", strings.Replace(groupBody, `"groupId":"`+saigonWeekend+`",`, "", 1))
		p := requireProblem(t, response, http.StatusUnprocessableEntity)
		if len(p.Errors) != 1 || p.Errors[0].Pointer != "/groupId" || p.Errors[0].Code != "required" {
			t.Fatalf("issues = %+v, want /groupId required", p.Errors)
		}
	})
	for name, authority := range map[string]accounts.Authority{
		"suspended": {AccountID: minhID, Role: "member", Status: "suspended", AuthVersion: 1}, "administrator": {AccountID: minhID, Role: "admin", Status: "active", AuthVersion: 1},
	} {
		t.Run(name, func(t *testing.T) {
			r := groupRig("active")
			r.router = newRigWith(r, authority).router
			response := r.post(t, minhID, "application/json", groupBody)
			requireProblem(t, response, http.StatusForbidden)
			if r.choices.requests != 0 || r.calls() != 0 {
				t.Fatalf("group reads %d, calls %d; want none", r.choices.requests, r.calls())
			}
		})
	}
}

// newRigWith is a router over the sources of r for another signed-in account.
func newRigWith(r *rig, authority accounts.Authority) *rig {
	other := newRig(authority)
	other.router = httpapi.NewRouter("")
	RegisterRoutes(other.router, Services{
		Authorization: accounts.Authorization{Tokens: r.tokens, Store: authorityStub{authority}},
		Start: planning.SessionStart{
			Evaluator: planning.Evaluator{
				Evidence: planning.Evidence{Releases: r.releases, Calendars: r.calendars},
				Groups:   r.groups, Forecasts: r.forecasts, Now: startNow,
			},
			Store: r.store, Choices: r.choices,
		},
	})
	return other
}

// FEAT-004-T04.6-AC-03: a group without a budget is a 409, and a budget in a
// group start is a 422 after the group check.
func TestStartGroupBudgetRules(t *testing.T) {
	t.Run("group without a budget", func(t *testing.T) {
		r := groupRig("active")
		r.groups.inputs.GroupBudgetVnd = nil
		p := requireProblem(t, r.post(t, minhID, "application/json", groupBody), http.StatusConflict)
		if p.Type != "group-budget-required" || len(r.store.started) != 0 {
			t.Fatalf("problem = %q, sessions stored %d; want group-budget-required and none", p.Type, len(r.store.started))
		}
	})
	t.Run("a budget sent with a group", func(t *testing.T) {
		r := groupRig("active")
		body := strings.Replace(groupBody, `"startingPlaceId":"p017"`, `"startingPlaceId":"p017","individualBudgetVnd":1000000`, 1)
		p := requireProblem(t, r.post(t, minhID, "application/json", body), http.StatusUnprocessableEntity)
		if len(p.Errors) != 1 || p.Errors[0].Pointer != "/individualBudgetVnd" || len(r.store.started) != 0 {
			t.Fatalf("issues = %+v, sessions stored %d; want /individualBudgetVnd alone and none", p.Errors, len(r.store.started))
		}
	})
}
