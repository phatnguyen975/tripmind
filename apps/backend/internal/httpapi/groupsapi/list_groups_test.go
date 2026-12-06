package groupsapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

type listerStub struct {
	calls  []listCall
	result groups.GroupPage
	err    error
}

type listCall struct {
	actor groups.Actor
	query groups.ListQuery
}

func (s *listerStub) List(_ context.Context, actor groups.Actor, query groups.ListQuery) (groups.GroupPage, error) {
	s.calls = append(s.calls, listCall{actor, query})
	return s.result, s.err
}

func listRouter(lister GroupLister, authority accounts.Authority) (*gin.Engine, accounts.AccessTokens) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32))
	router := httpapi.NewRouter("")
	RegisterRoutes(router, Services{
		Authorization: accounts.Authorization{Tokens: tokens, Store: authorityStub{authority}},
		List:          lister,
	})
	return router, tokens
}

func TestListGroupsReturnsOnePage(t *testing.T) {
	cursor := groups.EncodeListCursor(groups.ListPosition{
		JoinedAt: time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC), GroupID: "5e7a9c1b-3d5f-4b7a-8c9e-1f3a5c7e9b20",
	})
	lister := &listerStub{result: groups.GroupPage{
		Items: []groups.GroupSummary{
			{ID: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", Name: "Saigon Weekend", MemberCount: 3},
			{ID: "5e7a9c1b-3d5f-4b7a-8c9e-1f3a5c7e9b20", Name: "Da Lat Retreat", IsOrganizer: true, MemberCount: 1},
		},
		NextCursor: cursor,
	}}
	router, tokens := listRouter(lister, activeMember())

	response := get(t, router, tokens, activeMember(), "/groups")
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status = %d, Cache-Control = %q, body %s", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("Content-Type = %q", got)
	}
	want := `{"items":[{"groupId":"0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51","name":"Saigon Weekend","isOrganizer":false,"memberCount":3},` +
		`{"groupId":"5e7a9c1b-3d5f-4b7a-8c9e-1f3a5c7e9b20","name":"Da Lat Retreat","isOrganizer":true,"memberCount":1}],"nextCursor":"` + cursor + `"}`
	if response.Body.String() != want {
		t.Fatalf("body = %s\nwant   %s", response.Body.String(), want)
	}
	wantActor := groups.Actor{AccountID: activeMember().AccountID, Role: "member", Status: "active"}
	if len(lister.calls) != 1 || lister.calls[0].actor != wantActor ||
		lister.calls[0].query.Limit != groups.DefaultListLimit || lister.calls[0].query.After != nil {
		t.Fatalf("operation calls = %+v, want one call with the default page size from the start", lister.calls)
	}
}

func TestListGroupsEmptyLastPageIsAnEmptyListAndNullCursor(t *testing.T) {
	router, tokens := listRouter(&listerStub{result: groups.GroupPage{Items: []groups.GroupSummary{}}}, activeMember())
	response := get(t, router, tokens, activeMember(), "/groups")
	if response.Code != http.StatusOK || response.Body.String() != `{"items":[],"nextCursor":null}` {
		t.Fatalf("status = %d, body %s", response.Code, response.Body.String())
	}
	// A page the operation left nil still serializes as a list.
	router, tokens = listRouter(&listerStub{}, activeMember())
	if body := get(t, router, tokens, activeMember(), "/groups").Body.String(); body != `{"items":[],"nextCursor":null}` {
		t.Fatalf("body = %s", body)
	}
}

func TestListGroupsPassesTheValidatedQuery(t *testing.T) {
	position := groups.ListPosition{JoinedAt: time.Date(2026, 12, 6, 2, 0, 0, 123456000, time.UTC), GroupID: "5e7a9c1b-3d5f-4b7a-8c9e-1f3a5c7e9b20"}
	cursor := groups.EncodeListCursor(position)
	for name, test := range map[string]struct {
		query string
		limit int
		after bool
	}{
		"limit only":         {"limit=2", 2, false},
		"smallest limit":     {"limit=1", 1, false},
		"largest limit":      {"limit=50", 50, false},
		"leading zeros":      {"limit=007", 7, false},
		"cursor only":        {"cursor=" + cursor, groups.DefaultListLimit, true},
		"cursor and limit":   {"limit=3&cursor=" + cursor, 3, true},
		"parameter order":    {"cursor=" + cursor + "&limit=3", 3, true},
		"stray ampersands":   {"&limit=4&&", 4, false},
		"percent-encoded":    {"%6Cimit=5", 5, false},
		"encoded cursor key": {"cursor=" + strings.ReplaceAll(cursor, "e", "%65"), groups.DefaultListLimit, true},
	} {
		t.Run(name, func(t *testing.T) {
			lister := &listerStub{}
			router, tokens := listRouter(lister, activeMember())
			response := get(t, router, tokens, activeMember(), "/groups?"+test.query)
			if response.Code != http.StatusOK || len(lister.calls) != 1 {
				t.Fatalf("status = %d, calls = %d, body %s", response.Code, len(lister.calls), response.Body.String())
			}
			query := lister.calls[0].query
			if query.Limit != test.limit || (query.After != nil) != test.after {
				t.Fatalf("query = %+v, want limit %d and cursor %t", query, test.limit, test.after)
			}
			if test.after && (query.After.GroupID != position.GroupID || !query.After.JoinedAt.Equal(position.JoinedAt)) {
				t.Fatalf("cursor position = %+v, want %+v", *query.After, position)
			}
		})
	}
}

