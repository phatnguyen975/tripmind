package planning

import "time"

// AgentAdmissionSource holds facts collected for one admission transaction.
type AgentAdmissionSource struct {
	Session        SessionRecord
	Party          AgentAdmissionParty
	Publications   AgentPublicationPins
	InputRevision  int64
	Language       Language
	ProfileVersion string
	AdmittedAt     time.Time
}

type AgentAdmissionParty struct {
	GroupBudgetVnd *int64
	Participants   map[string]*int64
}

type AgentPublicationPins struct {
	CheckedReleaseID       string
	StartingPlaceAvailable bool
	Calendars              []AgentCalendarPin
}

type AgentCalendarPin struct {
	Year      int
	ReleaseID string
}

// AgentAdmissionSnapshot is internal persisted evidence. Account IDs and
// personal caps are restricted to the selected participants in this document.
type AgentAdmissionSnapshot struct {
	V               int                         `json:"v"`
	InputRevision   int64                       `json:"inputRevision"`
	Language        Language                    `json:"language"`
	ProfileVersion  string                      `json:"modelProfileVersion"`
	AdmittedAt      time.Time                   `json:"admittedAt"`
	Scope           TripMode                    `json:"scope"`
	Days            []DayDocument               `json:"days"`
	StartingPlaceID string                      `json:"startingPlaceId"`
	BudgetVnd       int64                       `json:"budgetVnd"`
	Participants    []AgentAdmissionParticipant `json:"participants"`
}

type AgentAdmissionParticipant struct {
	Ref            string `json:"ref"`
	AccountID      string `json:"accountId"`
	PersonalCapVnd *int64 `json:"personalCapVnd"`
}

func BuildAgentAdmissionSnapshot(source AgentAdmissionSource) (AgentAdmissionSnapshot, error) {
	return AgentAdmissionSnapshot{}, nil
}
