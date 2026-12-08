package planning

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"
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

// ManualMode is the planning mode of every session this capability starts.
const ManualMode = "manual"

var (
	// ErrAccessDenied reports an account that is not an active member.
	ErrAccessDenied = errors.New("the account cannot plan trips")
	// ErrOpenSessionLimit reports a creator who already has the most open
	// sessions.
	ErrOpenSessionLimit = errors.New("the creator has the most open sessions")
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

// InvalidInputError lists every rejected input of a start request.
type InvalidInputError struct{ Issues []FieldIssue }

func (e *InvalidInputError) Error() string { return "the start request has invalid inputs" }

// DayInput is one trip day as the transport decoded it. A part that could not
// be decoded is nil: the transport has already reported it.
type DayInput struct {
	Date           *LocalDate
	OpensAtMinute  *int
	ClosesAtMinute *int
}

// StartRequest is a request to start a Manual Mode session.
type StartRequest struct {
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

// DraftDocument is the stored form of a session's draft, version 1.
type DraftDocument struct {
	V int `json:"v"`
	// Itinerary lists only the dates that have stops. A new session has none.
	Itinerary []DraftDate `json:"itinerary"`
}

// DraftDate is one itinerary date of a DraftDocument.
type DraftDate struct {
	Date string `json:"date"`
}

// NewSession is a session to store, with its start event.
type NewSession struct {
	CreatorID string
	Request   RequestDocument
	Draft     DraftDocument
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

// StartingPlace is the place every trip date begins at.
type StartingPlace struct {
	ID      PlaceID
	NameVI  string
	NameEN  *string
	Outdoor bool
	// Available is true when the active release contains the place.
	Available bool
}

// SessionParticipant is one selected participant of a session.
type SessionParticipant struct {
	ID          ParticipantID
	DisplayName string
	IsCreator   bool
}

// StartedSession is a session as it is returned after the start.
type StartedSession struct {
	ID                  string
	Mode                string
	State               string
	CreatedAt           time.Time
	UpdatedAt           time.Time
	InputRevision       int64
	DraftRevision       int64
	Scope               TripMode
	Days                []TripDay
	StartingPlace       StartingPlace
	IndividualBudgetVnd *int64
	Participants        []SessionParticipant
	// Evaluation is nil when no checked release is active.
	Evaluation *EvaluationResult
}

// SessionStart starts Manual Mode planning sessions.
type SessionStart struct {
	Evaluator Evaluator
	Store     SessionStartStore
}

// Eligible reports whether the actor may plan trips: an active member account.
func Eligible(actor Actor) bool {
	return actor.AccountID != "" && actor.Role == "member" && actor.Status == "active"
}

// placeIDPattern is the form of a stable place identifier.
var placeIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// Start starts a session for the actor. It checks, in order, that the actor is
// an active member, that a checked release is active, the field values, and
// the open-session limit. The session and its start event are stored in one
// transaction and the session is returned with its first evaluation. A release
// that ends between the two leaves the session started with no evaluation.
func (s SessionStart) Start(ctx context.Context, actor Actor, request StartRequest) (StartedSession, error) {
	if !Eligible(actor) {
		return StartedSession{}, ErrAccessDenied
	}
	if s.Store == nil || s.Evaluator.Now == nil {
		return StartedSession{}, errors.New("planning session sources are not configured")
	}
	now := s.Evaluator.Now()
	read, err := s.Evaluator.Evidence.Resolve(ctx, EvidenceRequest{StartPlaceID: request.StartPlaceID})
	if err != nil {
		return StartedSession{}, err
	}
	if issues := startIssues(request, localInstant(now).Date, read); len(issues) > 0 {
		return StartedSession{}, &InvalidInputError{Issues: issues}
	}

	days := tripDays(request.Days)
	stored, err := s.Store.StartSession(ctx, NewSession{
		CreatorID: actor.AccountID,
		Request: RequestDocument{
			V: 1, Days: dayDocuments(days), StartingPlaceID: string(request.StartPlaceID),
			IndividualBudgetVnd: request.IndividualBudgetVnd, ParticipantIDs: []string{actor.AccountID},
		},
		Draft:     DraftDocument{V: 1, Itinerary: []DraftDate{}},
		At:        now,
		OpenLimit: OpenSessionLimit,
	})
	if err != nil {
		return StartedSession{}, err
	}

	creator := ParticipantID(actor.AccountID)
	started := StartedSession{
		ID: stored.ID, Mode: ManualMode, State: "open", CreatedAt: now, UpdatedAt: now,
		InputRevision: 1, DraftRevision: 1, Scope: IndividualTrip, Days: days,
		StartingPlace: StartingPlace{
			ID: request.StartPlaceID, NameVI: read.PlaceNames[request.StartPlaceID].VI, NameEN: read.PlaceNames[request.StartPlaceID].EN,
			Outdoor: read.Facts.Places[request.StartPlaceID].Outdoor, Available: true,
		},
		IndividualBudgetVnd: request.IndividualBudgetVnd,
		Participants:        []SessionParticipant{{ID: creator, DisplayName: stored.CreatorDisplayName, IsCreator: true}},
	}
	budget := Vnd(*request.IndividualBudgetVnd)
	evaluation, err := s.Evaluator.Evaluate(ctx, EvaluationRequest{
		Mode: IndividualTrip, Days: days, StartPlaceID: request.StartPlaceID, Participants: []ParticipantID{creator},
		IndividualBudgetVnd: &budget, CreatorDisplayName: stored.CreatorDisplayName, Language: request.Language,
	})
	switch {
	case errors.Is(err, ErrReleaseUnavailable):
		return started, nil
	case err != nil:
		return StartedSession{}, fmt.Errorf("evaluate the new session: %w", err)
	}
	started.Evaluation = &evaluation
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
	default:
		issues.add("/scope", IssueInvalid)
	}
	dayIssues(issues, request.Days, today)
	if place := request.StartPlaceID; !placeIDPattern.MatchString(string(place)) {
		issues.add("/startingPlaceId", IssueInvalid)
	} else if _, found := read.Facts.Places[place]; !found {
		issues.add("/startingPlaceId", IssueInvalid)
	}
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

// dayIssues checks the trip dates and their windows. A window that runs past
// midnight must end before the next date's window opens.
func dayIssues(issues *issueList, days []DayInput, today LocalDate) {
	if len(days) < 1 || len(days) > MaxTripDays {
		issues.add("/days", IssueInvalid)
	}
	inRange := func(minute *int, low, high int) bool { return minute != nil && *minute >= low && *minute <= high }
	for i, day := range days {
		at := fmt.Sprintf("/days/%d", i)
		if day.Date != nil {
			switch {
			case i == 0 && (day.Date.Before(today) || today.AddDays(MaxDaysAhead).Before(*day.Date)):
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
