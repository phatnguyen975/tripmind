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
}

func (s *groupPlanningStore) PlanningInputsForMember(_ context.Context, groupID, accountID string) (groups.PlanningInputs, error) {
	s.requests = append(s.requests, groupID+"/"+accountID)
	return s.inputs, s.err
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