type rejection struct{ Name, Code string }

func rejectionsOf(t *testing.T, response *httptest.ResponseRecorder) []rejection {
	t.Helper()
	var problem struct {
		Type              string `json:"type"`
		Title             string `json:"title"`
		Status            int    `json:"status"`
		Detail            string `json:"detail"`
		InvalidParameters []struct {
			Name    string `json:"name"`
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"invalidParameters"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatalf("problem body %q: %v", response.Body.String(), err)
	}
	if problem.Type != "urn:tripmind:problem:invalid-group-query" || problem.Status != http.StatusBadRequest ||
		problem.Title != "Group list parameters could not be accepted" || problem.Detail != "Correct the listed parameters and try again." {
		t.Fatalf("problem = %+v", problem)
	}
	var out []rejection
	for _, parameter := range problem.InvalidParameters {
		if parameter.Message == "" {
			t.Fatalf("parameter %q has no message", parameter.Name)
		}
		out = append(out, rejection{parameter.Name, parameter.Code})
	}
	return out
}

func TestListGroupsRejectsInvalidQueries(t *testing.T) {
	validCursor := groups.EncodeListCursor(groups.ListPosition{
		JoinedAt: time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC), GroupID: "5e7a9c1b-3d5f-4b7a-8c9e-1f3a5c7e9b20",
	})
	for name, test := range map[string]struct {
		query string
		want  []rejection
	}{
		"limit zero":                {"limit=0", []rejection{{"limit", "outOfRange"}}},
		"limit above 50":            {"limit=51", []rejection{{"limit", "outOfRange"}}},
		"negative limit":            {"limit=-1", []rejection{{"limit", "outOfRange"}}},
		"limit beyond int64":        {"limit=99999999999999999999999", []rejection{{"limit", "outOfRange"}}},
		"non-numeric limit":         {"limit=abc", []rejection{{"limit", "invalidFormat"}}},
		"fractional limit":          {"limit=2.5", []rejection{{"limit", "invalidFormat"}}},
		"signed limit":              {"limit=%2B5", []rejection{{"limit", "invalidFormat"}}},
		"limit with spaces":         {"limit=%205", []rejection{{"limit", "invalidFormat"}}},
		"empty limit":               {"limit=", []rejection{{"limit", "invalidFormat"}}},
		"limit without a value":     {"limit", []rejection{{"limit", "invalidFormat"}}},
		"repeated limit":            {"limit=1&limit=2", []rejection{{"limit", "repeated"}}},
		"repeated cursor":           {"cursor=" + validCursor + "&cursor=" + validCursor, []rejection{{"cursor", "repeated"}}},
		"repeated invalid limit":    {"limit=0&limit=0", []rejection{{"limit", "repeated"}}},
		"unknown parameter":         {"sort=name", []rejection{{"sort", "unknownParameter"}}},
		"unknown beside valid":      {"limit=2&page=3", []rejection{{"page", "unknownParameter"}}},
		"parameter names are exact": {"Limit=2", []rejection{{"Limit", "unknownParameter"}}},
		"malformed cursor":          {"cursor=not-a-cursor", []rejection{{"cursor", "invalidFormat"}}},
		"empty cursor":              {"cursor=", []rejection{{"cursor", "invalidFormat"}}},
		"cursor over 512 chars":     {"cursor=" + strings.Repeat("a", 513), []rejection{{"cursor", "outOfRange"}}},
		"cursor from elsewhere":     {"cursor=eyJyIjoiYSJ9", []rejection{{"cursor", "invalidFormat"}}},
		"bad percent-encoding":      {"limit=%zz", []rejection{{"limit", "invalidFormat"}}},
		"semicolon pair":            {"limit=2;cursor=x", []rejection{{"limit", "invalidFormat"}}},
		"NUL in a value":            {"cursor=a%00b", []rejection{{"cursor", "invalidFormat"}}},
		"invalid UTF-8 value":       {"cursor=%ff", []rejection{{"cursor", "invalidFormat"}}},
		"every rejection is listed": {"cursor=bad&limit=0&zeta=1&alpha=2", []rejection{
			{"alpha", "unknownParameter"}, {"cursor", "invalidFormat"}, {"limit", "outOfRange"}, {"zeta", "unknownParameter"},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			lister := &listerStub{}
			router, tokens := listRouter(lister, activeMember())
			response := get(t, router, tokens, activeMember(), "/groups?"+test.query)
			if response.Code != http.StatusBadRequest || response.Header().Get("Cache-Control") != "no-store" ||
				!strings.HasPrefix(response.Header().Get("Content-Type"), "application/problem+json") {
				t.Fatalf("status = %d, Cache-Control = %q, Content-Type = %q, body %s", response.Code,
					response.Header().Get("Cache-Control"), response.Header().Get("Content-Type"), response.Body.String())
			}
			got := rejectionsOf(t, response)
			if len(got) != len(test.want) {
				t.Fatalf("rejections = %v, want %v", got, test.want)
			}
			for i := range got {
				if got[i] != test.want[i] {
					t.Fatalf("rejections = %v, want %v", got, test.want)
				}
			}
			if len(lister.calls) != 0 {
				t.Fatal("a rejected query reached the operation")
			}
		})
	}
}

