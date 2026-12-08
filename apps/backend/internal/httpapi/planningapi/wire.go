package planningapi

import (
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// sessionResponse is the contract's planning-session schema. Nullable fields
// are pointers and lists are never nil, so each is always present.
type sessionResponse struct {
	SessionID          string              `json:"sessionId"`
	Mode               string              `json:"mode"`
	State              string              `json:"state"`
	ScheduleID         *string             `json:"scheduleId"`
	CreatedAt          time.Time           `json:"createdAt"`
	UpdatedAt          time.Time           `json:"updatedAt"`
	InputRevision      int64               `json:"inputRevision"`
	Inputs             inputsResponse      `json:"inputs"`
	ParticipantChoices *struct{}           `json:"participantChoices"`
	Draft              draftResponse       `json:"draft"`
	EvaluationStatus   string              `json:"evaluationStatus"`
	Evaluation         *evaluationResponse `json:"evaluation"`
}

type inputsResponse struct {
	Scope               string                `json:"scope"`
	Group               *struct{}             `json:"group"`
	Days                []dayResponse         `json:"days"`
	StartingPlace       placeRefResponse      `json:"startingPlace"`
	IndividualBudgetVnd *int64                `json:"individualBudgetVnd"`
	Participants        []participantResponse `json:"participants"`
}

type dayResponse struct {
	Date           string `json:"date"`
	OpensAtMinute  int    `json:"opensAtMinute"`
	ClosesAtMinute int    `json:"closesAtMinute"`
}

type placeRefResponse struct {
	PlaceID       string  `json:"placeId"`
	NameVi        string  `json:"nameVi"`
	NameEn        *string `json:"nameEn"`
	IndoorOutdoor string  `json:"indoorOutdoor"`
	Available     bool    `json:"available"`
}

type participantResponse struct {
	ParticipantID string `json:"participantId"`
	DisplayName   string `json:"displayName"`
	IsCreator     bool   `json:"isCreator"`
}

type draftResponse struct {
	DraftRevision int64      `json:"draftRevision"`
	Itinerary     []struct{} `json:"itinerary"`
}

// sessionBody maps a started session to its response.
func sessionBody(started planning.StartedSession) sessionResponse {
	days := make([]dayResponse, len(started.Days))
	for i, day := range started.Days {
		days[i] = dayResponse{Date: day.Date.String(), OpensAtMinute: day.OpensAtMinute, ClosesAtMinute: day.ClosesAtMinute}
	}
	participants := make([]participantResponse, len(started.Participants))
	for i, participant := range started.Participants {
		participants[i] = participantResponse{ParticipantID: string(participant.ID), DisplayName: participant.DisplayName, IsCreator: participant.IsCreator}
	}
	place := started.StartingPlace
	indoorOutdoor := "indoor"
	if place.Outdoor {
		indoorOutdoor = "outdoor"
	}
	response := sessionResponse{
		SessionID: started.ID, Mode: started.Mode, State: started.State,
		CreatedAt: started.CreatedAt.UTC(), UpdatedAt: started.UpdatedAt.UTC(), InputRevision: started.InputRevision,
		Inputs: inputsResponse{
			Scope: string(started.Scope), Days: days, IndividualBudgetVnd: started.IndividualBudgetVnd, Participants: participants,
			StartingPlace: placeRefResponse{
				PlaceID: string(place.ID), NameVi: place.NameVI, NameEn: place.NameEN, IndoorOutdoor: indoorOutdoor, Available: place.Available,
			},
		},
		Draft:            draftResponse{DraftRevision: started.DraftRevision, Itinerary: []struct{}{}},
		EvaluationStatus: "unavailable",
	}
	if started.Evaluation != nil {
		response.EvaluationStatus = "available"
		evaluation := evaluationBody(*started.Evaluation, started.InputRevision, started.DraftRevision)
		response.Evaluation = &evaluation
	}
	return response
}
