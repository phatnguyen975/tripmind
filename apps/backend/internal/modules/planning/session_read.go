package planning

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

// Session states.
const (
	StateOpen      = "open"
	StateSaved     = "saved"
	StateCancelled = "cancelled"
)

// Evaluation statuses of a session as it is returned.
const (
	// EvaluationAvailable means the session carries a current evaluation.
	EvaluationAvailable = "available"
	// EvaluationUnavailable means no checked release is active.
	EvaluationUnavailable = "unavailable"
	// EvaluationClosed means the session is not open.
	EvaluationClosed = "closed"
)

// ErrSessionNotFound reports a session that does not exist or belongs to
// another creator. The two are one error so no caller can tell them apart.
var ErrSessionNotFound = errors.New("planning session not found")

// SessionClosedError reports an operation on a session that is not open.
type SessionClosedError struct {
	// State is StateSaved or StateCancelled.
	State string
	// ScheduleID is the saved schedule, or nil when the session was cancelled.
	ScheduleID *string
}

func (e *SessionClosedError) Error() string { return "the planning session is " + e.State }

// SessionRecord is a stored session as its creator reads it.
type SessionRecord struct {
	Mode         string
	CurrentRunID *string
	DraftRunID   *string
	ID           string
	CreatorID    string
	// CreatorDisplayName is the creator's current display name.
	CreatorDisplayName string
	// GroupID is the group of a group session, or nil.
	GroupID *string
	State   string
	// ScheduleID is the saved schedule of a saved session, or nil.
	ScheduleID    *string
	InputRevision int64
	DraftRevision int64
	Request       RequestDocument
	Draft         DraftDocument
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// ListPosition is the position of the last session on a page: its update time
// and identifier.
type ListPosition struct {
	UpdatedAt time.Time
	ID        string
}

// SessionListItem is one open session of a creator's list as stored.
type SessionListItem struct {
	Mode string
	ID   string
	// Group is the group of a group session, or nil.
	Group     *StartedGroup
	StartDate string
	EndDate   string
	UpdatedAt time.Time
}

// SessionStore reads and closes a creator's sessions. It is bound to the
// PostgreSQL adapter. Every method is scoped by the creator, so a session of
// another creator is never found.
type SessionStore interface {
	// FindSession returns the creator's session, or ErrSessionNotFound.
	FindSession(ctx context.Context, creatorID, sessionID string) (SessionRecord, error)
	// ListOpenSessions returns up to limit of the creator's open sessions after
	// the position, most recently updated first and then by identifier.
	ListOpenSessions(ctx context.Context, creatorID string, after *ListPosition, limit int) ([]SessionListItem, error)
	// CancelSession cancels the creator's open session in one conditional
	// update and returns it. It returns ErrSessionNotFound, or a
	// *SessionClosedError for a session that is not open.
	CancelSession(ctx context.Context, creatorID, sessionID string, at time.Time) (SessionRecord, error)
	// EditSession applies an accepted change in one transaction: a single
	// conditional update on the revision the client edited, the event of the
	// change and, when it has violations, the violations event of the new
	// revision pair. It returns the updated session. It returns
	// ErrSessionNotFound, a *SessionClosedError for a session that is not
	// open, or ErrRevisionStale with the current record.
	EditSession(ctx context.Context, edit SessionEdit) (SessionRecord, error)
}

// Page size bounds of the session list.
const (
	DefaultListLimit = 20
	MinListLimit     = 1
	MaxListLimit     = 50
)

// ListQuery selects a page of the creator's open sessions.
type ListQuery struct {
	Limit int
	// After is the position the previous page ended at, or nil for the first
	// page.
	After *ListPosition
}

// SessionSummary is one open session of the list.
type SessionSummary struct {
	ID        string
	Mode      string
	Scope     TripMode
	Group     *StartedGroup
	StartDate LocalDate
	EndDate   LocalDate
	UpdatedAt time.Time
}

// SessionPage is one page of the list.
type SessionPage struct {
	Items []SessionSummary
	// NextCursor is empty on the last page.
	NextCursor string
}

// SessionEvaluation is the evaluation of a session with the revisions it was
// calculated for.
type SessionEvaluation struct {
	Result        EvaluationResult
	InputRevision int64
	DraftRevision int64
}

// Sessions reads, evaluates and cancels a creator's planning sessions.
type Sessions struct {
	Evaluator Evaluator
	Store     SessionStore
	// Choices reads the members of the group of a group session.
	Choices GroupChoicesSource
	// NewStopID makes the identity of a new stop. It defaults to a random
	// version 4 UUID.
	NewStopID func() string
}

// sessionIDPattern is the hyphenated 8-4-4-4-12 form of a session identifier.
var sessionIDPattern = groupIDPattern

// canonicalSessionID returns the lower-case form of a well-formed identifier.
func canonicalSessionID(raw string) (string, bool) {
	if !sessionIDPattern.MatchString(raw) {
		return "", false
	}
	return strings.ToLower(raw), true
}

func (s Sessions) configured() error {
	if s.Store == nil || s.Evaluator.Now == nil {
		return errors.New("planning session sources are not configured")
	}
	return nil
}

// List returns a page of the actor's open sessions.
func (s Sessions) List(ctx context.Context, actor Actor, query ListQuery) (SessionPage, error) {
	if !Eligible(actor) {
		return SessionPage{}, ErrAccessDenied
	}
	if err := s.configured(); err != nil {
		return SessionPage{}, err
	}
	limit := min(max(query.Limit, MinListLimit), MaxListLimit)
	if query.Limit < MinListLimit {
		limit = DefaultListLimit
	}
	// One more than a page holds tells whether another page follows.
	items, err := s.Store.ListOpenSessions(ctx, actor.AccountID, query.After, limit+1)
	if err != nil {
		return SessionPage{}, fmt.Errorf("list open planning sessions: %w", err)
	}
	more := len(items) > limit
	items = items[:min(len(items), limit)]
	page := SessionPage{Items: make([]SessionSummary, len(items))}
	for i, item := range items {
		first, err := parseLocalDate(item.StartDate)
		if err != nil {
			return SessionPage{}, fmt.Errorf("first date of session %s: %w", item.ID, err)
		}
		last, err := parseLocalDate(item.EndDate)
		if err != nil {
			return SessionPage{}, fmt.Errorf("last date of session %s: %w", item.ID, err)
		}
		scope := IndividualTrip
		if item.Group != nil {
			scope = GroupTrip
		}
		page.Items[i] = SessionSummary{
			ID: item.ID, Mode: sessionMode(item.Mode), Scope: scope, Group: item.Group, StartDate: first, EndDate: last, UpdatedAt: item.UpdatedAt,
		}
	}
	if more {
		last := items[len(items)-1]
		page.NextCursor = EncodeListCursor(ListPosition{UpdatedAt: last.UpdatedAt, ID: last.ID})
	}
	return page, nil
}

// find returns the actor's session. An ineligible account is refused before
// any lookup, and a malformed identifier is not found without one.
func (s Sessions) find(ctx context.Context, actor Actor, sessionID string) (SessionRecord, error) {
	if !Eligible(actor) {
		return SessionRecord{}, ErrAccessDenied
	}
	if err := s.configured(); err != nil {
		return SessionRecord{}, err
	}
	id, ok := canonicalSessionID(sessionID)
	if !ok {
		return SessionRecord{}, ErrSessionNotFound
	}
	record, err := s.Store.FindSession(ctx, actor.AccountID, id)
	if err != nil {
		return SessionRecord{}, err
	}
	if err := authorizeAgentWorkspaceGroup(ctx, s.Evaluator.Groups, actor, record); err != nil {
		return SessionRecord{}, err
	}
	return record, nil
}

// Get returns the actor's session with a current evaluation when it is open
// and a checked release is active.
func (s Sessions) Get(ctx context.Context, actor Actor, sessionID string, language Language) (Session, error) {
	record, err := s.find(ctx, actor, sessionID)
	if err != nil {
		return Session{}, err
	}
	return s.view(ctx, actor, record, language)
}

// Evaluate evaluates the actor's open session now. It writes nothing.
func (s Sessions) Evaluate(ctx context.Context, actor Actor, sessionID string, language Language) (SessionEvaluation, error) {
	record, err := s.find(ctx, actor, sessionID)
	if err != nil {
		return SessionEvaluation{}, err
	}
	if record.State != StateOpen {
		return SessionEvaluation{}, &SessionClosedError{State: record.State, ScheduleID: record.ScheduleID}
	}
	request, err := record.evaluationRequest(actor, language)
	if err != nil {
		return SessionEvaluation{}, err
	}
	result, err := s.Evaluator.Evaluate(ctx, request)
	if err != nil {
		return SessionEvaluation{}, err
	}
	return SessionEvaluation{Result: result, InputRevision: record.InputRevision, DraftRevision: record.DraftRevision}, nil
}

// Cancel cancels the actor's open session and returns it. The session leaves
// the open-session list and its update time stays the time of its last input
// or draft change.
func (s Sessions) Cancel(ctx context.Context, actor Actor, sessionID string, language Language) (Session, error) {
	if !Eligible(actor) {
		return Session{}, ErrAccessDenied
	}
	if err := s.configured(); err != nil {
		return Session{}, err
	}
	id, ok := canonicalSessionID(sessionID)
	if !ok {
		return Session{}, ErrSessionNotFound
	}
	record, err := s.Store.CancelSession(ctx, actor.AccountID, id, s.Evaluator.Now())
	if err != nil {
		return Session{}, err
	}
	view, err := s.view(ctx, actor, record, language)
	if record.Mode == AgentMode && errors.Is(err, ErrGroupNotFound) {
		return Session{}, ErrSessionNotFound
	}
	return view, err
}

// assessment is what one evaluation of a session established: the evaluation
// when there is one, the evidence its places and options are named from, and
// the status that says why there is no evaluation otherwise.
type assessment struct {
	evaluation *EvaluationResult
	evidence   EvidenceResult
	status     string
}

// assess evaluates an open session against the active release. A session that
// is closed, or that is open while no release is active, is only described:
// its places and options are named from earlier releases.
func (s Sessions) assess(ctx context.Context, record SessionRecord, request EvaluationRequest) (assessment, error) {
	out := assessment{status: EvaluationClosed}
	if record.State == StateOpen {
		result, resolved, err := s.Evaluator.evaluate(ctx, request)
		switch {
		case err == nil:
			return assessment{evaluation: &result, evidence: resolved, status: EvaluationAvailable}, nil
		case errors.Is(err, ErrReleaseUnavailable):
			out.status = EvaluationUnavailable
		default:
			return assessment{}, err
		}
	}
	evidence, err := s.Evaluator.Evidence.Describe(ctx, EvidenceRequest{Days: request.Days, Itinerary: request.Itinerary, StartPlaceID: request.StartPlaceID})
	if err != nil {
		return assessment{}, err
	}
	out.evidence = evidence
	return out, nil
}

// view builds the session as its creator reads it: the inputs, the members a
// group trip can select from as they are now, the draft with the facts of each
// place and option, and for an open session a current evaluation. With no
// active release the session is still described, from earlier releases.
func (s Sessions) view(ctx context.Context, actor Actor, record SessionRecord, language Language) (Session, error) {
	request, err := record.evaluationRequest(actor, language)
	if err != nil {
		return Session{}, err
	}
	outcome, err := s.assess(ctx, record, request)
	if err != nil {
		return Session{}, err
	}
	return s.compose(ctx, actor, record, request, outcome)
}

// compose builds the response of a session from its evaluation outcome.
func (s Sessions) compose(ctx context.Context, actor Actor, record SessionRecord, request EvaluationRequest, outcome assessment) (Session, error) {
	session := Session{
		ID: record.ID, Mode: sessionMode(record.Mode), State: record.State, ScheduleID: record.ScheduleID,
		CurrentRunID: record.CurrentRunID, DraftRunID: record.DraftRunID,
		CreatedAt: record.CreatedAt, UpdatedAt: record.UpdatedAt,
		InputRevision: record.InputRevision, DraftRevision: record.DraftRevision,
		Scope: request.Mode, Days: request.Days,
		EvaluationStatus: outcome.status, Evaluation: outcome.evaluation,
	}
	names := map[string]string{record.CreatorID: record.CreatorDisplayName}
	if record.GroupID != nil {
		if s.Choices == nil {
			return Session{}, errors.New("planning group source is not configured")
		}
		choices, err := s.Choices.Read(ctx, actor, *record.GroupID)
		if err != nil {
			return Session{}, err
		}
		session.Group, session.Choices = &StartedGroup{ID: choices.GroupID, Name: choices.Name}, &choices
		for _, member := range choices.Eligible {
			names[member.AccountID] = member.DisplayName
		}
		for _, member := range choices.Unavailable {
			names[member.AccountID] = member.DisplayName
		}
	} else {
		session.IndividualBudgetVnd = record.Request.IndividualBudgetVnd
	}
	for _, id := range record.Request.ParticipantIDs {
		name, known := names[id]
		if !known {
			name = id
		}
		session.Participants = append(session.Participants, SessionParticipant{ID: ParticipantID(id), DisplayName: name, IsCreator: id == record.CreatorID})
	}
	session.StartingPlace = placeView(outcome.evidence, request.StartPlaceID)
	session.Itinerary = itineraryView(record.Draft, request.Itinerary, outcome.evidence, record.Mode == AgentMode)
	return session, nil
}

// evaluationRequest is the request that evaluates the stored session. The
// actor is the creator: a session is only ever reached by its creator.
func (r SessionRecord) evaluationRequest(actor Actor, language Language) (EvaluationRequest, error) {
	request := EvaluationRequest{
		Mode: IndividualTrip, PlanningMode: sessionMode(r.Mode), StartPlaceID: PlaceID(r.Request.StartingPlaceID),
		CreatorDisplayName: r.CreatorDisplayName, Language: language,
	}
	for _, day := range r.Request.Days {
		date, err := parseLocalDate(day.Date)
		if err != nil {
			return EvaluationRequest{}, fmt.Errorf("trip date of session %s: %w", r.ID, err)
		}
		request.Days = append(request.Days, TripDay{Date: date, OpensAtMinute: day.OpensAtMinute, ClosesAtMinute: day.ClosesAtMinute})
	}
	for _, id := range r.Request.ParticipantIDs {
		request.Participants = append(request.Participants, ParticipantID(id))
	}
	if r.GroupID != nil {
		request.Mode, request.GroupID, request.Actor = GroupTrip, *r.GroupID, actor
	} else if r.Request.IndividualBudgetVnd != nil {
		budget := Vnd(*r.Request.IndividualBudgetVnd)
		request.IndividualBudgetVnd = &budget
	}
	for _, date := range r.Draft.Itinerary {
		parsed, err := parseLocalDate(date.Date)
		if err != nil {
			return EvaluationRequest{}, fmt.Errorf("draft date of session %s: %w", r.ID, err)
		}
		itinerary := ItineraryDate{Date: parsed}
		for _, stop := range date.Stops {
			domainStop := Stop{ID: StopID(stop.StopID), PlaceID: PlaceID(stop.PlaceID), StartMinute: stop.StartMinute, EndMinute: stop.EndMinute}
			for _, selection := range stop.Selections {
				if domainStop.Selections == nil {
					domainStop.Selections = map[ParticipantID][]OptionID{}
				}
				participant := ParticipantID(selection.ParticipantID)
				for _, option := range selection.Selected() {
					domainStop.Selections[participant] = append(domainStop.Selections[participant], OptionID(option.OptionID))
					// Manual Mode selects single units, which is the default.
					if r.Mode == AgentMode {
						setQuantity(&domainStop, participant, OptionID(option.OptionID), option.Quantity)
					}
				}
			}
			itinerary.Stops = append(itinerary.Stops, domainStop)
		}
		request.Itinerary = append(request.Itinerary, itinerary)
	}
	return request, nil
}

// setQuantity records the units a participant selected of an option.
func setQuantity(stop *Stop, participant ParticipantID, option OptionID, units int64) {
	if stop.Quantities == nil {
		stop.Quantities = map[ParticipantID]map[OptionID]domain.Quantity{}
	}
	if stop.Quantities[participant] == nil {
		stop.Quantities[participant] = map[OptionID]domain.Quantity{}
	}
	stop.Quantities[participant][option] = domain.Quantity(units)
}

func parseLocalDate(text string) (LocalDate, error) {
	date, err := time.Parse(time.DateOnly, text)
	if err != nil {
		return LocalDate{}, err
	}
	return NewLocalDate(date.Year(), date.Month(), date.Day()), nil
}

// placeView names a place from the evidence. A place no release contains keeps
// its identifier as its name and is unavailable.
func placeView(evidence EvidenceResult, id PlaceID) PlaceView {
	names, ok := evidence.PlaceNames[id]
	if !ok {
		return PlaceView{ID: id, NameVI: string(id)}
	}
	return PlaceView{ID: id, NameVI: names.VI, NameEN: names.EN, Outdoor: names.Outdoor, Available: names.Available}
}

// optionView describes a selected option. The price and the relation to the
// visit charge are those of the active release, and absent for an option it no
// longer contains.
func optionView(evidence EvidenceResult, id OptionID) SelectedOptionView {
	view := SelectedOptionView{ID: id, Name: string(id)}
	names, named := evidence.OptionNames[id]
	if named {
		view.Name = names.VI
	}
	if fact, ok := evidence.Facts.Options[id]; ok && named && names.Available {
		price, relation := fact.PriceVnd, visitChargeRelation(fact.Effect)
		view.PriceVnd, view.VisitChargeRelation, view.Available = &price, &relation, true
	}
	return view
}

func visitChargeRelation(effect domain.VisitEffect) string {
	switch effect {
	case domain.VisitEffectAddOn:
		return "addOn"
	case domain.VisitEffectCoversVisit:
		return "coversVisit"
	default:
		return "unresolved"
	}
}

// itineraryView describes the stored draft's stops with the facts of their
// places and options.
func itineraryView(draft DraftDocument, itinerary []ItineraryDate, evidence EvidenceResult, quantities bool) []ItineraryDayView {
	days := make([]ItineraryDayView, len(draft.Itinerary))
	for i, date := range draft.Itinerary {
		days[i] = ItineraryDayView{Date: itinerary[i].Date, Stops: make([]StopView, len(date.Stops))}
		for j, stop := range date.Stops {
			view := StopView{
				ID: StopID(stop.StopID), Place: placeView(evidence, PlaceID(stop.PlaceID)),
				StartMinute: stop.StartMinute, EndMinute: stop.EndMinute, Selections: make([]SelectionView, len(stop.Selections)),
			}
			for k, selection := range stop.Selections {
				selected := selection.Selected()
				view.Selections[k] = SelectionView{ParticipantID: ParticipantID(selection.ParticipantID), Options: make([]SelectedOptionView, len(selected))}
				for l, option := range selected {
					shown := optionView(evidence, OptionID(option.OptionID))
					if quantities {
						shown.Quantity = option.Quantity
					}
					view.Selections[k].Options[l] = shown
				}
			}
			days[i].Stops[j] = view
		}
	}
	return days
}

// ErrMalformedListCursor reports a cursor that was not issued by this list.
var ErrMalformedListCursor = errors.New("malformed planning session list cursor")

// Update times are stored with microsecond precision, so a cursor carries them
// that precisely. The bounds keep a forged position inside what PostgreSQL and
// the clock can represent.
var (
	earliestCursorTime = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	latestCursorTime   = time.Date(9999, 12, 31, 23, 59, 59, 999999000, time.UTC)
)

// listCursor is what an opaque cursor carries: the update time and identifier
// of the last session on the page. Because it names a position and not an
// offset, a session updated after the first page cannot shift later pages
// into a repeat or a gap of its neighbours. The cursor is not signed: a forged
// position can only move its sender within their own sessions.
type listCursor struct {
	UpdatedAt string `json:"s"`
	ID        string `json:"i"`
}

// EncodeListCursor returns the opaque cursor for a list position.
func EncodeListCursor(position ListPosition) string {
	raw, _ := json.Marshal(listCursor{UpdatedAt: position.UpdatedAt.UTC().Format(time.RFC3339Nano), ID: position.ID}) // two strings always marshal
	return base64.RawURLEncoding.EncodeToString(raw)
}

// DecodeListCursor reads a cursor from a previous page. It accepts only the
// exact form EncodeListCursor writes, so one position has one cursor.
func DecodeListCursor(raw string) (ListPosition, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return ListPosition{}, ErrMalformedListCursor
	}
	var token listCursor
	decoder := json.NewDecoder(bytes.NewReader(decoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&token); err != nil || decoder.More() {
		return ListPosition{}, ErrMalformedListCursor
	}
	updatedAt, err := time.Parse(time.RFC3339Nano, token.UpdatedAt)
	id, valid := canonicalSessionID(token.ID)
	if err != nil || !valid || id != token.ID ||
		updatedAt.Format(time.RFC3339Nano) != token.UpdatedAt || updatedAt.Location() != time.UTC ||
		!updatedAt.Equal(updatedAt.Truncate(time.Microsecond)) ||
		updatedAt.Before(earliestCursorTime) || updatedAt.After(latestCursorTime) {
		return ListPosition{}, ErrMalformedListCursor
	}
	return ListPosition{UpdatedAt: updatedAt, ID: id}, nil
}
