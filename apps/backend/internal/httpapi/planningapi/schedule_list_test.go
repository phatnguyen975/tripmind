package planningapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const listedGroupID = "00000000-0000-0000-0000-0000000000c1"

type listerCall struct {
	actor [1]string
	query planning.ScheduleListQuery
}

// fakeLister answers the list with a canned page and records every call.
type fakeLister struct {
	calls []listerCall
	page  planning.SchedulePage
	err   error
}

func (f *fakeLister) List(_ context.Context, actor planning.Actor, query planning.ScheduleListQuery) (planning.SchedulePage, error) {
	f.calls = append(f.calls, listerCall{actor: [1]string{actor.AccountID}, query: query})
	return f.page, f.err
}

type listRig struct {
	router *gin.Engine
	tokens accounts.AccessTokens
	lister *fakeLister
}

func newListRig(authority accounts.Authority) *listRig {
	gin.SetMode(gin.TestMode)
	r := &listRig{tokens: accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32)), lister: &fakeLister{page: planning.SchedulePage{Items: []planning.ScheduleSummary{}}}}
	r.router = httpapi.NewRouter("")
	RegisterRoutes(r.router, Services{
		Authorization: accounts.Authorization{Tokens: r.tokens, Store: authorityStub{authority}},
		ScheduleList:  r.lister,
	})
	return r
}

func (r *listRig) send(t *testing.T, target, account string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, target, nil)
	if account != "" {
		raw, err := r.tokens.Issue(account, 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+raw)
	}
	response := httptest.NewRecorder()
	r.router.ServeHTTP(response, request)
	return response
}

// FEAT-004-T06.4: a page is the contract's list, with the group and the status
// of a group schedule, null for an individual one, and a cursor only while
// another page follows.
func TestScheduleListReturnsAPageOfSummaries(t *testing.T) {
	r := newListRig(member("active", "member"))
	saved := time.Date(2026, time.December, 7, 3, 10, 0, 0, time.UTC)
	r.lister.page = planning.SchedulePage{
		Items: []planning.ScheduleSummary{
			{
				ID: savedID, Mode: "manual", Scope: planning.GroupTrip, Group: &planning.StartedGroup{ID: listedGroupID, Name: "Saigon Weekend"},
				StartDate: planning.NewLocalDate(2026, time.December, 12), EndDate: planning.NewLocalDate(2026, time.December, 13),
				CreatorDisplayName: "Minh", SavedAt: saved,
				BudgetStatus: &planning.BudgetStatus{
					State: planning.OverBudget, CurrentGroupBudgetVnd: 2_500_000,
					ExceededLimits: []planning.LimitKind{planning.GroupBudgetLimit}, ParticipantsOverCap: []planning.ParticipantID{},
				},
			},
			{
				ID: stopOneID, Mode: "manual", Scope: planning.IndividualTrip,
				StartDate: planning.NewLocalDate(2026, time.December, 12), EndDate: planning.NewLocalDate(2026, time.December, 12),
				CreatorDisplayName: "Linh", SavedAt: saved.Add(-time.Hour),
			},
		},
		NextCursor: "next-cursor",
	}

	body := requireOK(t, r.send(t, "/schedules", linhID))

	want := map[string]any{
		"items": []any{
			map[string]any{
				"scheduleId": savedID, "mode": "manual", "scope": "group", "group": map[string]any{"groupId": listedGroupID, "name": "Saigon Weekend"},
				"startDate": "2026-12-12", "endDate": "2026-12-13", "creatorDisplayName": "Minh", "savedAt": "2026-12-07T03:10:00Z",
				"budgetStatus": map[string]any{"state": "overBudget", "currentGroupBudgetVnd": float64(2_500_000), "exceededLimits": []any{"groupBudget"}, "participantsOverCap": []any{}},
			},
			map[string]any{
				"scheduleId": stopOneID, "mode": "manual", "scope": "individual", "group": nil, "startDate": "2026-12-12", "endDate": "2026-12-12",
				"creatorDisplayName": "Linh", "savedAt": "2026-12-07T02:10:00Z", "budgetStatus": nil,
			},
		},
		"nextCursor": "next-cursor",
	}
	if !reflect.DeepEqual(body, want) {
		t.Fatalf("body = %v\nwant %v", body, want)
	}
}

func TestScheduleListEndsWithANullCursorAndAnEmptyList(t *testing.T) {
	r := newListRig(member("active", "member"))

	body := requireOK(t, r.send(t, "/schedules", linhID))

	if !reflect.DeepEqual(body, map[string]any{"items": []any{}, "nextCursor": nil}) {
		t.Fatalf("body = %v, want an empty list and a null cursor", body)
	}
}

