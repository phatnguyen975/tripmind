package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/weather"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

type groupPlanningStore struct {
	inputs   groups.PlanningInputs
	err      error
	requests []string

	memberGroups []string
	memberReads  []string
}

func (s *groupPlanningStore) PlanningInputsForMember(_ context.Context, groupID, accountID string) (groups.PlanningInputs, error) {
	s.requests = append(s.requests, groupID+"/"+accountID)
	return s.inputs, s.err
}

func (s *groupPlanningStore) MemberGroupIDs(_ context.Context, accountID string) ([]string, error) {
	s.memberReads = append(s.memberReads, accountID)
	return s.memberGroups, s.err
}

const groupID = "7b0d6a5e-3f4a-4a31-9d3a-0c3b6d2f9e11"

func ptr[T any](v T) *T { return &v }

// The group port forwards the actor unchanged and maps every member and the
// budget, so group data comes only through groups.GroupPlanning.
func TestPlanningGroupsReadsThroughGroupPlanningForTheGivenActor(t *testing.T) {
	store := &groupPlanningStore{inputs: groups.PlanningInputs{
		GroupBudgetVnd: ptr(int64(3_000_000)),
		Members: []groups.PlanningMember{
			{AccountID: "linh", DisplayName: "Linh", IsOrganizer: true, Eligible: true},
			{AccountID: "minh", DisplayName: "Minh", Eligible: true, PersonalCapVnd: ptr(int64(800_000))},
			{AccountID: "an", DisplayName: "An", Eligible: false, PersonalCapVnd: ptr(int64(1))},
		},
	}}
	port := PlanningGroups(groups.GroupPlanning{Store: store})

	got, err := port.Read(context.Background(), planning.Actor{AccountID: "minh", Role: "member", Status: "active"}, groupID)
	if err != nil {
		t.Fatal(err)
	}

	want := planning.GroupInputs{
		GroupBudgetVnd: ptr(int64(3_000_000)),
		Members: []planning.GroupMember{
			{AccountID: "linh", DisplayName: "Linh", Eligible: true},
			{AccountID: "minh", DisplayName: "Minh", Eligible: true, PersonalCapVnd: ptr(int64(800_000))},
			{AccountID: "an", DisplayName: "An", Eligible: false}, // an ineligible member carries no cap
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("inputs = %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(store.requests, []string{groupID + "/minh"}) {
		t.Errorf("store reads = %v, want one for Minh", store.requests)
	}
}

// An actor that groups.GroupPlanning refuses is refused, and the store is
// never read: the binding does not make up an active member.
func TestPlanningGroupsDoesNotMakeUpAnActiveMember(t *testing.T) {
	for name, actor := range map[string]planning.Actor{
		"suspended":  {AccountID: "minh", Role: "member", Status: "suspended"},
		"not member": {AccountID: "minh", Role: "admin", Status: "active"},
		"anonymous":  {Role: "member", Status: "active"},
	} {
		t.Run(name, func(t *testing.T) {
			store := &groupPlanningStore{}
			_, err := PlanningGroups(groups.GroupPlanning{Store: store}).Read(context.Background(), actor, groupID)
			if !errors.Is(err, groups.ErrAccessDenied) {
				t.Fatalf("error = %v, want groups.ErrAccessDenied", err)
			}
			if len(store.requests) != 0 {
				t.Errorf("store reads = %v, want none", store.requests)
			}
		})
	}
}

func TestPlanningGroupsPassesTheGroupErrorsThrough(t *testing.T) {
	store := &groupPlanningStore{err: groups.ErrGroupNotFound}
	_, err := PlanningGroups(groups.GroupPlanning{Store: store}).Read(context.Background(),
		planning.Actor{AccountID: "minh", Role: "member", Status: "active"}, groupID)
	if !errors.Is(err, groups.ErrGroupNotFound) {
		t.Fatalf("error = %v, want groups.ErrGroupNotFound", err)
	}
}

// The forecast port keys the hours by civil date and clock hour and keeps the
// evidence fields.
func TestPlanningForecastsMapsTheHoursAndEvidence(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"latitude":10.78,"longitude":106.7,"hourly":{"time":["2026-12-12T15:00","2026-12-13T00:00","2026-12-12T16:00"],"precipitation_probability":[70,20,null]}}`)
	}))
	defer server.Close()
	retrieved := time.Date(2026, time.December, 7, 3, 0, 0, 0, time.UTC)
	client := weather.NewClient(weather.Config{BaseURL: server.URL, HTTP: server.Client(), Now: func() time.Time { return retrieved }})

	got, err := PlanningForecasts(client).Forecast(context.Background(), 10.779722, 106.699167)
	if err != nil {
		t.Fatal(err)
	}

	want := planning.CellForecast{
		Provider: "open-meteo", RequestedLatitude: 10.8, RequestedLongitude: 106.7, GridLatitude: 10.78, GridLongitude: 106.7,
		RetrievedAt: retrieved,
		RainPercent: map[planning.LocalHour]int{
			{Date: planning.NewLocalDate(2026, time.December, 12), Hour: 14}: 70,
			{Date: planning.NewLocalDate(2026, time.December, 12), Hour: 23}: 20,
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("forecast = %+v, want %+v", got, want)
	}
}

func TestPlanningForecastsReturnsTheProviderFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) }))
	defer server.Close()
	client := weather.NewClient(weather.Config{BaseURL: server.URL, HTTP: server.Client()})

	if _, err := PlanningForecasts(client).Forecast(context.Background(), 10.8, 106.7); !errors.Is(err, weather.ErrUnavailable) {
		t.Fatalf("error = %v, want weather.ErrUnavailable", err)
	}
}

// viewStore is a controlled group store for the trip participants operation.
type viewStore struct {
	group    groups.Group
	err      error
	requests []string
}

func (s *viewStore) GroupForMember(_ context.Context, groupID, accountID string) (groups.Group, error) {
	s.requests = append(s.requests, groupID+"/"+accountID)
	return s.group, s.err
}

// FEAT-004-T04.6-AC-01: the choices carry the group's name, the eligible
// members in the order the group gives them, and the others apart.
func TestPlanningGroupChoicesMapsTheTripParticipantsOfTheGroup(t *testing.T) {
	store := &viewStore{group: groups.Group{
		ID: groupID, Name: "Saigon Weekend",
		Members: []groups.Member{
			{ID: "linh", DisplayName: "Linh", IsOrganizer: true, AvailableForTrips: true},
			{ID: "an", DisplayName: "An"},
			{ID: "minh", DisplayName: "Minh", AvailableForTrips: true},
		},
	}}
	port := PlanningGroupChoices(groups.GroupTripParticipants{Store: store})

	got, err := port.Read(context.Background(), planning.Actor{AccountID: "minh", Role: "member", Status: "active"}, "7B0D6A5E-3F4A-4A31-9D3A-0C3B6D2F9E11")
	if err != nil {
		t.Fatal(err)
	}
	want := planning.GroupChoices{
		GroupID: groupID, Name: "Saigon Weekend",
		Eligible:    []planning.GroupChoice{{AccountID: "linh", DisplayName: "Linh", IsOrganizer: true}, {AccountID: "minh", DisplayName: "Minh"}},
		Unavailable: []planning.GroupChoice{{AccountID: "an", DisplayName: "An"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("choices = %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(store.requests, []string{groupID + "/minh"}) {
		t.Errorf("store reads = %v, want one for Minh with the canonical group ID", store.requests)
	}
}

// FEAT-004-T04.6-AC-02: a group the actor cannot see is the planning error
// and still the group error, and an actor groups refuses is refused unread.
func TestPlanningGroupPortsMapGroupErrorsToPlanningErrors(t *testing.T) {
	member := planning.Actor{AccountID: "minh", Role: "member", Status: "active"}
	ctx := context.Background()

	view := &viewStore{err: groups.ErrGroupNotFound}
	_, err := PlanningGroupChoices(groups.GroupTripParticipants{Store: view}).Read(ctx, member, groupID)
	if !errors.Is(err, planning.ErrGroupNotFound) || !errors.Is(err, groups.ErrGroupNotFound) {
		t.Errorf("choices of an unknown group: %v, want both ErrGroupNotFound errors", err)
	}
	_, err = PlanningGroupChoices(groups.GroupTripParticipants{Store: &viewStore{}}).Read(ctx, member, "not-a-group")
	if !errors.Is(err, planning.ErrGroupNotFound) {
		t.Errorf("choices of a malformed ID: %v, want planning.ErrGroupNotFound", err)
	}

	suspended := planning.Actor{AccountID: "minh", Role: "member", Status: "suspended"}
	view = &viewStore{}
	_, err = PlanningGroupChoices(groups.GroupTripParticipants{Store: view}).Read(ctx, suspended, groupID)
	if !errors.Is(err, planning.ErrAccessDenied) || !errors.Is(err, groups.ErrAccessDenied) || len(view.requests) != 0 {
		t.Errorf("choices for a suspended actor: %v after %d reads, want both ErrAccessDenied errors and no read", err, len(view.requests))
	}

	store := &groupPlanningStore{err: groups.ErrGroupNotFound}
	_, err = PlanningGroups(groups.GroupPlanning{Store: store}).Read(ctx, member, groupID)
	if !errors.Is(err, planning.ErrGroupNotFound) || !errors.Is(err, groups.ErrGroupNotFound) {
		t.Errorf("planning inputs of an unknown group: %v, want both ErrGroupNotFound errors", err)
	}

	failure := errors.New("connection refused")
	_, err = PlanningGroups(groups.GroupPlanning{Store: &groupPlanningStore{err: failure}}).Read(ctx, member, groupID)
	if !errors.Is(err, failure) || errors.Is(err, planning.ErrGroupNotFound) || errors.Is(err, planning.ErrAccessDenied) {
		t.Errorf("planning inputs after a storage failure: %v, want the failure alone", err)
	}
}

// The member groups port forwards the actor to groups.GroupPlanning and returns
// its group identifiers, and nothing else.
func TestPlanningMemberGroupsListsTheGroupsOfTheGivenActor(t *testing.T) {
	store := &groupPlanningStore{memberGroups: []string{groupID, "9c1e4a7b-2d3f-4b5a-8e6c-1a2b3c4d5e6f"}}

	got, err := PlanningMemberGroups(groups.GroupPlanning{Store: store}).EligibleGroupIDs(context.Background(),
		planning.Actor{AccountID: "minh", Role: "member", Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, store.memberGroups) || !reflect.DeepEqual(store.memberReads, []string{"minh"}) {
		t.Errorf("groups = %v, store reads = %v; want both identifiers from one read for Minh", got, store.memberReads)
	}
}

func TestPlanningMemberGroupsDoesNotMakeUpAnActiveMemberAndPassesErrorsThrough(t *testing.T) {
	store := &groupPlanningStore{memberGroups: []string{groupID}}
	_, err := PlanningMemberGroups(groups.GroupPlanning{Store: store}).EligibleGroupIDs(context.Background(),
		planning.Actor{AccountID: "minh", Role: "member", Status: "suspended"})
	if !errors.Is(err, groups.ErrAccessDenied) || !errors.Is(err, planning.ErrAccessDenied) || len(store.memberReads) != 0 {
		t.Fatalf("error = %v, store reads = %v; want both access-denied errors and no read", err, store.memberReads)
	}

	failure := errors.New("connection refused")
	store.err = failure
	if _, err := PlanningMemberGroups(groups.GroupPlanning{Store: store}).EligibleGroupIDs(context.Background(),
		planning.Actor{AccountID: "minh", Role: "member", Status: "active"}); !errors.Is(err, failure) {
		t.Fatalf("error = %v, want the storage error", err)
	}
}
