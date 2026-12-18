package planningapi

import (
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// scheduleResponse is the contract's schedule schema. No field can hold a
// personal cap, so no response carries one.
type scheduleResponse struct {
	ScheduleID            string                        `json:"scheduleId"`
	Revision              int64                         `json:"revision"`
	SharedEdit            *sharedEditResponse           `json:"sharedEdit,omitempty"`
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
	BudgetStatus *budgetStatusResponse `json:"budgetStatus"`
}

// budgetStatusResponse is the contract's budget status. It names who is over
// the applicable cap and has no field for a cap, its value or its holder.
type budgetStatusResponse struct {
	State                 string   `json:"state"`
	CurrentGroupBudgetVnd int64    `json:"currentGroupBudgetVnd"`
	ExceededLimits        []string `json:"exceededLimits"`
	ParticipantsOverCap   []string `json:"participantsOverCap"`
}

type sharedEditResponse struct {
	Revision int64  `json:"revision"`
	State    string `json:"state"`
}

type scheduleParticipantResponse struct {
	ParticipantID string `json:"participantId"`
	DisplayName   string `json:"displayName"`
	EstimateVnd   int64  `json:"estimateVnd"`
}

// scheduleBody maps an accepted schedule to its response. Every list is
// present, never null.
func scheduleBody(schedule planning.Schedule) scheduleResponse {
	revision := int64(1)
	if schedule.SharedEdit != nil {
		revision = schedule.SharedEdit.Revision
	}
	response := scheduleResponse{
		ScheduleID: schedule.ID, Revision: revision, Mode: schedule.Mode, Scope: string(schedule.Scope), CreatorDisplayName: schedule.CreatorDisplayName,
		SavedAt: schedule.SavedAt.UTC(), Release: releaseResponse{Version: schedule.ReleaseVersion},
		Days:          make([]dayResponse, len(schedule.Days)),
		StartingPlace: placeRef(schedule.StartingPlace),
		Participants:  make([]scheduleParticipantResponse, len(schedule.Participants)),
		Itinerary:     itineraryBody(schedule.Itinerary),
		TotalVnd:      int64(schedule.TotalVnd), BudgetAtAcceptanceVnd: schedule.BudgetAtAcceptanceVnd,
		Warnings: make([]warningResponse, len(schedule.Warnings)),
	}
	if schedule.SharedEdit != nil {
		response.SharedEdit = &sharedEditResponse{
			Revision: schedule.SharedEdit.Revision,
			State:    string(schedule.SharedEdit.State),
		}
	}
	if schedule.Group != nil {
		response.Group = &groupRefResponse{GroupID: schedule.Group.ID, Name: schedule.Group.Name}
	}
	if status := schedule.BudgetStatus; status != nil {
		response.BudgetStatus = budgetStatusBody(*status)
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

// budgetStatusBody maps a budget status to its response. Both lists are present,
// never null.
func budgetStatusBody(status planning.BudgetStatus) *budgetStatusResponse {
	body := &budgetStatusResponse{
		State: string(status.State), CurrentGroupBudgetVnd: status.CurrentGroupBudgetVnd,
		ExceededLimits: make([]string, len(status.ExceededLimits)), ParticipantsOverCap: make([]string, len(status.ParticipantsOverCap)),
	}
	for i, limit := range status.ExceededLimits {
		body.ExceededLimits[i] = string(limit)
	}
	for i, participant := range status.ParticipantsOverCap {
		body.ParticipantsOverCap[i] = string(participant)
	}
	return body
}
