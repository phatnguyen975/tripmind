package planning

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

// SaveSubmission is what the creator reviewed and sends to Save: the session,
// the revisions of its inputs and draft and the estimate digest of the
// evaluation they saw.
type SaveSubmission struct {
	SessionID      string
	InputRevision  int64
	DraftRevision  int64
	EstimateDigest string
}

// requestDigestDocument is the canonical form of a submission. Its fields are
// declared in the order of their sorted JSON names, so encoding it writes the
// object with sorted keys and no whitespace (data impact D-06).
type requestDigestDocument struct {
	DraftRevision  int64  `json:"draftRevision"`
	EstimateDigest string `json:"estimateDigest"`
	InputRevision  int64  `json:"inputRevision"`
	SessionID      string `json:"sessionId"`
}

// RequestDigest is the SHA-256 of the canonical JSON of the submission. It
// binds an Idempotency-Key to the exact submission that was accepted under it.
func (s SaveSubmission) RequestDigest() [32]byte {
	var canonical bytes.Buffer
	encoder := json.NewEncoder(&canonical)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(requestDigestDocument{
		DraftRevision: s.DraftRevision, EstimateDigest: s.EstimateDigest, InputRevision: s.InputRevision, SessionID: s.SessionID,
	}); err != nil {
		panic("request digest: " + err.Error()) // integers and strings always encode
	}
	return sha256.Sum256(bytes.TrimSuffix(canonical.Bytes(), []byte("\n")))
}

// SaveRequest is one Save as the transport received it.
type SaveRequest struct {
	SaveSubmission
	// IdempotencyKey is the creator's key for this Save.
	IdempotencyKey string
	Language       Language
}

// StoredWarning is a warning as a revision keeps it. The message is made on
// read, in the viewer's language.
type StoredWarning struct {
	Code      string  `json:"code"`
	Date      string  `json:"date"`
	CivilDate *string `json:"civilDate"`
	StopID    *string `json:"stopId"`
}

// WeatherHour is one clock hour a stop read and what the forecast said.
type WeatherHour struct {
	Date string `json:"date"`
	Hour int    `json:"hour"`
	// RainPercent is nil for an hour the provider had no value for.
	RainPercent *int `json:"rainPercent"`
}

// WeatherCoordinates are a latitude and longitude.
type WeatherCoordinates struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// WeatherPlace is the forecast evidence of one place.
type WeatherPlace struct {
	PlaceID   string `json:"placeId"`
	Available bool   `json:"available"`
	// Provider, Requested, Grid and RetrievedAt are empty for a place whose
	// forecast could not be retrieved.
	Provider    string              `json:"provider,omitempty"`
	Requested   *WeatherCoordinates `json:"requested,omitempty"`
	Grid        *WeatherCoordinates `json:"grid,omitempty"`
	RetrievedAt *time.Time          `json:"retrievedAt,omitempty"`
	Hours       []WeatherHour       `json:"hours"`
}

// WeatherEvidence is the document that records the forecast a revision was
// accepted with.
type WeatherEvidence struct {
	Places []WeatherPlace `json:"places"`
}

// AcceptedOption is an option one participant selected at an accepted stop.
type AcceptedOption struct {
	AccountID string
	OptionID  string
	// Quantity is the number of whole units of the option, at least one.
	Quantity int64
}

// AcceptedStop is one stop of an accepted revision. Its times are instants:
// the minutes of the trip date counted from local midnight, converted.
type AcceptedStop struct {
	StopID string
	// Date is the trip date, which owns the stop even past midnight.
	Date LocalDate
	// Position counts from 1 within the trip date.
	Position int
	StartsAt time.Time
	EndsAt   time.Time
	PlaceID  string
	Options  []AcceptedOption
}

// AcceptedParticipant is a traveler of an accepted revision.
type AcceptedParticipant struct {
	AccountID   string
	EstimateVnd int64
	// CapVnd is the traveler's own cap at acceptance, nil for none.
	CapVnd *int64
}

// AcceptedSchedule is everything one accepted Save stores.
type AcceptedSchedule struct {
	ScheduleID string
	// Mode is the planning mode of the session the schedule was saved from.
	Mode string
	// GroupID is the group of a group schedule, or nil.
	GroupID    *string
	AcceptedAt time.Time
	// ReleaseID is the checked release the Save was accepted against.
	ReleaseID       string
	StartingPlaceID string
	Days            []DayDocument
	StartDate       LocalDate
	EndDate         LocalDate
	BudgetVnd       int64
	Warnings        []StoredWarning
	Weather         WeatherEvidence
	Participants    []AcceptedParticipant
	Stops           []AcceptedStop
	// CalendarVersions are the holiday calendar releases the revision relied on.
	CalendarVersions []string
	// OriginatingRunID is the agent run that supplied the accepted material, or
	// nil. It is private: no response carries it.
	OriginatingRunID *string
}

// SaveCommand names one Save transaction.
type SaveCommand struct {
	CreatorID string
	SessionID string
	// GroupID is the group of a group session, or nil. The Save locks the group
	// and reads its limits on its own transaction.
	GroupID *string
	// AccountIDs are the accounts whose rows the Save locks: the creator and
	// every selected participant, each once, in ascending order.
	AccountIDs []string
	// CoveredYears are the civil years the trip covers, ascending, whether or
	// not a calendar release exists for them.
	CoveredYears []int
	// SaveKey and RequestDigest bind the Save to the creator's idempotency key.
	SaveKey       string
	RequestDigest [32]byte
	At            time.Time
}

