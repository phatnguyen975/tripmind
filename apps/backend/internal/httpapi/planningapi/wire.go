package planningapi

import (
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// sessionResponse is the contract's planning-session schema. Nullable fields
// are pointers and lists are never nil, so each is always present.
type sessionResponse struct {
	*agentRunReferences
	SessionID          string              `json:"sessionId"`
	Mode               string              `json:"mode"`
	State              string              `json:"state"`
	ScheduleID         *string             `json:"scheduleId"`
	CreatedAt          time.Time           `json:"createdAt"`
	UpdatedAt          time.Time           `json:"updatedAt"`
	InputRevision      int64               `json:"inputRevision"`
	Inputs             inputsResponse      `json:"inputs"`
	ParticipantChoices *choicesResponse    `json:"participantChoices"`
	Draft              draftResponse       `json:"draft"`
	EvaluationStatus   string              `json:"evaluationStatus"`
	Evaluation         *evaluationResponse `json:"evaluation"`
}

type agentRunReferences struct {
	CurrentRunID *string `json:"currentRunId"`
	DraftRunID   *string `json:"draftRunId"`
}

type inputsResponse struct {
	Scope               string                `json:"scope"`
	Group               *groupRefResponse     `json:"group"`
	Days                []dayResponse         `json:"days"`
	StartingPlace       placeRefResponse      `json:"startingPlace"`
	IndividualBudgetVnd *int64                `json:"individualBudgetVnd"`
	Participants        []participantResponse `json:"participants"`
}

type groupRefResponse struct {
	GroupID string `json:"groupId"`
	Name    string `json:"name"`
}

// choicesResponse is the contract's participant-choices schema. Its members
// have no field for a cap, an email address or a reason, so none can reach the
// wire.
type choicesResponse struct {
	EligibleMembers    []eligibleMemberResponse    `json:"eligibleMembers"`
	UnavailableMembers []unavailableMemberResponse `json:"unavailableMembers"`
}

type eligibleMemberResponse struct {
	MemberID    string `json:"memberId"`
	DisplayName string `json:"displayName"`
	IsOrganizer bool   `json:"isOrganizer"`
}

type unavailableMemberResponse struct {
	MemberID    string `json:"memberId"`
	DisplayName string `json:"displayName"`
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
	DraftRevision int64                  `json:"draftRevision"`
	Itinerary     []itineraryDayResponse `json:"itinerary"`
}

type itineraryDayResponse struct {
	Date  string         `json:"date"`
	Stops []stopResponse `json:"stops"`
}

type stopResponse struct {
	StopID      string              `json:"stopId"`
	Place       placeRefResponse    `json:"place"`
	StartMinute int                 `json:"startMinute"`
	EndMinute   int                 `json:"endMinute"`
	Selections  []selectionResponse `json:"selections"`
}

type selectionResponse struct {
	ParticipantID string                   `json:"participantId"`
	Options       []selectedOptionResponse `json:"options"`
}

type selectedOptionResponse struct {
	OptionID            string  `json:"optionId"`
	Name                string  `json:"name"`
	Quantity            int64   `json:"quantity,omitempty"`
	PriceVnd            *int64  `json:"priceVnd"`
	VisitChargeRelation *string `json:"visitChargeRelation"`
	Available           bool    `json:"available"`
}

// placeRef maps a checked place as a session names it.
func placeRef(place planning.PlaceView) placeRefResponse {
	indoorOutdoor := "indoor"
	if place.Outdoor {
		indoorOutdoor = "outdoor"
	}
	return placeRefResponse{
		PlaceID: string(place.ID), NameVi: place.NameVI, NameEn: place.NameEN, IndoorOutdoor: indoorOutdoor, Available: place.Available,
	}
}

// itineraryBody maps the draft's stops. Every list is present, never null.
func itineraryBody(itinerary []planning.ItineraryDayView) []itineraryDayResponse {
	days := make([]itineraryDayResponse, len(itinerary))
	for i, day := range itinerary {
		days[i] = itineraryDayResponse{Date: day.Date.String(), Stops: make([]stopResponse, len(day.Stops))}
		for j, stop := range day.Stops {
			response := stopResponse{
				StopID: string(stop.ID), Place: placeRef(stop.Place), StartMinute: stop.StartMinute, EndMinute: stop.EndMinute,
				Selections: make([]selectionResponse, len(stop.Selections)),
			}
			for k, selection := range stop.Selections {
				response.Selections[k] = selectionResponse{ParticipantID: string(selection.ParticipantID), Options: make([]selectedOptionResponse, len(selection.Options))}
				for l, option := range selection.Options {
					response.Selections[k].Options[l] = selectedOptionResponse{
						OptionID: string(option.ID), Name: option.Name, Quantity: option.Quantity, PriceVnd: vndPointer(option.PriceVnd),
						VisitChargeRelation: option.VisitChargeRelation, Available: option.Available,
					}
				}
			}
			days[i].Stops[j] = response
		}
	}
	return days
}

// sessionBody maps a session to its response.
func sessionBody(session planning.Session) sessionResponse {
	days := make([]dayResponse, len(session.Days))
	for i, day := range session.Days {
		days[i] = dayResponse{Date: day.Date.String(), OpensAtMinute: day.OpensAtMinute, ClosesAtMinute: day.ClosesAtMinute}
	}
	participants := make([]participantResponse, len(session.Participants))
	for i, participant := range session.Participants {
		participants[i] = participantResponse{ParticipantID: string(participant.ID), DisplayName: participant.DisplayName, IsCreator: participant.IsCreator}
	}
	response := sessionResponse{
		SessionID: session.ID, Mode: session.Mode, State: session.State, ScheduleID: session.ScheduleID,
		CreatedAt: session.CreatedAt.UTC(), UpdatedAt: session.UpdatedAt.UTC(), InputRevision: session.InputRevision,
		Inputs: inputsResponse{
			Scope: string(session.Scope), Days: days, IndividualBudgetVnd: session.IndividualBudgetVnd, Participants: participants,
			StartingPlace: placeRef(session.StartingPlace),
		},
		Draft:            draftResponse{DraftRevision: session.DraftRevision, Itinerary: itineraryBody(session.Itinerary)},
		EvaluationStatus: session.EvaluationStatus,
	}
	if session.Mode == planning.AgentMode {
		response.agentRunReferences = &agentRunReferences{CurrentRunID: session.CurrentRunID, DraftRunID: session.DraftRunID}
	}
	if session.Group != nil {
		response.Inputs.Group = &groupRefResponse{GroupID: session.Group.ID, Name: session.Group.Name}
	}
	if session.Choices != nil {
		choices := &choicesResponse{
			EligibleMembers:    make([]eligibleMemberResponse, len(session.Choices.Eligible)),
			UnavailableMembers: make([]unavailableMemberResponse, len(session.Choices.Unavailable)),
		}
		for i, member := range session.Choices.Eligible {
			choices.EligibleMembers[i] = eligibleMemberResponse{MemberID: member.AccountID, DisplayName: member.DisplayName, IsOrganizer: member.IsOrganizer}
		}
		for i, member := range session.Choices.Unavailable {
			choices.UnavailableMembers[i] = unavailableMemberResponse{MemberID: member.AccountID, DisplayName: member.DisplayName}
		}
		response.ParticipantChoices = choices
	}
	if session.Evaluation != nil {
		evaluation := evaluationBody(*session.Evaluation, session.InputRevision, session.DraftRevision)
		response.Evaluation = &evaluation
	}
	return response
}
