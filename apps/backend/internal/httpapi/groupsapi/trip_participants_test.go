package groupsapi

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

const tripParticipantsTarget = "/groups/0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51/trip-participants"

type participantsStub struct {
	calls  []viewCall
	result groups.TripParticipants
	err    error
}

func (s *participantsStub) Read(_ context.Context, actor groups.Actor, groupID string) (groups.TripParticipants, error) {
	s.calls = append(s.calls, viewCall{actor, groupID})
	return s.result, s.err
}

func participantsRouter(reader TripParticipantsReader, authority accounts.Authority) (*gin.Engine, accounts.AccessTokens) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32))
	router := httpapi.NewRouter("")
	RegisterRoutes(router, Services{
		Authorization:    accounts.Authorization{Tokens: tokens, Store: authorityStub{authority}},
		TripParticipants: reader,
	})
	return router, tokens
}

func TestGetTripParticipantsReturnsParticipantsAndLimits(t *testing.T) {
	budget, myCap, effective := int64(3_000_000), int64(800_000), int64(600_000)
	reader := &participantsStub{result: groups.TripParticipants{
		Eligible: []groups.Member{
			{ID: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81", DisplayName: "Linh", IsOrganizer: true, AvailableForTrips: true},
			{ID: "a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13", DisplayName: "Minh", AvailableForTrips: true},
		},
		Unavailable: []groups.Member{{ID: "c7e9a1b3-5d7f-4a2c-9e4b-6f8a0c2e4d57", DisplayName: "An"}},
		Limits:      groups.Limits{GroupBudgetVnd: &budget, MyCapVnd: &myCap, EffectiveCapVnd: &effective},
	}}
	router, tokens := participantsRouter(reader, activeMember())

	response := get(t, router, tokens, activeMember(), tripParticipantsTarget)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status = %d, Cache-Control = %q, body %s", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("Content-Type = %q", got)
	}
	want := `{"eligibleParticipants":[` +
		`{"memberId":"4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81","displayName":"Linh","isOrganizer":true,"selectedByDefault":true},` +
		`{"memberId":"a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13","displayName":"Minh","isOrganizer":false,"selectedByDefault":true}],` +
		`"unavailableMembers":[{"memberId":"c7e9a1b3-5d7f-4a2c-9e4b-6f8a0c2e4d57","displayName":"An"}],` +
		`"limits":{"groupBudgetVnd":3000000,"myCapVnd":800000,"effectiveCapVnd":600000}}`
	if response.Body.String() != want {
		t.Fatalf("body = %s\nwant   %s", response.Body.String(), want)
	}
	if len(reader.calls) != 1 || reader.calls[0].groupID != "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51" ||
		reader.calls[0].actor != (groups.Actor{AccountID: activeMember().AccountID, Role: "member", Status: "active"}) {
		t.Fatalf("operation calls = %+v", reader.calls)
	}
}