// LockedSave is what a Save reads once its locks are held.
type LockedSave struct {
	// Session is the session as stored under its row lock.
	Session SessionRecord
	// Evidence reads the release facts and calendars on the Save's own
	// transaction, so they cannot change before it commits.
	Evidence Evidence
	// Group is the group's budget, members and caps as read once the group row
	// was locked, for a group session, and nil for an individual one. The Save
	// decides on it and on nothing read before the transaction.
	Group *GroupInputs
	// SuppliedSelectionConfirmed reports that the selection revision named by
	// the draft's provenance is stored and confirmed for the session's draft run.
	// It is false for a draft without agent material.
	SuppliedSelectionConfirmed bool
}

// DecideSave runs inside the Save transaction, after its locks are held. It
// returns what to store, or an error that rolls the transaction back.
type DecideSave func(ctx context.Context, locked LockedSave) (AcceptedSchedule, error)

// StoredParticipant is a traveler of a stored schedule.
type StoredParticipant struct {
	AccountID   string
	DisplayName string
	EstimateVnd int64
}

// StoredSchedule is a schedule as its rows say it at a pinned revision.
type StoredSchedule struct {
	ID                 string
	RevisionNo         int64
	CreatorID          string
	CreatorDisplayName string
	GroupID            *string
	Mode               string
	SavedAt            time.Time
	ReleaseID          string
	ReleaseVersion     string
	StartingPlaceID    string
	Days               []DayDocument
	BudgetVnd          int64
	Warnings           []StoredWarning
	Participants       []StoredParticipant
	Stops              []AcceptedStop
	// OriginatingRunID is the run of AcceptedSchedule.OriginatingRunID.
	OriginatingRunID *string
}

// ScheduleStore saves and reads schedules. It is bound to the PostgreSQL
// adapter.
type ScheduleStore interface {
	// FindSaveRequest returns the accepted Save the creator's key is bound to,
	// and false when the key is not bound.
	FindSaveRequest(ctx context.Context, creatorID, key string) (SaveMapping, bool, error)
	// SaveSchedule runs one Save transaction. It takes the shared publication
	// locks, the creator's account row and the session row in that order and
	// resolves the key again: a key bound to the same submission answers with
	// that schedule, replayed, and a key bound to another one returns a
	// *KeyReusedError, either way storing nothing. Otherwise it calls decide and
	// stores what decide returns together with the replay mapping and the
	// session's move to saved. When a concurrent Save bound the key first, it
	// rolls back and runs the transaction once more.
	SaveSchedule(ctx context.Context, command SaveCommand, decide DecideSave) (SavedSchedule, error)
	// ReadSchedule returns the stored schedule at its current revision, or
	// ErrScheduleNotFound when no schedule has the identifier.
	ReadSchedule(ctx context.Context, scheduleID string) (StoredSchedule, error)
	// ReadScheduleRevision returns the stored schedule at an explicit accepted
	// revision, or ErrScheduleNotFound when no matching revision exists.
	ReadScheduleRevision(ctx context.Context, scheduleID string, revisionNo int64) (StoredSchedule, error)
	// ListSchedules returns up to request.Limit schedules of the list.
	ListSchedules(ctx context.Context, request ScheduleListRequest) ([]ScheduleListRow, error)
	// RecordRejectedSave records a rejected Save in a transaction of its own,
	// after the Save's transaction rolled back. It takes the session row and
	// records nothing unless the session is still open.
	RecordRejectedSave(ctx context.Context, rejected RejectedSave) error
	// UpdateSharedSchedule runs one conditional revision write in a single
	// transaction using the ordered publication, account, group, and schedule
	// locks, inserting the successor revision and advancing current_revision_no.
	UpdateSharedSchedule(ctx context.Context, command SharedScheduleUpdateCommand, decide DecideSharedScheduleUpdate) (StoredSchedule, error)
}

// SaveMapping is the accepted Save an idempotency key is bound to.
type SaveMapping struct {
	ScheduleID    string
	RevisionNo    int64
	RequestDigest [32]byte
}

// Matches reports whether the key was bound to the submission with the digest,
// and not to another submission.
func (m SaveMapping) Matches(digest [32]byte) bool { return m.RequestDigest == digest }

// SavedSchedule is the schedule a Save transaction answers with.
type SavedSchedule struct {
	ScheduleID string
	RevisionNo int64
	// Replayed is true when the key was already bound to this submission and the
	// transaction stored nothing.
	Replayed bool
}

// KeyReusedError reports an Idempotency-Key that is bound to an accepted Save
// of another submission. Nothing was saved. It carries the creator's session as
// it was read, for the event that records the rejection.
type KeyReusedError struct{ Session SessionRecord }

func (e *KeyReusedError) Error() string {
	return "the idempotency key belongs to another submission"
}

// The reasons a rejected Save records: the last segment of the problem type.
const (
	rejectionKeyReused       = "idempotency-key-reused"
	rejectionStale           = "planning-revision-stale"
	rejectionScheduleInvalid = "schedule-invalid"
	rejectionEstimateChanged = "estimate-changed"
)

// RejectedSave is what a rejected Save records (data impact D-10). It holds the
// reason and violation codes only, never a name, an email address or a cap.
type RejectedSave struct {
	CreatorID string
	SessionID string
	// Reason is the last segment of the problem type.
	Reason string
	// Codes are the violation codes the save_rejected event carries. They are
	// nil, and left out of the event, for a rejection that is not a violation.
	Codes []string
	// ObservedCodes are the codes of violations_observed for the revision pair,
	// recorded once per pair. Empty records nothing.
	ObservedCodes []string
	// InputRevision and DraftRevision are the session's revisions when the Save
	// was decided.
	InputRevision int64
	DraftRevision int64
	At            time.Time
}

