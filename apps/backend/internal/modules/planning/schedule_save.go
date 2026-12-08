package planning

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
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

// StoredSchedule is a schedule as its rows say it, current revision only.
type StoredSchedule struct {
	ID                 string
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
}

// ScheduleStore saves and reads schedules. It is bound to the PostgreSQL
// adapter.
type ScheduleStore interface {
	// SaveSchedule runs one Save transaction. It takes the shared publication
	// locks, the creator's account row and the session row in that order, calls
	// decide, and stores what decide returns together with the replay mapping
	// and the session's move to saved. It returns the new schedule's ID.
	SaveSchedule(ctx context.Context, command SaveCommand, decide DecideSave) (string, error)
	// ReadSchedule returns the stored schedule.
	ReadSchedule(ctx context.Context, scheduleID string) (StoredSchedule, error)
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

// Schedule is an accepted schedule as it is read. It never carries a cap.
type Schedule struct {
	ID                    string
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

// SaveOutcome is a Save that was accepted.
type SaveOutcome struct {
	Schedule Schedule
}

// Saves saves reviewed drafts as schedules.
type Saves struct {
	Evaluator Evaluator
	Sessions  SessionStore
	Store     ScheduleStore
	Releases  AcceptedReleaseSource
	// Choices reads the name of a group schedule's group.
	Choices GroupChoicesSource
	// NewScheduleID makes the identity of a schedule. It defaults to a random
	// version 4 UUID.
	NewScheduleID func() string
}

// What the transaction refuses. They are plain errors on purpose: the
// transport answers them as a failure, and the documented problems for them
// belong to the order of checks of a Save.
var (
	errSaveRevisionStale   = errors.New("the submitted revisions are not the session's current ones")
	errSaveEstimateChanged = errors.New("the estimate is not the one that was reviewed")
)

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
	evaluation, err := record.evaluationRequest(actor, request.Language)
	if err != nil {
		return SaveOutcome{}, err
	}

	// One instant serves both evaluations and every time the Save stores.
	at := s.Evaluator.Now().UTC().Truncate(time.Microsecond)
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
		return SaveOutcome{}, err
	}
	schedule, err := s.read(ctx, actor, stored, request.Language)
	if err != nil {
		return SaveOutcome{}, err
	}
	return SaveOutcome{Schedule: schedule}, nil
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
// stores. It refuses, storing nothing, a submission whose revisions are no
// longer current, a draft that breaks a rule and an estimate that is not the
// one that was reviewed.
func (s Saves) accept(ctx context.Context, actor Actor, save SaveRequest, scheduleID string, at time.Time, forecasts replayedForecasts, locked LockedSave) (AcceptedSchedule, error) {
	if locked.Session.InputRevision != save.InputRevision || locked.Session.DraftRevision != save.DraftRevision {
		return AcceptedSchedule{}, errSaveRevisionStale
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
		return AcceptedSchedule{}, errSaveEstimateChanged
	}
	if result.Budget == nil {
		return AcceptedSchedule{}, errors.New("an accepted schedule needs an applicable budget")
	}

	accepted := AcceptedSchedule{
		ScheduleID: scheduleID, AcceptedAt: at, ReleaseID: evidence.ReleaseID,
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
// participant and then by option.
func acceptedOptions(stop Stop) []AcceptedOption {
	var options []AcceptedOption
	for _, participant := range slices.Sorted(maps.Keys(stop.Selections)) {
		for _, option := range slices.Sorted(slices.Values(stop.Selections[participant])) {
			options = append(options, AcceptedOption{AccountID: string(participant), OptionID: string(option)})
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

// project describes a stored schedule as it is read. Names and prices come
// from the release the schedule was accepted with, whichever release is active
// now, and warning messages are made in the viewer's language. A group
// schedule also carries the group and its current budget status, which the
// viewer's own view of the group supplies. It never returns a cap.
func (s Saves) project(ctx context.Context, actor Actor, stored StoredSchedule, language Language) (Schedule, error) {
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
			last.Options = append(last.Options, optionView(evidence, OptionID(option.OptionID)))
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

	if stored.GroupID != nil {
		group, err := s.Choices.Read(ctx, actor, *stored.GroupID)
		if err != nil {
			return Schedule{}, fmt.Errorf("read the group of schedule %s: %w", stored.ID, err)
		}
		current, err := s.Evaluator.Groups.Read(ctx, actor, *stored.GroupID)
		if err != nil {
			return Schedule{}, fmt.Errorf("read the limits of the group of schedule %s: %w", stored.ID, err)
		}
		status := CurrentBudgetStatus(schedule.Participants, current, stored.BudgetVnd)
		schedule.Scope, schedule.Group, schedule.BudgetStatus = GroupTrip, &StartedGroup{ID: group.GroupID, Name: group.Name}, &status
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