func TestGetTripParticipantsReportsUnsetLimitsAsNullAndEmptyListsAsArrays(t *testing.T) {
	reader := &participantsStub{result: groups.TripParticipants{
		Eligible:    []groups.Member{{ID: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81", DisplayName: "Linh", IsOrganizer: true, AvailableForTrips: true}},
		Unavailable: []groups.Member{},
	}}
	router, tokens := participantsRouter(reader, activeMember())

	response := get(t, router, tokens, activeMember(), tripParticipantsTarget)
	want := `{"eligibleParticipants":[{"memberId":"4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81","displayName":"Linh","isOrganizer":true,"selectedByDefault":true}],` +
		`"unavailableMembers":[],"limits":{"groupBudgetVnd":null,"myCapVnd":null,"effectiveCapVnd":null}}`
	if response.Code != http.StatusOK || response.Body.String() != want {
		t.Fatalf("status = %d, body = %s\nwant %s", response.Code, response.Body.String(), want)
	}

	// A nil list from the operation must still be an array, never null.
	nilLists := &participantsStub{}
	router, tokens = participantsRouter(nilLists, activeMember())
	response = get(t, router, tokens, activeMember(), tripParticipantsTarget)
	if !strings.Contains(response.Body.String(), `"eligibleParticipants":[]`) || !strings.Contains(response.Body.String(), `"unavailableMembers":[]`) {
		t.Fatalf("body = %s, want empty arrays", response.Body.String())
	}
}

func TestGetTripParticipantsNotFoundResponsesAreIdentical(t *testing.T) {
	store := &storeStub{err: groups.ErrGroupNotFound}
	router, tokens := participantsRouter(groups.GroupTripParticipants{Store: store}, activeMember())

	var first string
	for _, target := range []string{
		tripParticipantsTarget,
		"/groups/a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13/trip-participants",
		"/groups/not-a-uuid/trip-participants",
		"/groups/0b9c3c1e6f2a4d5e9a872f1c7d3e4b51/trip-participants",
	} {
		response := get(t, router, tokens, activeMember(), target)
		if response.Code != http.StatusNotFound || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: status = %d, Cache-Control = %q", target, response.Code, response.Header().Get("Cache-Control"))
		}
		if kind, _ := problemOf(t, response); kind != "group-not-found" {
			t.Fatalf("%s: problem = %q", target, kind)
		}
		if first == "" {
			first = response.Body.String()
		} else if response.Body.String() != first {
			t.Fatalf("%s: body differs\n%s\nfrom\n%s", target, response.Body.String(), first)
		}
	}
	if store.calls != 2 {
		t.Fatalf("store reads = %d, want 2: a malformed identifier must not reach the store", store.calls)
	}
}

func TestGetTripParticipantsRequiresAnEligibleMember(t *testing.T) {
	for _, test := range []struct {
		name      string
		authority accounts.Authority
		signedIn  bool
		status    int
		problem   string
	}{
		{"signed out", accounts.Authority{}, false, http.StatusUnauthorized, "invalid-access-token"},
		{"suspended after joining", accounts.Authority{AccountID: "s", Role: accounts.RoleMember, Status: accounts.StatusSuspended, AuthVersion: 1}, true, http.StatusForbidden, "access-denied"},
		{"pending", accounts.Authority{AccountID: "p", Role: accounts.RoleMember, Status: accounts.StatusPendingActivation, AuthVersion: 1}, true, http.StatusForbidden, "access-denied"},
		{"business", accounts.Authority{AccountID: "b", Role: accounts.RoleBusiness, Status: accounts.StatusActive, AuthVersion: 1}, true, http.StatusForbidden, "access-denied"},
		{"administrator", accounts.Authority{AccountID: "a", Role: accounts.RoleAdmin, Status: accounts.StatusActive, AuthVersion: 1}, true, http.StatusForbidden, "access-denied"},
	} {
		t.Run(test.name, func(t *testing.T) {
			reader := &participantsStub{}
			router, tokens := participantsRouter(reader, test.authority)
			caller := test.authority
			if !test.signedIn {
				caller = accounts.Authority{}
			}
			response := get(t, router, tokens, caller, "/groups/not-a-uuid/trip-participants")
			if response.Code != test.status || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status = %d, Cache-Control = %q, body %s", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
			}
			if kind, _ := problemOf(t, response); kind != test.problem {
				t.Fatalf("problem = %q, want %q", kind, test.problem)
			}
			if len(reader.calls) != 0 {
				t.Fatal("an ineligible request reached the operation")
			}
		})
	}
}

func TestGetTripParticipantsMapsOperationFailures(t *testing.T) {
	for _, test := range []struct {
		name    string
		err     error
		status  int
		problem string
	}{
		{"account no longer eligible", groups.ErrAccessDenied, http.StatusForbidden, "access-denied"},
		{"not found", groups.ErrGroupNotFound, http.StatusNotFound, "group-not-found"},
		{"storage failure", errors.New("connection refused: secret-host"), http.StatusInternalServerError, "internal-error"},
	} {
		t.Run(test.name, func(t *testing.T) {
			router, tokens := participantsRouter(&participantsStub{err: test.err}, activeMember())
			response := get(t, router, tokens, activeMember(), tripParticipantsTarget)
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
