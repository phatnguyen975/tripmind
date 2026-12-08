package planningapi

import (
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// scheduleResponse is the contract's schedule schema. No field can hold a
// personal cap, so no response carries one.
type scheduleResponse struct {
	ScheduleID            string                        `json:"scheduleId"`
	Mode                  string                        `json:"mode"`
	Scope                 string                        `json:"scope"`
	Group                 *groupRefResponse             `json:"group"`
	CreatorDisplayName    string                        `json:"creatorDisplayName"`
	SavedAt               time.Time                     `json:"savedAt"`
	Release               releaseResponse               `json:"release"`
	Days                  []dayResponse                 `json:"days"`
	StartingPlace         placeRefResponse              `json:"startingPlace"`
	Participants          []scheduleParticipantResponse `json:"participants"`
	Itinerary             []itineraryDayResponse        `json:"itinerary"`
	TotalVnd              int64                         `json:"totalVnd"`
	BudgetAtAcceptanceVnd int64                         `json:"budgetAtAcceptanceVnd"`
	Warnings              []warningResponse             `json:"warnings"`
	// BudgetStatus is null for an individual schedule.
	BudgetStatus any `json:"budgetStatus"`
}

type scheduleParticipantResponse struct {
	ParticipantID string `json:"participantId"`
	DisplayName   string `json:"displayName"`
	EstimateVnd   int64  `json:"estimateVnd"`
}

// scheduleBody maps an accepted schedule to its response. Every list is
// present, never null.
func scheduleBody(schedule planning.Schedule) scheduleResponse {
	response := scheduleResponse{
		ScheduleID: schedule.ID, Mode: schedule.Mode, Scope: string(schedule.Scope), CreatorDisplayName: schedule.CreatorDisplayName,
		SavedAt: schedule.SavedAt.UTC(), Release: releaseResponse{Version: schedule.ReleaseVersion},
		Days:          make([]dayResponse, len(schedule.Days)),
		StartingPlace: placeRef(schedule.StartingPlace),
		Participants:  make([]scheduleParticipantResponse, len(schedule.Participants)),
		Itinerary:     itineraryBody(schedule.Itinerary),
		TotalVnd:      int64(schedule.TotalVnd), BudgetAtAcceptanceVnd: schedule.BudgetAtAcceptanceVnd,
		Warnings: make([]warningResponse, len(schedule.Warnings)),
	}
	if schedule.Group != nil {
		response.Group = &groupRefResponse{GroupID: schedule.Group.ID, Name: schedule.Group.Name}
	}
	for i, day := range schedule.Days {
		response.Days[i] = dayResponse{Date: day.Date.String(), OpensAtMinute: day.OpensAtMinute, ClosesAtMinute: day.ClosesAtMinute}
	}
	for i, participant := range schedule.Participants {
		response.Participants[i] = scheduleParticipantResponse{
			ParticipantID: string(participant.ID), DisplayName: participant.DisplayName, EstimateVnd: int64(participant.EstimateVnd),
		}
	}
	for i, warning := range schedule.Warnings {
		response.Warnings[i] = warningResponse{Code: warning.Code, Message: warning.Message, Date: warning.Date.String(), StopID: warning.StopID}
		if warning.CivilDate != nil {
			civil := warning.CivilDate.String()
			response.Warnings[i].CivilDate = &civil
		}
	}
	return response
}
