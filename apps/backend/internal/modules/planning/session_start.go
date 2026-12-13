package planning

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

const (
	// OpenSessionLimit is the most open sessions one creator can have.
	OpenSessionLimit = 20
	// MinBudgetVnd and MaxBudgetVnd bound an individual budget.
	MinBudgetVnd = 1_000
	MaxBudgetVnd = 1_000_000_000
	// MaxTripDays is the most dates one trip covers.
	MaxTripDays = 7
	// MaxDaysAhead is how far after today the first trip date can be.
	MaxDaysAhead = 365
)

const (
	ManualMode = "manual"
	AgentMode  = "agent"
)

func sessionMode(mode string) string {
	if mode == "" {
		return ManualMode
	}
	return mode
}

var (
	// ErrAccessDenied reports an account that is not an active member.
	ErrAccessDenied = errors.New("the account cannot plan trips")
	// ErrOpenSessionLimit reports a creator who already has the most open
	// sessions.
	ErrOpenSessionLimit = errors.New("the creator has the most open sessions")
	// ErrGroupNotFound reports a group the actor cannot see: it does not
	// exist or the actor is not a member. The two are one error so no caller
	// can tell them apart.
	ErrGroupNotFound = errors.New("group not found")
	// ErrGroupBudgetRequired reports a group that has no group budget.
	ErrGroupBudgetRequired = errors.New("the group has no budget")
)

// Field issue codes of an invalid start.
const (
	IssueRequired = "required"
	IssueInvalid  = "invalid"
)

// FieldIssue is one rejected input of a start request.
type FieldIssue struct {
	// Pointer is the JSON Pointer of the field in the request body.
	Pointer string
	// Code is IssueRequired or IssueInvalid.
	Code string
}

// InvalidInputError lists every rejected input of a request.
type InvalidInputError struct{ Issues []FieldIssue }

func (e *InvalidInputError) Error() string { return "the request has invalid inputs" }

// DayInput is one trip day as the transport decoded it. A part that could not
// be decoded is nil: the transport has already reported it.
type DayInput struct {
	Date           *LocalDate
	OpensAtMinute  *int
	ClosesAtMinute *int
}

// StartRequest opens a planning workspace. An omitted mode defaults to manual.
type StartRequest struct {
	Mode string
	// Scope is the scope as sent: "individual" or "group".
	Scope string
	// GroupID is the group as sent, or nil when none was sent.
	GroupID *string
	// Days are the trip days as sent, in order.
	Days []DayInput
	// StartPlaceID is the starting place as sent.
	StartPlaceID PlaceID
	// IndividualBudgetVnd is the budget as sent, or nil when none was sent.
	IndividualBudgetVnd *int64
	// Language selects the language of the evaluation's messages.
	Language Language
	// Issues are the inputs the transport could not decode.
	Issues []FieldIssue
}

// RequestDocument is the stored form of a session's trip inputs, version 1.
type RequestDocument struct {
	V                   int           `json:"v"`
	Days                []DayDocument `json:"days"`
	StartingPlaceID     string        `json:"startingPlaceId"`
	IndividualBudgetVnd *int64        `json:"individualBudgetVnd"`
	ParticipantIDs      []string      `json:"participantIds"`
}

// DayDocument is one trip day of a RequestDocument.
type DayDocument struct {
	Date           string `json:"date"`
	OpensAtMinute  int    `json:"opensAtMinute"`
	ClosesAtMinute int    `json:"closesAtMinute"`
}

// MaxQuantity is the most units of one option the public interfaces represent.
const MaxQuantity = int64(domain.MaxAmountVnd)

// Versions of a stored draft. Manual Mode writes unit option IDs. Agent Mode
// writes quantities and the provenance of its agent material.
const (
	unitDraftVersion  = 1
	agentDraftVersion = 2
)

// DraftDocument is the stored form of a session's draft.
type DraftDocument struct {
	V int `json:"v"`
	// Provenance names the agent material of an Agent Mode draft, or is nil
	// when the draft holds none.
	Provenance *DraftProvenance `json:"provenance,omitempty"`
	// Itinerary lists only the dates that have stops. A new session has none.
	Itinerary []DraftDate `json:"itinerary"`
}

// DraftDate is one itinerary date of a DraftDocument.
type DraftDate struct {
	Date  string      `json:"date"`
	Stops []DraftStop `json:"stops"`
}