// AcceptedReleaseSource reads the facts of the release a schedule was
// accepted with, by its identifier and not as the active release. It is bound
// to the places-owned planning operation.
type AcceptedReleaseSource interface {
	ReadRelease(ctx context.Context, releaseID string, request places.PlanningFactsRequest) (places.PlanningFactsResult, error)
}

// ScheduleWarning is a stored warning with its message in a language.
type ScheduleWarning struct {
	Code      string
	Message   string
	Date      LocalDate
	CivilDate *LocalDate
	StopID    *string
}

// ScheduleParticipant is a traveler with the accepted estimate.
type ScheduleParticipant struct {
	ID          ParticipantID
	DisplayName string
	EstimateVnd Vnd
}

// SharedEditState reports whether the saved first date is still editable in
// Ho Chi Minh City time.
type SharedEditState string

const (
	SharedEditEditable     SharedEditState = "editable"
	SharedEditTripDatePast SharedEditState = "tripDatePast"
)

// SharedEdit is group schedule metadata for shared editing.
type SharedEdit struct {
	Revision int64
	State    SharedEditState
}

// Schedule is an accepted schedule as it is read. It never carries a cap.
type Schedule struct {
	ID                    string
	SharedEdit            *SharedEdit
	Mode                  string
	Scope                 TripMode
	Group                 *StartedGroup
	CreatorDisplayName    string
	SavedAt               time.Time
	ReleaseVersion        string
	Days                  []TripDay
	StartingPlace         PlaceView
	Participants          []ScheduleParticipant
	Itinerary             []ItineraryDayView
	TotalVnd              Vnd
	BudgetAtAcceptanceVnd int64
	Warnings              []ScheduleWarning
	// BudgetStatus is nil for an individual schedule.
	BudgetStatus *BudgetStatus
}

// SaveOutcome is a Save that was accepted, now or earlier under the same key.
type SaveOutcome struct {
	Schedule Schedule
	// Replayed is true when the key had already been bound to this submission.
	Replayed bool
}

// Saves saves reviewed drafts as schedules.
type Saves struct {
	Evaluator Evaluator
	Sessions  SessionStore
	Store     ScheduleStore
	Releases  AcceptedReleaseSource
	// Choices reads the name of a group schedule's group.
	Choices GroupChoicesSource
	// MemberGroups reads the groups the actor belongs to, for the list.
	MemberGroups MemberGroupsSource
	// NewScheduleID makes the identity of a schedule. It defaults to a random
	// version 4 UUID.
	NewScheduleID func() string
}

// EstimateChangedError reports a Save whose recalculated estimate is not the
// one that was reviewed, for example after a price change. Nothing was saved.
// It carries the evaluation the transaction made, whose digest the creator
// saves with after reviewing it.
type EstimateChangedError struct {
	Evaluation    EvaluationResult
	InputRevision int64
	DraftRevision int64
}

func (e *EstimateChangedError) Error() string { return "the estimate is not the one that was reviewed" }

// staleSave is the refusal of a Save whose revisions are not the locked
// session's. It carries that session, from which the Save builds the problem
// once the transaction has rolled back.
type staleSave struct{ current SessionRecord }

func (e *staleSave) Error() string {
	return "the submitted revisions are not the session's current ones"
}

// ScheduleInvalidError reports a draft that breaks planning rules when the
// Save transaction reran them. Nothing was saved. It carries the evaluation the
// transaction made, with every violation.
type ScheduleInvalidError struct {
	Evaluation    EvaluationResult
	InputRevision int64
	DraftRevision int64
}

func (e *ScheduleInvalidError) Error() string { return "the draft breaks a planning rule" }

// errForecastNotRead reports a forecast the transaction needs and the
// evaluation before it did not read.
var errForecastNotRead = errors.New("the forecast was not read before the transaction")

// forecastRead is what a forecast source answered for one coordinate.
type forecastRead struct {
	forecast CellForecast
	err      error
}

// recordedForecasts passes requests to a source and remembers each answer, so
// the transaction can rerun the rules on exactly what was read before it. The
// transaction itself never calls the network.
type recordedForecasts struct {
	source ForecastSource
	mu     sync.Mutex
	reads  map[[2]float64]forecastRead
}

func (r *recordedForecasts) Forecast(ctx context.Context, latitude, longitude float64) (CellForecast, error) {
	forecast, err := r.source.Forecast(ctx, latitude, longitude)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.reads == nil {
		r.reads = map[[2]float64]forecastRead{}
	}
	r.reads[[2]float64{latitude, longitude}] = forecastRead{forecast: forecast, err: err}
	return forecast, err
}

// replayedForecasts answers from what recordedForecasts remembered. A
// coordinate that was not read is a forecast that is not available.
type replayedForecasts map[[2]float64]forecastRead

func (r replayedForecasts) Forecast(_ context.Context, latitude, longitude float64) (CellForecast, error) {
	read, ok := r[[2]float64{latitude, longitude}]
	if !ok {
		return CellForecast{}, errForecastNotRead
	}
	return read.forecast, read.err
}

