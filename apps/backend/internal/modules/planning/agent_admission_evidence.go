package planning

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	ErrAgentTripInputs         = errors.New("the trip inputs cannot be used for a new run")
	ErrAgentProfileUnavailable = errors.New("the Agent execution profile is unavailable")
)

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

// AgentAdmissionParty contains the current budget and eligible selections.
// A present participant with a nil cap has no personal spending limit.
type AgentAdmissionParty struct {
	GroupBudgetVnd *int64
	Participants   map[string]*int64
}

// AgentPublicationPins holds the checked release and available yearly calendar
// releases. An uncovered year has no calendar pin.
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

// SpendingLimits are the budget and caps pinned at admission, with travelers
// named by reference. A claim has already rechecked who may take part, and Save
// applies the limits current then.
func (s AgentAdmissionSnapshot) SpendingLimits() AgentSpendingLimits {
	budget := Vnd(s.BudgetVnd)
	limits := AgentSpendingLimits{Mode: s.Scope, BudgetVnd: &budget}
	if s.Scope != GroupTrip {
		return limits
	}
	for _, participant := range s.Participants {
		member := AgentMemberLimit{Ref: participant.Ref, Eligible: true}
		if participant.PersonalCapVnd != nil {
			capVnd := Vnd(*participant.PersonalCapVnd)
			member.CapVnd = &capVnd
		}
		limits.Members = append(limits.Members, member)
	}
	return limits
}

type AgentAdmissionParticipant struct {
	Ref            string `json:"ref"`
	AccountID      string `json:"accountId"`
	PersonalCapVnd *int64 `json:"personalCapVnd"`
}

// NormalizeAgentLanguage applies the request default before building either
// the snapshot or its idempotency identity.
func NormalizeAgentLanguage(language Language) (Language, error) {
	switch language {
	case "", Vietnamese:
		return Vietnamese, nil
	case English:
		return English, nil
	default:
		return "", ErrAgentTripInputs
	}
}

// AgentAdmissionYears returns ascending Ho Chi Minh City civil years to lock,
// including any day reached by an overnight trip window.
func AgentAdmissionYears(request RequestDocument, admittedAt time.Time) ([]int, error) {
	days, err := agentAdmissionDays(request, admittedAt)
	if err != nil {
		return nil, err
	}
	return coveredYears(EvidenceRequest{Days: days}), nil
}

func agentAdmissionDays(request RequestDocument, admittedAt time.Time) ([]TripDay, error) {
	if request.V != 1 || len(request.Days) == 0 || len(request.Days) > MaxTripDays || admittedAt.IsZero() {
		return nil, ErrAgentTripInputs
	}
	inputs := make([]DayInput, 0, len(request.Days))
	for _, day := range request.Days {
		date, err := parseLocalDate(day.Date)
		if err != nil {
			return nil, ErrAgentTripInputs
		}
		inputs = append(inputs, DayInput{Date: &date, OpensAtMinute: &day.OpensAtMinute, ClosesAtMinute: &day.ClosesAtMinute})
	}
	issues := issueList{seen: map[string]bool{}}
	dayIssues(&issues, inputs, localInstant(admittedAt).Date, nil)
	if len(issues.items) != 0 {
		return nil, ErrAgentTripInputs
	}
	return tripDays(inputs), nil
}

// BuildAgentAdmissionSnapshot uses the freshly locked workspace and evidence.
// It owns validation and copying, and performs no database or provider I/O.
func BuildAgentAdmissionSnapshot(source AgentAdmissionSource) (AgentAdmissionSnapshot, error) {
	session := source.Session
	if source.InputRevision <= 0 || source.InputRevision != session.InputRevision {
		return AgentAdmissionSnapshot{}, ErrRevisionStale
	}
	if strings.TrimSpace(source.ProfileVersion) == "" {
		return AgentAdmissionSnapshot{}, ErrAgentProfileUnavailable
	}
	if source.Publications.CheckedReleaseID == "" {
		return AgentAdmissionSnapshot{}, ErrReleaseUnavailable
	}
	if !source.Publications.StartingPlaceAvailable {
		return AgentAdmissionSnapshot{}, ErrAgentTripInputs
	}
	if _, err := agentAdmissionDays(session.Request, source.AdmittedAt); err != nil {
		return AgentAdmissionSnapshot{}, err
	}
	language, err := NormalizeAgentLanguage(source.Language)
	if err != nil {
		return AgentAdmissionSnapshot{}, err
	}
	participants, err := agentAdmissionParticipants(session, source.Party)
	if err != nil {
		return AgentAdmissionSnapshot{}, err
	}
	scope, budget := IndividualTrip, session.Request.IndividualBudgetVnd
	if session.GroupID != nil {
		scope, budget = GroupTrip, source.Party.GroupBudgetVnd
		if budget == nil {
			return AgentAdmissionSnapshot{}, ErrGroupBudgetRequired
		}
	}
	if budget == nil || *budget < MinBudgetVnd || *budget > MaxBudgetVnd {
		return AgentAdmissionSnapshot{}, ErrAgentTripInputs
	}
	return AgentAdmissionSnapshot{
		V: 1, InputRevision: source.InputRevision, Language: language, ProfileVersion: source.ProfileVersion,
		AdmittedAt: source.AdmittedAt.UTC(), Scope: scope, Days: slices.Clone(session.Request.Days),
		StartingPlaceID: session.Request.StartingPlaceID, BudgetVnd: *budget, Participants: participants,
	}, nil
}

func agentAdmissionParticipants(session SessionRecord, party AgentAdmissionParty) ([]AgentAdmissionParticipant, error) {
	selected := session.Request.ParticipantIDs
	if len(selected) == 0 || (session.GroupID == nil && (len(selected) != 1 || selected[0] != session.CreatorID)) {
		return nil, ErrAgentTripInputs
	}
	participants := make([]AgentAdmissionParticipant, 0, len(selected))
	seen := make(map[string]bool, len(selected))
	for i, account := range selected {
		capVnd, eligible := party.Participants[account]
		if account == "" || seen[account] || !eligible {
			return nil, ErrAgentTripInputs
		}
		seen[account] = true
		var personalCap *int64
		if capVnd != nil && session.GroupID != nil {
			capCopy := *capVnd
			personalCap = &capCopy
		}
		participants = append(participants, AgentAdmissionParticipant{
			Ref: "traveler-" + strconv.Itoa(i+1), AccountID: account, PersonalCapVnd: personalCap,
		})
	}
	return participants, nil
}