func TestListGroupsBoundsHowManyPairsItReads(t *testing.T) {
	lister := &listerStub{}
	router, tokens := listRouter(lister, activeMember())
	query := strings.Repeat("a=1&", 5000)
	response := get(t, router, tokens, activeMember(), "/groups?"+query)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", response.Code)
	}
	if got := rejectionsOf(t, response); len(got) > 1001 {
		t.Fatalf("the problem lists %d parameters; its size must not follow the request's", len(got))
	}
}

func TestListGroupsRequiresAnEligibleMember(t *testing.T) {
	for _, test := range []struct {
		name      string
		authority accounts.Authority
		signedIn  bool
		status    int
		problem   string
	}{
		{"signed out", accounts.Authority{}, false, http.StatusUnauthorized, "invalid-access-token"},
		{"business", accounts.Authority{AccountID: "b", Role: accounts.RoleBusiness, Status: accounts.StatusActive, AuthVersion: 1}, true, http.StatusForbidden, "access-denied"},
		{"administrator", accounts.Authority{AccountID: "a", Role: accounts.RoleAdmin, Status: accounts.StatusActive, AuthVersion: 1}, true, http.StatusForbidden, "access-denied"},
		{"suspended", accounts.Authority{AccountID: "s", Role: accounts.RoleMember, Status: accounts.StatusSuspended, AuthVersion: 1}, true, http.StatusForbidden, "access-denied"},
		{"pending", accounts.Authority{AccountID: "p", Role: accounts.RoleMember, Status: accounts.StatusPendingActivation, AuthVersion: 1}, true, http.StatusForbidden, "access-denied"},
	} {
		t.Run(test.name, func(t *testing.T) {
			lister := &listerStub{}
			router, tokens := listRouter(lister, test.authority)
			caller := test.authority
			if !test.signedIn {
				caller = accounts.Authority{}
			}
			// An invalid query must not change which denial the caller sees.
			response := get(t, router, tokens, caller, "/groups?limit=0&unknown=1")
			if response.Code != test.status || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status = %d, Cache-Control = %q, body %s", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
			}
			if kind, _ := problemOf(t, response); kind != test.problem {
				t.Fatalf("problem = %q, want %q", kind, test.problem)
			}
			if len(lister.calls) != 0 {
				t.Fatal("an ineligible request reached the operation")
			}
		})
	}
}

func TestListGroupsMapsOperationFailures(t *testing.T) {
	for _, test := range []struct {
		name    string
		err     error
		status  int
		problem string
	}{
		{"account no longer eligible", groups.ErrAccessDenied, http.StatusForbidden, "access-denied"},
		{"storage failure", errors.New("connection refused: secret-host"), http.StatusInternalServerError, "internal-error"},
		{"page size rejected by the operation", groups.ErrInvalidListQuery, http.StatusInternalServerError, "internal-error"},
	} {
		t.Run(test.name, func(t *testing.T) {
			router, tokens := listRouter(&listerStub{err: test.err}, activeMember())
			response := get(t, router, tokens, activeMember(), "/groups")
			if response.Code != test.status || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status = %d, Cache-Control = %q", response.Code, response.Header().Get("Cache-Control"))
			}
			if kind, _ := problemOf(t, response); kind != test.problem {
				t.Fatalf("problem = %q, want %q", kind, test.problem)
			}
			if strings.Contains(response.Body.String(), "secret-host") {
				t.Fatalf("response exposes the internal error: %s", response.Body.String())
			}
		})
	}
}