// DraftStop is one stop of a DraftDate. Selections are ordered lists, so the
// stored form is deterministic.
type DraftStop struct {
	StopID      string           `json:"stopId"`
	PlaceID     string           `json:"placeId"`
	StartMinute int              `json:"startMinute"`
	EndMinute   int              `json:"endMinute"`
	Selections  []DraftSelection `json:"selections"`
}

// DraftSelection is the options one participant selected at a stop. Version 1
// holds OptionIDs and version 2 holds Options; Selected reads either.
type DraftSelection struct {
	ParticipantID string        `json:"participantId"`
	OptionIDs     []string      `json:"optionIds,omitzero"`
	Options       []DraftOption `json:"options,omitzero"`
}

// DraftOption is a selected option in whole units.
type DraftOption struct {
	OptionID string `json:"optionId"`
	Quantity int64  `json:"quantity"`
}

// DraftProvenance names the run, the confirmed selection and the result that
// supplied the agent material of a draft.
type DraftProvenance struct {
	RunID             string `json:"runId"`
	SelectionRevision int64  `json:"selectionRevision"`
	ResultRevision    int64  `json:"resultRevision"`
}

// Selected lists the selected options in order. An option ID of version 1 is
// one unit.
func (s DraftSelection) Selected() []DraftOption {
	if s.Options != nil {
		return s.Options
	}
	selected := make([]DraftOption, len(s.OptionIDs))
	for i, id := range s.OptionIDs {
		selected[i] = DraftOption{OptionID: id, Quantity: 1}
	}
	return selected
}

// GroupChoice is one member a group trip can or cannot select.
type GroupChoice struct {
	AccountID   string
	DisplayName string
	IsOrganizer bool
}

// GroupChoices are the group a trip is for and the members it can select from,
// read for one of the group's members.
type GroupChoices struct {
	// GroupID is the canonical (lower-case) group identifier.
	GroupID string
	Name    string
	// Eligible are the currently active members, the organizer first and the
	// rest in join order. A new session selects all of them.
	Eligible []GroupChoice
	// Unavailable are the other members, in join order.
	Unavailable []GroupChoice
}

// GroupChoicesSource reads a group's name, membership and eligibility for one
// of its members. It is bound to groups.GroupTripParticipants and returns
// ErrGroupNotFound for a group the actor does not belong to, a missing group
// and a malformed identifier alike.
type GroupChoicesSource interface {
	Read(ctx context.Context, actor Actor, groupID string) (GroupChoices, error)
}

// NewSession is a session to store, with its start event.
type NewSession struct {
	Mode      string
	CreatorID string
	// GroupID is the group of a group session, or nil.
	GroupID *string
	Request RequestDocument
	Draft   DraftDocument
	// At is the creation and update time, and the time of the start event.
	At time.Time
	// OpenLimit is the most open sessions the creator can have.
	OpenLimit int
}

// StoredSession is a stored session.
type StoredSession struct {
	ID string
	// CreatorDisplayName is the creator's display name at the start.
	CreatorDisplayName string
}

// SessionStartStore stores a new session. It is bound to the PostgreSQL
// adapter.
type SessionStartStore interface {
	// StartSession rechecks under a lock that the creator is still an active
	// member, and returns ErrAccessDenied otherwise. It returns
	// ErrOpenSessionLimit when the creator has OpenLimit open sessions. The
	// session and its planning_started event are written in one transaction.
	StartSession(ctx context.Context, session NewSession) (StoredSession, error)
}

// PlaceView is a checked place as a session names it.
type PlaceView struct {
	ID      PlaceID
	NameVI  string
	NameEN  *string
	Outdoor bool
	// Available is true when the active release contains the place. Otherwise
	// the facts come from the most recently published release that does.
	Available bool
}

// StartingPlace is the place every trip date begins at.
type StartingPlace = PlaceView

// SelectedOptionView is an option selected for one participant at a stop.
type SelectedOptionView struct {
	ID   OptionID
	Name string
	// Quantity is the selected units in an Agent Mode session, and 0 where
	// units are not shown.
	Quantity int64
	// PriceVnd and VisitChargeRelation are nil for an option the active
	// release no longer contains.
	PriceVnd            *Vnd
	VisitChargeRelation *string
	Available           bool
}