// Save saves the reviewed draft of the actor's open session as a schedule.
// Before the transaction it evaluates the submission, which reads the forecast
// of each outdoor stop and refreshes any that is older than the forecast
// source's freshness window. The transaction then takes its locks, rereads the
// release facts and calendars on itself, reruns the rules on them with the
// forecast it already has, and stores the result. The response is built from
// the rows the transaction stored.
func (s Saves) Save(ctx context.Context, actor Actor, request SaveRequest) (SaveOutcome, error) {
	outcome, err := s.save(ctx, actor, request)
	if errors.Is(err, ErrGroupNotFound) {
		// The creator of a group session no longer belongs to the group, whether
		// they left before the evaluation or before the transaction locked the
		// group. The session is no longer theirs to reach, so it is not found,
		// the answer anyone else gets. Nothing was saved and no key was bound.
		return SaveOutcome{}, ErrSessionNotFound
	}
	return outcome, err
}

// save is Save before the mapping of a group the creator left.
func (s Saves) save(ctx context.Context, actor Actor, request SaveRequest) (SaveOutcome, error) {
	if !Eligible(actor) {
		return SaveOutcome{}, ErrAccessDenied
	}
	if s.Sessions == nil || s.Store == nil || s.Releases == nil || s.Choices == nil || s.Evaluator.Now == nil {
		return SaveOutcome{}, errors.New("planning save sources are not configured")
	}
	sessionID, ok := canonicalSessionID(request.SessionID)
	if !ok {
		return SaveOutcome{}, ErrSessionNotFound
	}
	record, err := s.Sessions.FindSession(ctx, actor.AccountID, sessionID)
	if err != nil {
		return SaveOutcome{}, err
	}
	if record.Mode == AgentMode && record.GroupID != nil {
		// A creator who left the group no longer reaches an Agent Mode session,
		// whatever its state.
		if _, err := s.Choices.Read(ctx, actor, *record.GroupID); err != nil {
			return SaveOutcome{}, err
		}
	}
	// One instant serves both evaluations and every time the Save stores.
	at := s.Evaluator.Now().UTC().Truncate(time.Microsecond)
	// A key that is already bound answers before the state of the session, the
	// release and the draft are looked at.
	mapping, bound, err := s.Store.FindSaveRequest(ctx, actor.AccountID, request.IdempotencyKey)
	if err != nil {
		return SaveOutcome{}, err
	}
	if bound {
		return s.resolveKey(ctx, actor, request, at, record, mapping)
	}
	if record.State != StateOpen {
		return SaveOutcome{}, &SessionClosedError{State: record.State, ScheduleID: record.ScheduleID}
	}
	evaluation, err := record.evaluationRequest(actor, request.Language)
	if err != nil {
		return SaveOutcome{}, err
	}

	forecasts := &recordedForecasts{source: s.Evaluator.Forecasts}
	before := s.Evaluator
	before.Now, before.Forecasts = func() time.Time { return at }, forecasts
	if _, _, err := before.evaluate(ctx, evaluation); err != nil {
		return SaveOutcome{}, err
	}

	command := SaveCommand{
		CreatorID: actor.AccountID, SessionID: sessionID, GroupID: record.GroupID, AccountIDs: lockedAccounts(actor.AccountID, evaluation.Participants),
		SaveKey: request.IdempotencyKey, At: at,
		CoveredYears:  coveredYears(EvidenceRequest{Days: evaluation.Days, Itinerary: evaluation.Itinerary, StartPlaceID: evaluation.StartPlaceID}),
		RequestDigest: request.RequestDigest(),
	}
	scheduleID := s.newScheduleID()
	replay := replayedForecasts(maps.Clone(forecasts.reads))
	stored, err := s.Store.SaveSchedule(ctx, command, func(ctx context.Context, locked LockedSave) (AcceptedSchedule, error) {
		return s.accept(ctx, actor, request, scheduleID, at, replay, locked)
	})
	if err != nil {
		return SaveOutcome{}, s.refuse(ctx, actor, request, at, err)
	}
	var schedule Schedule
	if stored.Replayed && stored.RevisionNo > 0 {
		schedule, err = s.readRevision(ctx, actor, stored.ScheduleID, stored.RevisionNo, request.Language)
	} else {
		schedule, err = s.read(ctx, actor, stored.ScheduleID, request.Language)
	}
	if err != nil {
		return SaveOutcome{}, err
	}
	return SaveOutcome{Schedule: schedule, Replayed: stored.Replayed}, nil
}

// resolveKey answers a Save whose key is bound before any rule is looked at: the
// schedule of the accepted Save when the submission is the same, and a refusal
// when the key belongs to another one.
func (s Saves) resolveKey(ctx context.Context, actor Actor, request SaveRequest, at time.Time, record SessionRecord, mapping SaveMapping) (SaveOutcome, error) {
	if !mapping.Matches(request.RequestDigest()) {
		return SaveOutcome{}, s.refuse(ctx, actor, request, at, &KeyReusedError{Session: record})
	}
	var (
		schedule Schedule
		err      error
	)
	if mapping.RevisionNo > 0 {
		schedule, err = s.readRevision(ctx, actor, mapping.ScheduleID, mapping.RevisionNo, request.Language)
	} else {
		schedule, err = s.read(ctx, actor, mapping.ScheduleID, request.Language)
	}
	if err != nil {
		return SaveOutcome{}, err
	}
	return SaveOutcome{Schedule: schedule, Replayed: true}, nil
}

