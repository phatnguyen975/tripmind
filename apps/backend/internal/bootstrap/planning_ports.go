package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/weather"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// PlanningGroups binds groups.GroupPlanning to the group port of Itinerary
// Planning. The actor passes through unchanged, so the group operation
// authorizes it exactly as it does for the group view. Nothing is cached.
func PlanningGroups(source groups.GroupPlanning) planning.GroupInputsSource {
	return planningGroups{source: source}
}

type planningGroups struct{ source groups.GroupPlanning }

func (p planningGroups) Read(ctx context.Context, actor planning.Actor, groupID string) (planning.GroupInputs, error) {
	inputs, err := p.source.Read(ctx, groups.Actor{AccountID: actor.AccountID, Role: actor.Role, Status: actor.Status}, groupID)
	if err != nil {
		return planning.GroupInputs{}, planningGroupError(err)
	}
	out := planning.GroupInputs{GroupBudgetVnd: inputs.GroupBudgetVnd, Members: make([]planning.GroupMember, len(inputs.Members))}
	for i, member := range inputs.Members {
		out.Members[i] = planning.GroupMember{
			AccountID: member.AccountID, DisplayName: member.DisplayName, Eligible: member.Eligible, PersonalCapVnd: member.PersonalCapVnd,
		}
	}
	return out, nil
}

// PlanningMemberGroups binds groups.GroupPlanning to the member groups port of
// the saved schedule list. The actor passes through unchanged, so the group
// operation authorizes it, and only group identifiers come back.
func PlanningMemberGroups(source groups.GroupPlanning) planning.MemberGroupsSource {
	return planningMemberGroups{source: source}
}

type planningMemberGroups struct{ source groups.GroupPlanning }

func (p planningMemberGroups) EligibleGroupIDs(ctx context.Context, actor planning.Actor) ([]string, error) {
	ids, err := p.source.EligibleGroupIDs(ctx, groups.Actor{AccountID: actor.AccountID, Role: actor.Role, Status: actor.Status})
	if err != nil {
		return nil, planningGroupError(err)
	}
	return ids, nil
}

// PlanningForecasts binds the Open-Meteo client to the forecast port of
// Itinerary Planning.
func PlanningForecasts(client *weather.Client) planning.ForecastSource {
	return planningForecasts{client: client}
}

type planningForecasts struct{ client *weather.Client }

func (p planningForecasts) Forecast(ctx context.Context, latitude, longitude float64) (planning.CellForecast, error) {
	forecast, err := p.client.Forecast(ctx, latitude, longitude)
	if err != nil {
		return planning.CellForecast{}, err
	}
	hours := make(map[planning.LocalHour]int, len(forecast.RainPercent))
	for hour, percent := range forecast.RainPercent {
		date, err := time.Parse(time.DateOnly, hour.Date)
		if err != nil {
			return planning.CellForecast{}, fmt.Errorf("forecast hour date %q: %w", hour.Date, err)
		}
		hours[planning.LocalHour{Date: planning.NewLocalDate(date.Year(), date.Month(), date.Day()), Hour: hour.Hour}] = percent
	}
	return planning.CellForecast{
		Provider:          forecast.Provider,
		RequestedLatitude: forecast.RequestedLatitude, RequestedLongitude: forecast.RequestedLongitude,
		GridLatitude: forecast.GridLatitude, GridLongitude: forecast.GridLongitude,
		RetrievedAt: forecast.RetrievedAt, RainPercent: hours,
	}, nil
}

// PlanningGroupChoices binds groups.GroupTripParticipants to the group reader
// of a planning session start. Membership, eligibility and the group's name
// come only from there.
func PlanningGroupChoices(source groups.GroupTripParticipants) planning.GroupChoicesSource {
	return planningGroupChoices{source: source}
}

type planningGroupChoices struct{ source groups.GroupTripParticipants }

func (p planningGroupChoices) Read(ctx context.Context, actor planning.Actor, groupID string) (planning.GroupChoices, error) {
	participants, err := p.source.Read(ctx, groups.Actor{AccountID: actor.AccountID, Role: actor.Role, Status: actor.Status}, groupID)
	if err != nil {
		return planning.GroupChoices{}, planningGroupError(err)
	}
	// The read succeeded, so the identifier is well formed.
	canonical, _ := groups.CanonicalGroupID(groupID)
	choices := planning.GroupChoices{GroupID: canonical, Name: participants.Name}
	for _, member := range participants.Eligible {
		choices.Eligible = append(choices.Eligible, planning.GroupChoice{AccountID: member.ID, DisplayName: member.DisplayName, IsOrganizer: member.IsOrganizer})
	}
	for _, member := range participants.Unavailable {
		choices.Unavailable = append(choices.Unavailable, planning.GroupChoice{AccountID: member.ID, DisplayName: member.DisplayName})
	}
	return choices, nil
}

// planningGroupError tells planning what a group refusal means without hiding
// the group error: the result matches both with errors.Is. Any other error
// passes through.
func planningGroupError(err error) error {
	switch {
	case errors.Is(err, groups.ErrGroupNotFound):
		return groupRefusal{error: err, meaning: planning.ErrGroupNotFound}
	case errors.Is(err, groups.ErrAccessDenied):
		return groupRefusal{error: err, meaning: planning.ErrAccessDenied}
	}
	return err
}

// groupRefusal is a group error that also is the planning error of the same
// meaning.
type groupRefusal struct {
	error
	meaning error
}

func (e groupRefusal) Unwrap() error        { return e.error }
func (e groupRefusal) Is(target error) bool { return target == e.meaning }