func TestScheduleListPassesTheParametersAndTheSignedInAccountOn(t *testing.T) {
	r := newListRig(member("active", "member"))
	cursor := planning.EncodeListCursor(planning.ListPosition{UpdatedAt: time.Date(2026, time.December, 7, 3, 0, 0, 0, time.UTC), ID: savedID})

	requireOK(t, r.send(t, "/schedules?limit=7&groupId="+strings.ToUpper(listedGroupID)+"&cursor="+cursor, linhID))
	requireOK(t, r.send(t, "/schedules", linhID))

	if len(r.lister.calls) != 2 {
		t.Fatalf("calls = %+v, want 2", r.lister.calls)
	}
	first, second := r.lister.calls[0], r.lister.calls[1]
	if first.actor[0] != linhID || first.query.Limit != 7 || first.query.GroupID != listedGroupID || first.query.After == nil || first.query.After.ID != savedID {
		t.Errorf("first call = %+v, want limit 7, the lower-case group, the cursor position and Linh", first)
	}
	if second.query.Limit != planning.DefaultListLimit || second.query.GroupID != "" || second.query.After != nil {
		t.Errorf("second call = %+v, want the default limit, no group and no cursor", second)
	}
}

// FEAT-004-T06.4-AC-03: each rejected parameter is named, and the operation is
// not called.
func TestScheduleListRejectsInvalidParameters(t *testing.T) {
	valid := planning.EncodeListCursor(planning.ListPosition{UpdatedAt: time.Date(2026, time.December, 7, 3, 0, 0, 0, time.UTC), ID: savedID})
	for name, tc := range map[string]struct {
		query string
		want  map[string]string
	}{
		"limit zero":           {"limit=0", map[string]string{"limit": "outOfRange"}},
		"limit above range":    {"limit=51", map[string]string{"limit": "outOfRange"}},
		"limit not a number":   {"limit=abc", map[string]string{"limit": "invalidFormat"}},
		"limit repeated":       {"limit=1&limit=2", map[string]string{"limit": "repeated"}},
		"group malformed":      {"groupId=not-a-uuid", map[string]string{"groupId": "invalidFormat"}},
		"group empty":          {"groupId=", map[string]string{"groupId": "invalidFormat"}},
		"group repeated":       {"groupId=" + listedGroupID + "&groupId=" + listedGroupID, map[string]string{"groupId": "repeated"}},
		"cursor malformed":     {"cursor=%2A%2A%2A", map[string]string{"cursor": "invalidFormat"}},
		"cursor too long":      {"cursor=" + strings.Repeat("A", 513), map[string]string{"cursor": "outOfRange"}},
		"cursor repeated":      {"cursor=" + valid + "&cursor=" + valid, map[string]string{"cursor": "repeated"}},
		"unknown parameter":    {"state=open", map[string]string{"state": "unknownParameter"}},
		"several at once":      {"limit=0&groupId=x&cursor=%2A&foo=1", map[string]string{"limit": "outOfRange", "groupId": "invalidFormat", "cursor": "invalidFormat", "foo": "unknownParameter"}},
		"bad encoding":         {"groupId=%zz", map[string]string{"groupId": "invalidFormat"}},
		"limit with a session": {"sessionId=" + listedGroupID, map[string]string{"sessionId": "unknownParameter"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newListRig(member("active", "member"))

			response := r.send(t, "/schedules?"+tc.query, linhID)

			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body %s", response.Code, response.Body.String())
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
			var body struct {
				Type              string                                 `json:"type"`
				InvalidParameters []struct{ Name, Code, Message string } `json:"invalidParameters"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			got := map[string]string{}
			for _, parameter := range body.InvalidParameters {
				if parameter.Message == "" {
					t.Errorf("parameter %s has no message", parameter.Name)
				}
				got[parameter.Name] = parameter.Code
			}
			if body.Type != "urn:tripmind:problem:invalid-planning-query" || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("problem %s, invalid parameters = %v, want %v", body.Type, got, tc.want)
			}
			if len(r.lister.calls) != 0 {
				t.Errorf("calls = %+v, want none", r.lister.calls)
			}
		})
	}
}

func TestScheduleListDeniesBeforeAnyLookupAndAnswersFailures(t *testing.T) {
	for name, authority := range map[string]accounts.Authority{
		"suspended": member("suspended", "member"), "administrator": member("active", "admin"),
	} {
		r := newListRig(authority)
		response := r.send(t, "/schedules?limit=0", linhID)
		if response.Code != http.StatusForbidden || response.Header().Get("Cache-Control") != "no-store" || len(r.lister.calls) != 0 {
			t.Errorf("%s: %d, Cache-Control %q, calls %d; want 403 with no-store and no lookup", name, response.Code, response.Header().Get("Cache-Control"), len(r.lister.calls))
		}
	}
	r := newListRig(member("active", "member"))
	if response := r.send(t, "/schedules", ""); response.Code != http.StatusUnauthorized || response.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("signed out: %d, Cache-Control %q; want 401 with no-store", response.Code, response.Header().Get("Cache-Control"))
	}
	r.lister.err = errors.New("connection refused")
	if response := r.send(t, "/schedules", linhID); response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "connection refused") {
		t.Errorf("failure: %d %s; want a 500 that hides the cause", response.Code, response.Body.String())
	}
	r.lister.err = planning.ErrAccessDenied
	if response := r.send(t, "/schedules", linhID); response.Code != http.StatusForbidden {
		t.Errorf("access denied by the operation: %d, want 403", response.Code)
	}
}