// refuse records the rejection a Save transaction returned, when it is one the
// events keep, and returns the error to answer with. The stale refusal becomes
// the current draft the creator rebases onto. Any other error passes through.
// A failure to record never hides the rejection.
func (s Saves) refuse(ctx context.Context, actor Actor, request SaveRequest, at time.Time, err error) error {
	rejected := RejectedSave{CreatorID: actor.AccountID, SessionID: request.SessionID, At: at}
	var (
		stale   *staleSave
		invalid *ScheduleInvalidError
		changed *EstimateChangedError
		reused  *KeyReusedError
		answer  = err
	)
	switch {
	case errors.As(err, &reused):
		rejected.Reason, rejected.InputRevision, rejected.DraftRevision = rejectionKeyReused, reused.Session.InputRevision, reused.Session.DraftRevision
	case errors.As(err, &stale):
		rejected.Reason, rejected.InputRevision, rejected.DraftRevision = rejectionStale, stale.current.InputRevision, stale.current.DraftRevision
		answer = Sessions{Evaluator: s.Evaluator}.stale(ctx, actor, stale.current)
	case errors.As(err, &invalid):
		rejected.Reason, rejected.InputRevision, rejected.DraftRevision = rejectionScheduleInvalid, invalid.InputRevision, invalid.DraftRevision
		rejected.Codes = violationCodes(&invalid.Evaluation)
		rejected.ObservedCodes = rejected.Codes
		if rejected.Codes == nil {
			rejected.Codes = []string{}
		}
	case errors.As(err, &changed):
		rejected.Reason, rejected.InputRevision, rejected.DraftRevision = rejectionEstimateChanged, changed.InputRevision, changed.DraftRevision
	default:
		return err
	}
	if recordErr := s.Store.RecordRejectedSave(ctx, rejected); recordErr != nil {
		slog.Error("record a rejected save", "reason", rejected.Reason, "error", recordErr)
	}
	return answer
}