// SelectionView is the options of one participant at a stop.
type SelectionView struct {
	ParticipantID ParticipantID
	Options       []SelectedOptionView
}

// StopView is one stop of a session's draft.
type StopView struct {
	ID          StopID
	Place       PlaceView
	StartMinute int
	EndMinute   int
	Selections  []SelectionView
}

// ItineraryDayView is the stops of one itinerary date in visit order.
type ItineraryDayView struct {
	Date  LocalDate
	Stops []StopView
}

// SessionParticipant is one selected participant of a session.
type SessionParticipant struct {
	ID          ParticipantID
	DisplayName string
	IsCreator   bool
}

// StartedGroup is the group of a started session.
type StartedGroup struct {
	ID   string
	Name string
}

// StartedSession is a session as it is returned after the start.
type StartedSession = Session

// Session is a planning session as its creator reads it.
type Session struct {
	ID    string
	Mode  string
	State string
	// ScheduleID is the saved schedule of a saved session, or nil.
	ScheduleID    *string
	CurrentRunID  *string
	DraftRunID    *string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	InputRevision int64
	DraftRevision int64
	// Itinerary lists only the dates that have stops, in date order.
	Itinerary []ItineraryDayView
	Scope     TripMode
	// Group is the group of a group session, or nil.
	Group               *StartedGroup
	Days                []TripDay
	StartingPlace       StartingPlace
	IndividualBudgetVnd *int64
	Participants        []SessionParticipant
	// Choices are the members a group session can select from, or nil for an
	// individual session.
	Choices *GroupChoices
	// EvaluationStatus is EvaluationAvailable, EvaluationUnavailable or
	// EvaluationClosed. Evaluation is set only for the first.
	EvaluationStatus string
	// Evaluation is nil when no checked release is active or the session is
	// not open.
	Evaluation *EvaluationResult
}

// SessionStart opens a private planning workspace without admitting a run.
type SessionStart struct {
	AgentModeEnabled bool
	Evaluator        Evaluator
	Store            SessionStartStore
	// Choices reads the members of the group of a group session.
	Choices GroupChoicesSource
}

// Eligible reports whether the actor may plan trips: an active member account.
func Eligible(actor Actor) bool {
	return actor.AccountID != "" && actor.Role == "member" && actor.Status == "active"
}