// lockedAccounts are the creator and the participants, each once, ascending.
func lockedAccounts(creator string, participants []ParticipantID) []string {
	ids := []string{creator}
	for _, participant := range participants {
		ids = append(ids, string(participant))
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func (s Saves) newScheduleID() string {
	if s.NewScheduleID != nil {
		return s.NewScheduleID()
	}
	return randomUUID()
}

// accept checks the submission against the session as the transaction locked
// it, reruns the rules on the release facts and calendars it reads there and
// the forecast read before it, and maps an accepted result to the rows a Save
// stores. It refuses, storing nothing, a session that is no longer open, a
// submission whose revisions are no longer current, a draft that breaks a rule and an estimate that is not the
// one that was reviewed.
func (s Saves) accept(ctx context.Context, actor Actor, save SaveRequest, scheduleID string, at time.Time, forecasts replayedForecasts, locked LockedSave) (AcceptedSchedule, error) {
	if locked.Session.State != StateOpen {
		return AcceptedSchedule{}, &SessionClosedError{State: locked.Session.State, ScheduleID: locked.Session.ScheduleID}
	}
	if locked.Session.InputRevision != save.InputRevision || locked.Session.DraftRevision != save.DraftRevision {
		return AcceptedSchedule{}, &staleSave{current: locked.Session}
	}
	request, err := locked.Session.evaluationRequest(actor, save.Language)
	if err != nil {
		return AcceptedSchedule{}, err
	}
	evaluator := Evaluator{
		Evidence: locked.Evidence, Forecasts: forecasts,
		Now: func() time.Time { return at },
	}
	if request.Mode == GroupTrip {
		if locked.Group == nil {
			return AcceptedSchedule{}, errors.New("the group was not locked for a group Save")
		}
		evaluator.Groups = lockedGroup{inputs: *locked.Group}
	} else {
		evaluator.Groups = lockedGroup{}
	}
	result, evidence, err := evaluator.evaluate(ctx, request)
	if err != nil {
		return AcceptedSchedule{}, err
	}
	if !result.Saveable {
		return AcceptedSchedule{}, &ScheduleInvalidError{
			Evaluation: result, InputRevision: locked.Session.InputRevision, DraftRevision: locked.Session.DraftRevision,
		}
	}
	if result.EstimateDigest != save.EstimateDigest {
		return AcceptedSchedule{}, &EstimateChangedError{
			Evaluation: result, InputRevision: locked.Session.InputRevision, DraftRevision: locked.Session.DraftRevision,
		}
	}
	if result.Budget == nil {
		return AcceptedSchedule{}, errors.New("an accepted schedule needs an applicable budget")
	}
	run, err := originatingRun(locked)
	if err != nil {
		return AcceptedSchedule{}, err
	}

	accepted := AcceptedSchedule{
		ScheduleID: scheduleID, Mode: sessionMode(locked.Session.Mode), OriginatingRunID: run,
		AcceptedAt: at, ReleaseID: evidence.ReleaseID,
		StartingPlaceID: string(request.StartPlaceID), Days: locked.Session.Request.Days,
		StartDate: request.Days[0].Date, EndDate: request.Days[len(request.Days)-1].Date,
		BudgetVnd: int64(result.Budget.AmountVnd), GroupID: locked.Session.GroupID,
	}
	for _, warning := range result.Warnings {
		accepted.Warnings = append(accepted.Warnings, storedWarning(warning.Warning))
	}
	accepted.Weather = weatherEvidence(result.Forecasts)
	for _, participant := range result.Participants {
		accepted.Participants = append(accepted.Participants, AcceptedParticipant{
			AccountID: string(participant.ParticipantID), EstimateVnd: int64(participant.EstimateVnd),
			CapVnd: locked.Group.capOf(participant.ParticipantID),
		})
	}
	for _, date := range request.Itinerary {
		midnight := time.Date(date.Date.Year, date.Date.Month, date.Date.Day, 0, 0, 0, 0, localZone)
		for position, stop := range date.Stops {
			accepted.Stops = append(accepted.Stops, AcceptedStop{
				StopID: string(stop.ID), Date: date.Date, Position: position + 1, PlaceID: string(stop.PlaceID),
				StartsAt: midnight.Add(time.Duration(stop.StartMinute) * time.Minute).UTC(),
				EndsAt:   midnight.Add(time.Duration(stop.EndMinute) * time.Minute).UTC(),
				Options:  acceptedOptions(stop),
			})
		}
	}
	for _, calendar := range evidence.Calendars {
		accepted.CalendarVersions = append(accepted.CalendarVersions, calendar.Version)
	}
	return accepted, nil
}

// errUnverifiedProvenance reports a draft whose agent material cannot be traced
// to a confirmed selection of the session's draft run.
var errUnverifiedProvenance = errors.New("the agent material of the draft cannot be verified")

// originatingRun is the run that supplied the agent material of the draft, or
// nil without any. The session's draft run belongs to the session by its key,
// so the provenance must name that run and a selection it confirmed. A newer
// selection of the run does not matter.
func originatingRun(locked LockedSave) (*string, error) {
	provenance := locked.Session.Draft.Provenance
	if provenance == nil {
		return nil, nil
	}
	run := locked.Session.DraftRunID
	if run == nil || *run != provenance.RunID || !locked.SuppliedSelectionConfirmed {
		return nil, errUnverifiedProvenance
	}
	return run, nil
}

// lockedGroup answers the evaluation inside the Save transaction with the group
// inputs that were read under the group lock. An individual Save has none.
type lockedGroup struct{ inputs GroupInputs }

func (l lockedGroup) Read(context.Context, Actor, string) (GroupInputs, error) {
	return l.inputs, nil
}

// capOf is the personal cap of an eligible member, nil for none. Called on nil
// group inputs, it is nil.
func (g *GroupInputs) capOf(id ParticipantID) *int64 {
	if g == nil {
		return nil
	}
	for _, member := range g.Members {
		if member.AccountID == string(id) && member.Eligible && member.PersonalCapVnd != nil {
			capVnd := *member.PersonalCapVnd
			return &capVnd
		}
	}
	return nil
}

// acceptedOptions lists the options a stop's participants selected, by
// participant and then by option, with their units. A selection without a
// quantity, as every Manual Mode selection is, counts as one unit.
func acceptedOptions(stop Stop) []AcceptedOption {
	var options []AcceptedOption
	for _, participant := range slices.Sorted(maps.Keys(stop.Selections)) {
		for _, option := range slices.Sorted(slices.Values(stop.Selections[participant])) {
			quantity, stated := stop.Quantities[participant][option]
			if !stated {
				quantity = 1
			}
			options = append(options, AcceptedOption{AccountID: string(participant), OptionID: string(option), Quantity: int64(quantity)})
		}
	}
	return options
}

func storedWarning(w Warning) StoredWarning {
	stored := StoredWarning{Code: string(w.Code), Date: w.Date.String()}
	if w.CivilDate != (LocalDate{}) {
		civil := w.CivilDate.String()
		stored.CivilDate = &civil
	}
	if w.StopID != "" {
		stop := string(w.StopID)
		stored.StopID = &stop
	}
	return stored
}

// weatherEvidence records the forecast each place was evaluated with.
func weatherEvidence(forecasts []ForecastEvidence) WeatherEvidence {
	evidence := WeatherEvidence{Places: []WeatherPlace{}}
	for _, forecast := range forecasts {
		place := WeatherPlace{PlaceID: string(forecast.PlaceID), Available: forecast.Available, Hours: []WeatherHour{}}
		if forecast.Available {
			retrieved := forecast.RetrievedAt.UTC()
			place.Provider = forecast.Provider
			place.Requested = &WeatherCoordinates{Latitude: forecast.RequestedLatitude, Longitude: forecast.RequestedLongitude}
			place.Grid = &WeatherCoordinates{Latitude: forecast.GridLatitude, Longitude: forecast.GridLongitude}
			place.RetrievedAt = &retrieved
		}
		for _, hour := range forecast.Hours {
			place.Hours = append(place.Hours, WeatherHour{Date: hour.Date.String(), Hour: hour.Hour, RainPercent: hour.RainPercent})
		}
		evidence.Places = append(evidence.Places, place)
	}
	return evidence
}

// read builds the schedule from the rows the Save stored.
func (s Saves) read(ctx context.Context, actor Actor, scheduleID string, language Language) (Schedule, error) {
	stored, err := s.Store.ReadSchedule(ctx, scheduleID)
	if err != nil {
		return Schedule{}, err
	}
	return s.project(ctx, actor, stored, language)
}

// readRevision builds the schedule from an explicit accepted revision.
func (s Saves) readRevision(ctx context.Context, actor Actor, scheduleID string, revisionNo int64, language Language) (Schedule, error) {
	stored, err := s.Store.ReadScheduleRevision(ctx, scheduleID, revisionNo)
	if err != nil {
		return Schedule{}, err
	}
	return s.project(ctx, actor, stored, language)
}

// project describes a stored schedule as it is read. Names and prices come
// from the release the schedule was accepted with, whichever release is active
// now, and warning messages are made in the viewer's language. A group
// schedule also carries the group and its current budget status, which the
// viewer's own view of the group supplies; a viewer who no longer belongs to
// the group gets the schedule without either. It never returns a cap.
func (s Saves) project(ctx context.Context, actor Actor, stored StoredSchedule, language Language) (Schedule, error) {
	schedule, err := s.projectBody(ctx, stored, language)
	if err != nil {
		return Schedule{}, err
	}
	if stored.GroupID == nil {
		return schedule, nil
	}
	schedule.Scope = GroupTrip
	group, err := s.Choices.Read(ctx, actor, *stored.GroupID)
	switch {
	case errors.Is(err, ErrGroupNotFound):
		// The viewer, the creator, is no longer a member of the group. The
		// schedule stays theirs and is returned whole, as a replay of their
		// accepted Save must be, but the group's name and its current status
		// are the members' to see: both are left out.
	case err != nil:
		return Schedule{}, fmt.Errorf("read the group of schedule %s: %w", stored.ID, err)
	default:
		current, err := s.Evaluator.Groups.Read(ctx, actor, *stored.GroupID)
		if err != nil {
			return Schedule{}, fmt.Errorf("read the limits of the group of schedule %s: %w", stored.ID, err)
		}
		attachGroup(&schedule, group, current, stored.BudgetVnd, stored.RevisionNo, s.now())
	}
	return schedule, nil
}

func (s Saves) now() time.Time {
	if s.Evaluator.Now != nil {
		return s.Evaluator.Now()
	}
	return time.Now()
}

// attachGroup gives a group schedule its group, shared-edit metadata, and its
// status against the group's current limits.
func attachGroup(schedule *Schedule, group GroupChoices, current GroupInputs, acceptedBudgetVnd, revisionNo int64, now time.Time) {
	status := CurrentBudgetStatus(schedule.Participants, current, acceptedBudgetVnd)
	schedule.Group, schedule.BudgetStatus = &StartedGroup{ID: group.GroupID, Name: group.Name}, &status
	schedule.SharedEdit = sharedEditMetadata(revisionNo, schedule.Days, now)
}

func sharedEditMetadata(revisionNo int64, days []TripDay, now time.Time) *SharedEdit {
	rev := max(revisionNo, 1)
	state := SharedEditEditable
	if len(days) > 0 {
		local := now.In(localZone)
		today := NewLocalDate(local.Year(), local.Month(), local.Day())
		if days[0].Date.Before(today) {
			state = SharedEditTripDatePast
		}
	}
	return &SharedEdit{Revision: rev, State: state}
}

// projectBody describes a stored schedule without its group: the facts of the
// release it was accepted with, the accepted estimates and the saved warnings in
// the viewer's language. It sets the scope to individual; a group schedule is
// completed by its caller.
func (s Saves) projectBody(ctx context.Context, stored StoredSchedule, language Language) (Schedule, error) {
	read, err := s.Releases.ReadRelease(ctx, stored.ReleaseID, scheduleReferences(stored))
	if err != nil {
		return Schedule{}, fmt.Errorf("read the release of schedule %s: %w", stored.ID, err)
	}
	evidence := EvidenceResult{
		ReleaseID: stored.ReleaseID, ReleaseVersion: stored.ReleaseVersion,
		Facts:      ReleaseFacts{Options: make(map[OptionID]domain.OptionFacts, len(read.Options))},
		PlaceNames: placeNames(read), OptionNames: optionNames(read),
	}
	for id, option := range read.Options {
		evidence.Facts.Options[OptionID(id)] = domain.OptionFacts{PlaceID: PlaceID(option.PlaceID), PriceVnd: Vnd(option.PriceVND), Effect: visitEffect(option.VisitChargeRelation)}
	}

	schedule := Schedule{
		ID: stored.ID, Mode: stored.Mode, Scope: IndividualTrip, CreatorDisplayName: stored.CreatorDisplayName,
		SavedAt: stored.SavedAt.UTC(), ReleaseVersion: stored.ReleaseVersion, BudgetAtAcceptanceVnd: stored.BudgetVnd,
		StartingPlace: placeView(evidence, PlaceID(stored.StartingPlaceID)),
	}
	for _, day := range stored.Days {
		date, err := parseLocalDate(day.Date)
		if err != nil {
			return Schedule{}, fmt.Errorf("trip date of schedule %s: %w", stored.ID, err)
		}
		schedule.Days = append(schedule.Days, TripDay{Date: date, OpensAtMinute: day.OpensAtMinute, ClosesAtMinute: day.ClosesAtMinute})
	}
	participantOrder := map[string]int{}
	for i, participant := range stored.Participants {
		participantOrder[participant.AccountID] = i
		schedule.Participants = append(schedule.Participants, ScheduleParticipant{
			ID: ParticipantID(participant.AccountID), DisplayName: participant.DisplayName, EstimateVnd: Vnd(participant.EstimateVnd),
		})
		schedule.TotalVnd += Vnd(participant.EstimateVnd)
	}

	stopPlaces := map[StopID]PlaceID{}
	for _, stop := range stored.Stops {
		stopPlaces[StopID(stop.StopID)] = PlaceID(stop.PlaceID)
		midnight := time.Date(stop.Date.Year, stop.Date.Month, stop.Date.Day, 0, 0, 0, 0, localZone)
		view := StopView{
			ID: StopID(stop.StopID), Place: placeView(evidence, PlaceID(stop.PlaceID)),
			StartMinute: int(stop.StartsAt.Sub(midnight) / time.Minute), EndMinute: int(stop.EndsAt.Sub(midnight) / time.Minute),
			Selections: []SelectionView{},
		}
		for _, option := range stop.Options {
			chooser := ParticipantID(option.AccountID)
			if n := len(view.Selections); n == 0 || view.Selections[n-1].ParticipantID != chooser {
				view.Selections = append(view.Selections, SelectionView{ParticipantID: chooser})
			}
			last := &view.Selections[len(view.Selections)-1]
			shown := optionView(evidence, OptionID(option.OptionID))
			// Only an Agent Mode schedule shows units. A Manual Mode selection is
			// stored as one unit and keeps its earlier response.
			if stored.Mode == AgentMode {
				shown.Quantity = option.Quantity
			}
			last.Options = append(last.Options, shown)
		}
		slices.SortStableFunc(view.Selections, func(a, b SelectionView) int {
			return cmp.Compare(participantOrder[string(a.ParticipantID)], participantOrder[string(b.ParticipantID)])
		})
		if n := len(schedule.Itinerary); n == 0 || schedule.Itinerary[n-1].Date != stop.Date {
			schedule.Itinerary = append(schedule.Itinerary, ItineraryDayView{Date: stop.Date})
		}
		day := &schedule.Itinerary[len(schedule.Itinerary)-1]
		day.Stops = append(day.Stops, view)
	}

	names := MessageNames{Places: evidence.PlaceNames, Options: evidence.OptionNames, StopPlaces: stopPlaces, OptionPlaces: map[OptionID]PlaceID{}}
	for id, option := range evidence.Facts.Options {
		names.OptionPlaces[id] = option.PlaceID
	}
	messages := Messages{Language: language, Names: names}
	for _, warning := range stored.Warnings {
		date, err := parseLocalDate(warning.Date)
		if err != nil {
			return Schedule{}, fmt.Errorf("warning date of schedule %s: %w", stored.ID, err)
		}
		domainWarning := Warning{Code: WarningCode(warning.Code), Date: date}
		view := ScheduleWarning{Code: warning.Code, Date: date, StopID: warning.StopID}
		if warning.CivilDate != nil {
			civil, err := parseLocalDate(*warning.CivilDate)
			if err != nil {
				return Schedule{}, fmt.Errorf("warning civil date of schedule %s: %w", stored.ID, err)
			}
			domainWarning.CivilDate, view.CivilDate = civil, &civil
		}
		if warning.StopID != nil {
			domainWarning.StopID = StopID(*warning.StopID)
		}
		view.Message = messages.Warning(domainWarning)
		schedule.Warnings = append(schedule.Warnings, view)
	}
	return schedule, nil
}

// scheduleReferences lists the places and options a stored schedule names.
func scheduleReferences(stored StoredSchedule) places.PlanningFactsRequest {
	request := places.PlanningFactsRequest{PlaceIDs: []string{stored.StartingPlaceID}}
	for _, stop := range stored.Stops {
		request.PlaceIDs = append(request.PlaceIDs, stop.PlaceID)
		for _, option := range stop.Options {
			request.OptionIDs = append(request.OptionIDs, option.OptionID)
		}
	}
	return request
}

// ErrScheduleNotFound reports a saved schedule that does not exist or that the
// viewer may not read. It is one error for both, so it reveals nothing.
var ErrScheduleNotFound = errors.New("schedule not found")

// View returns a saved schedule to a viewer who may read it, from the rows it
// was saved with: names and prices come from the release it was accepted with,
// never from the active release, so it keeps working while no release is
// active. Access is decided before anything is projected. An individual schedule
// is readable only by its creator; a group schedule by the current members of
// its group, decided by Travel Groups. A malformed identifier, an unknown
// schedule and a schedule the viewer may not read are one ErrScheduleNotFound.
func (s Saves) View(ctx context.Context, actor Actor, scheduleID string, language Language) (Schedule, error) {
	if !Eligible(actor) {
		return Schedule{}, ErrAccessDenied
	}
	if s.Store == nil || s.Releases == nil {
		return Schedule{}, errors.New("planning schedule sources are not configured")
	}
	id, ok := canonicalSessionID(scheduleID)
	if !ok {
		return Schedule{}, ErrScheduleNotFound
	}
	stored, err := s.Store.ReadSchedule(ctx, id)
	if err != nil {
		return Schedule{}, err
	}
	if stored.GroupID == nil {
		if stored.CreatorID != actor.AccountID {
			return Schedule{}, ErrScheduleNotFound
		}
		return s.project(ctx, actor, stored, language)
	}
	return s.viewGroupSchedule(ctx, actor, stored, language)
}

// viewGroupSchedule serves a group schedule to a current member of its group,
// whether or not they took part and whether or not its creator is still active.
// Travel Groups decides access first, by reading the group for the viewer, and
// only then is the schedule projected. The status is computed from the limits
// read now. A viewer the group refuses at either read is not a member any more,
// so the answer is ErrScheduleNotFound and never a schedule without its group or
// its status. Nothing here returns a cap.
func (s Saves) viewGroupSchedule(ctx context.Context, actor Actor, stored StoredSchedule, language Language) (Schedule, error) {
	if s.Choices == nil || s.Evaluator.Groups == nil {
		return Schedule{}, errors.New("planning group sources are not configured")
	}
	group, err := s.Choices.Read(ctx, actor, *stored.GroupID)
	if errors.Is(err, ErrGroupNotFound) {
		return Schedule{}, ErrScheduleNotFound
	}
	if err != nil {
		return Schedule{}, fmt.Errorf("read the group of schedule %s: %w", stored.ID, err)
	}
	current, err := s.Evaluator.Groups.Read(ctx, actor, *stored.GroupID)
	if errors.Is(err, ErrGroupNotFound) {
		return Schedule{}, ErrScheduleNotFound
	}
	if err != nil {
		return Schedule{}, fmt.Errorf("read the limits of the group of schedule %s: %w", stored.ID, err)
	}
	schedule, err := s.projectBody(ctx, stored, language)
	if err != nil {
		return Schedule{}, err
	}
	schedule.Scope = GroupTrip
	attachGroup(&schedule, group, current, stored.BudgetVnd, stored.RevisionNo, s.now())
	return schedule, nil
}