// placeIDPattern is the form of a stable place identifier.
var placeIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// groupIDPattern is the hyphenated 8-4-4-4-12 form of a group identifier.
var groupIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Start starts a session for the actor. It checks, in order, that the actor is
// an active member, the actor's membership of the group of a group session, that
// a checked release is active, the field values, that the group has a budget,
// and the open-session limit. The session and its start event are stored in one
// transaction and the session is returned with its first evaluation. A release
// that ends between the two leaves the session started with no evaluation.
func (s SessionStart) Start(ctx context.Context, actor Actor, request StartRequest) (StartedSession, error) {
	if !Eligible(actor) {
		return StartedSession{}, ErrAccessDenied
	}
	if s.Store == nil || s.Evaluator.Now == nil || s.Evaluator.Groups == nil {
		return StartedSession{}, errors.New("planning session sources are not configured")
	}
	// The group is looked up before anything else, so a group the actor cannot
	// see is answered the same whatever else is wrong with the request.
	var choices *GroupChoices
	if request.Scope == string(GroupTrip) && request.GroupID != nil && groupIDPattern.MatchString(*request.GroupID) {
		if s.Choices == nil {
			return StartedSession{}, errors.New("planning group source is not configured")
		}
		read, err := s.Choices.Read(ctx, actor, *request.GroupID)
		if err != nil {
			return StartedSession{}, err
		}
		choices = &read
	}

	now := s.Evaluator.Now()
	read, err := s.Evaluator.Evidence.Resolve(ctx, EvidenceRequest{StartPlaceID: request.StartPlaceID})
	if err != nil {
		return StartedSession{}, err
	}
	mode := sessionMode(request.Mode)
	if mode != ManualMode && (mode != AgentMode || !s.AgentModeEnabled) {
		request.Issues = append(request.Issues, FieldIssue{Pointer: "/mode", Code: IssueInvalid})
	}
	if issues := startIssues(request, localInstant(now).Date, read); len(issues) > 0 {
		return StartedSession{}, &InvalidInputError{Issues: issues}
	}
	if choices != nil {
		inputs, err := s.Evaluator.Groups.Read(ctx, actor, choices.GroupID)
		if err != nil {
			return StartedSession{}, err
		}
		if inputs.GroupBudgetVnd == nil {
			return StartedSession{}, ErrGroupBudgetRequired
		}
	}

	days := tripDays(request.Days)
	started := StartedSession{
		EvaluationStatus: EvaluationUnavailable,
		Mode:             mode, State: "open", CreatedAt: now, UpdatedAt: now, InputRevision: 1, DraftRevision: 1,
		Scope: IndividualTrip, Days: days,
		StartingPlace: StartingPlace{
			ID: request.StartPlaceID, NameVI: read.PlaceNames[request.StartPlaceID].VI, NameEN: read.PlaceNames[request.StartPlaceID].EN,
			Outdoor: read.Facts.Places[request.StartPlaceID].Outdoor, Available: true,
		},
	}
	session := NewSession{
		Mode:      mode,
		CreatorID: actor.AccountID,
		Request:   RequestDocument{V: 1, Days: dayDocuments(days), StartingPlaceID: string(request.StartPlaceID)},
		Draft:     DraftDocument{V: 1, Itinerary: []DraftDate{}},
		At:        now, OpenLimit: OpenSessionLimit,
	}
	evaluation := EvaluationRequest{Mode: IndividualTrip, Days: days, StartPlaceID: request.StartPlaceID, Language: request.Language}
	creator := ParticipantID(actor.AccountID)
	if choices != nil {
		started.Scope, started.Group, started.Choices = GroupTrip, &StartedGroup{ID: choices.GroupID, Name: choices.Name}, choices
		session.GroupID = &choices.GroupID
		evaluation.Mode, evaluation.GroupID, evaluation.Actor = GroupTrip, choices.GroupID, actor
		for _, member := range choices.Eligible {
			started.Participants = append(started.Participants, SessionParticipant{
				ID: ParticipantID(member.AccountID), DisplayName: member.DisplayName, IsCreator: member.AccountID == actor.AccountID,
			})
			session.Request.ParticipantIDs = append(session.Request.ParticipantIDs, member.AccountID)
			evaluation.Participants = append(evaluation.Participants, ParticipantID(member.AccountID))
		}
	} else {
		budget := Vnd(*request.IndividualBudgetVnd)
		started.IndividualBudgetVnd, session.Request.IndividualBudgetVnd = request.IndividualBudgetVnd, request.IndividualBudgetVnd
		session.Request.ParticipantIDs = []string{actor.AccountID}
		evaluation.Participants, evaluation.IndividualBudgetVnd = []ParticipantID{creator}, &budget
	}

	stored, err := s.Store.StartSession(ctx, session)
	if err != nil {
		return StartedSession{}, err
	}
	started.ID = stored.ID
	if choices == nil {
		started.Participants = []SessionParticipant{{ID: creator, DisplayName: stored.CreatorDisplayName, IsCreator: true}}
		evaluation.CreatorDisplayName = stored.CreatorDisplayName
	}
	result, err := s.Evaluator.Evaluate(ctx, evaluation)
	switch {
	case errors.Is(err, ErrReleaseUnavailable):
		return started, nil
	case err != nil:
		return StartedSession{}, fmt.Errorf("evaluate the new session: %w", err)
	}
	started.Evaluation, started.EvaluationStatus = &result, EvaluationAvailable
	return started, nil
}

// issueList collects field issues, keeping the first one of each field.
type issueList struct {
	items []FieldIssue
	seen  map[string]bool
}

func (l *issueList) add(pointer, code string) {
	if l.seen[pointer] {
		return
	}
	l.seen[pointer] = true
	l.items = append(l.items, FieldIssue{Pointer: pointer, Code: code})
}

// startIssues checks the values of a start request. The issues the transport
// found come first. A part the transport could not decode is not checked again.
func startIssues(request StartRequest, today LocalDate, read EvidenceResult) []FieldIssue {
	issues := &issueList{seen: map[string]bool{}}
	for _, issue := range request.Issues {
		issues.add(issue.Pointer, issue.Code)
	}

	switch request.Scope {
	case string(IndividualTrip):
		if request.GroupID != nil {
			issues.add("/groupId", IssueInvalid)
		}
	case string(GroupTrip):
		switch {
		case request.GroupID == nil:
			issues.add("/groupId", IssueRequired)
		case !groupIDPattern.MatchString(*request.GroupID):
			issues.add("/groupId", IssueInvalid)
		}
		if request.IndividualBudgetVnd != nil {
			issues.add("/individualBudgetVnd", IssueInvalid)
		}
	default:
		issues.add("/scope", IssueInvalid)
	}
	dayIssues(issues, request.Days, today, nil)
	startPlaceIssue(issues, request.StartPlaceID, read)
	if request.Scope == string(IndividualTrip) {
		switch budget := request.IndividualBudgetVnd; {
		case budget == nil:
			issues.add("/individualBudgetVnd", IssueRequired)
		case *budget < MinBudgetVnd || *budget > MaxBudgetVnd:
			issues.add("/individualBudgetVnd", IssueInvalid)
		}
	}
	return issues.items
}

// startPlaceIssue checks that the starting place is a stable identifier of a
// place in the active release.
func startPlaceIssue(issues *issueList, place PlaceID, read EvidenceResult) {
	if !placeIDPattern.MatchString(string(place)) {
		issues.add("/startingPlaceId", IssueInvalid)
	} else if _, found := read.Facts.Places[place]; !found {
		issues.add("/startingPlaceId", IssueInvalid)
	}
}

// dayIssues checks the trip dates and their windows. A window that runs past
// midnight must end before the next date's window opens. The first date must be
// from today to MaxDaysAhead days ahead, unless it is the first date the session
// already has (stored), as when only a window changes.
func dayIssues(issues *issueList, days []DayInput, today LocalDate, stored *LocalDate) {
	if len(days) < 1 || len(days) > MaxTripDays {
		issues.add("/days", IssueInvalid)
	}
	inRange := func(minute *int, low, high int) bool { return minute != nil && *minute >= low && *minute <= high }
	for i, day := range days {
		at := fmt.Sprintf("/days/%d", i)
		if day.Date != nil {
			switch {
			case i == 0 && (stored == nil || *day.Date != *stored) && (day.Date.Before(today) || today.AddDays(MaxDaysAhead).Before(*day.Date)):
				issues.add(at+"/date", IssueInvalid)
			case i > 0 && days[i-1].Date != nil && *day.Date != days[i-1].Date.AddDays(1):
				issues.add(at+"/date", IssueInvalid)
			}
		}
		opensOK, closesOK := inRange(day.OpensAtMinute, 0, 1439), inRange(day.ClosesAtMinute, 1, 2880)
		if day.OpensAtMinute != nil && !opensOK {
			issues.add(at+"/opensAtMinute", IssueInvalid)
		}
		if day.ClosesAtMinute != nil && !closesOK {
			issues.add(at+"/closesAtMinute", IssueInvalid)
		}
		if opensOK && closesOK && (*day.ClosesAtMinute <= *day.OpensAtMinute || *day.ClosesAtMinute-*day.OpensAtMinute > minutesPerDay) {
			issues.add(at+"/closesAtMinute", IssueInvalid)
		}
		if i+1 < len(days) && closesOK && day.Date != nil && days[i+1].Date != nil && *days[i+1].Date == day.Date.AddDays(1) &&
			inRange(days[i+1].OpensAtMinute, 0, 1439) && *day.ClosesAtMinute > minutesPerDay+*days[i+1].OpensAtMinute {
			issues.add(at+"/closesAtMinute", IssueInvalid)
		}
	}
}

const minutesPerDay = 1440

// tripDays converts days that passed every check.
func tripDays(days []DayInput) []TripDay {
	out := make([]TripDay, len(days))
	for i, day := range days {
		out[i] = TripDay{Date: *day.Date, OpensAtMinute: *day.OpensAtMinute, ClosesAtMinute: *day.ClosesAtMinute}
	}
	return out
}

func dayDocuments(days []TripDay) []DayDocument {
	out := make([]DayDocument, len(days))
	for i, day := range days {
		out[i] = DayDocument{Date: day.Date.String(), OpensAtMinute: day.OpensAtMinute, ClosesAtMinute: day.ClosesAtMinute}
	}
	return out
}
