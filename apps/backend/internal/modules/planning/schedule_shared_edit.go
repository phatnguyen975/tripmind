package planning

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

var (
	// ErrSharedScheduleRevisionStale reports a shared edit or update whose
	// expected revision no longer matches the schedule's current revision.
	ErrSharedScheduleRevisionStale = errors.New("shared schedule revision is stale")
	// ErrSharedScheduleRequired reports an attempt to evaluate or update an
	// individual schedule through the shared editing endpoints.
	ErrSharedScheduleRequired = errors.New("shared editing requires a group schedule")
)

// SharedScheduleUpdateCommand names one atomic shared schedule update
// transaction and its lock scopes.
type SharedScheduleUpdateCommand struct {
	ScheduleID       string
	GroupID          string
	EditorID         string
	ExpectedRevision int64
	// AccountIDs are the accounts whose rows the update locks FOR SHARE:
	// the editor and every saved participant, deduplicated and sorted ascending.
	AccountIDs []string
	// CoveredYears are the civil years the trip covers, ascending, whether or
	// not a calendar release exists for them.
	CoveredYears []int
	At           time.Time
}

// LockedSharedScheduleUpdate is what an update transaction reads once its
// publication, account, group, and schedule locks are held.
type LockedSharedScheduleUpdate struct {
	Current  StoredSchedule
	Evidence Evidence
	Group    *GroupInputs
	// AccountEligibility reports whether each locked account is currently an
	// active member.
	AccountEligibility map[string]bool
}

// AcceptedSharedUpdate is the complete successor revision to persist atomically.
type AcceptedSharedUpdate struct {
	NextRevisionNo   int64
	AcceptedAt       time.Time
	AcceptedBy       string
	ReleaseID        string
	OriginPlaceID    string
	StartDate        LocalDate
	EndDate          LocalDate
	Days             []DayDocument
	BudgetVnd        int64
	Warnings         []StoredWarning
	Weather          WeatherEvidence
	OriginatingRunID *string
	Participants     []AcceptedParticipant
	Stops            []AcceptedStop
	CalendarVersions []string
}

// DecideSharedScheduleUpdate runs inside the update transaction after all
// locks are held. It returns the successor revision or an error to roll back.
type DecideSharedScheduleUpdate func(ctx context.Context, locked LockedSharedScheduleUpdate) (AcceptedSharedUpdate, error)

// SharedScheduleOptionInput is one option selection in a proposed shared edit.
type SharedScheduleOptionInput struct {
	OptionID string
	Quantity int64
}

// SharedScheduleSelectionInput is one participant's option selections at a stop.
type SharedScheduleSelectionInput struct {
	ParticipantID string
	Options       []SharedScheduleOptionInput
}

// SharedScheduleStopInput is one stop in a proposed shared edit.
type SharedScheduleStopInput struct {
	StopID      string
	PlaceID     string
	StartMinute int
	EndMinute   int
	Selections  []SharedScheduleSelectionInput
}

// SharedScheduleDayInput is one trip day's proposed stops in visit order.
type SharedScheduleDayInput struct {
	Date  LocalDate
	Stops []SharedScheduleStopInput
}

// SharedScheduleEditRequest is a proposed replacement itinerary against an
// expected saved revision.
type SharedScheduleEditRequest struct {
	Revision  int64
	Itinerary []SharedScheduleDayInput
}

// SharedScheduleEvaluation is the backend evaluation of a proposed shared edit.
type SharedScheduleEvaluation struct {
	Revision              int64
	CurrentGroupBudgetVnd int64
	Result                EvaluationResult
	// ReviewDigest is non-nil when Result.Violations is empty.
	ReviewDigest *string
}

// SharedScheduleUpdateRequest is a reviewed update submission to a saved group
// schedule.
type SharedScheduleUpdateRequest struct {
	SharedScheduleEditRequest
	ReviewDigest string
	Language     Language
}

// SharedScheduleInvalidError reports a shared schedule update whose exact
// submitted proposal failed validation. Nothing was saved.
type SharedScheduleInvalidError struct {
	Evaluation SharedScheduleEvaluation
}

func (e *SharedScheduleInvalidError) Error() string {
	return "the submitted shared schedule is invalid"
}

// SharedScheduleReviewRequiredError reports a shared schedule update whose
// reviewDigest does not match the current evaluation of the submitted proposal.
type SharedScheduleReviewRequiredError struct {
	Evaluation SharedScheduleEvaluation
}

func (e *SharedScheduleReviewRequiredError) Error() string {
	return "a fresh review is required before updating this schedule"
}

// UpdateSharedSchedule validates, checks the review digest, and atomically
// accepts a successor revision of a saved group schedule.
func (s Saves) UpdateSharedSchedule(ctx context.Context, actor Actor, scheduleID string, request SharedScheduleUpdateRequest) (Schedule, error) {
	stored, err := s.authorizeSharedEdit(ctx, actor, scheduleID)
	if err != nil {
		return Schedule{}, err
	}
	canonicalDays, err := validateSharedScheduleEdit(stored, request.SharedScheduleEditRequest)
	if err != nil {
		if request.ReviewDigest == "" {
			var invalid *InvalidInputError
			if errors.As(err, &invalid) {
				invalid.Issues = append(invalid.Issues, FieldIssue{Pointer: "/reviewDigest", Code: IssueRequired})
			}
		}
		return Schedule{}, err
	}
	if request.ReviewDigest == "" {
		return Schedule{}, &InvalidInputError{Issues: []FieldIssue{{Pointer: "/reviewDigest", Code: IssueRequired}}}
	}
	if request.Revision != stored.RevisionNo {
		return Schedule{}, ErrSharedScheduleRevisionStale
	}
	evalReq, err := buildSharedEvaluationRequest(actor, stored, canonicalDays, request.Language)
	if err != nil {
		return Schedule{}, err
	}

	// Fetch forecast evidence outside the write transaction and cache it so the
	// locked re-evaluation makes zero network calls.
	cachedForecasts := &cachedForecastSource{inner: s.Evaluator.Forecasts, entries: map[[2]float64]cachedForecastEntry{}}
	preEvalRunner := s.Evaluator
	preEvalRunner.Forecasts = cachedForecasts
	preEval, _, err := preEvalRunner.evaluate(ctx, evalReq)
	if errors.Is(err, ErrGroupNotFound) {
		return Schedule{}, ErrScheduleNotFound
	}
	if err != nil {
		return Schedule{}, err
	}
	if len(preEval.overflows) > 0 {
		return Schedule{}, &InvalidInputError{Issues: overflowIssues(preEval.overflows)}
	}
	preSharedEval := buildSharedScheduleEvaluation(stored.ID, stored.RevisionNo, canonicalDays, preEval)
	if len(preEval.Violations) > 0 {
		return Schedule{}, &SharedScheduleInvalidError{Evaluation: preSharedEval}
	}
	if preSharedEval.ReviewDigest == nil || *preSharedEval.ReviewDigest != request.ReviewDigest {
		return Schedule{}, &SharedScheduleReviewRequiredError{Evaluation: preSharedEval}
	}

	accountIDs := sharedUpdateAccountIDs(actor.AccountID, stored.Participants)
	years := coveredYears(EvidenceRequest{Days: evalReq.Days, Itinerary: evalReq.Itinerary, StartPlaceID: evalReq.StartPlaceID})
	cmd := SharedScheduleUpdateCommand{
		ScheduleID:       stored.ID,
		GroupID:          *stored.GroupID,
		EditorID:         actor.AccountID,
		ExpectedRevision: stored.RevisionNo,
		AccountIDs:       accountIDs,
		CoveredYears:     years,
		At:               s.now().UTC(),
	}

	committed, err := s.Store.UpdateSharedSchedule(ctx, cmd, func(txCtx context.Context, locked LockedSharedScheduleUpdate) (AcceptedSharedUpdate, error) {
		if locked.Current.RevisionNo != request.Revision {
			return AcceptedSharedUpdate{}, ErrSharedScheduleRevisionStale
		}
		if locked.Group == nil {
			return AcceptedSharedUpdate{}, ErrScheduleNotFound
		}
		groupInputs := applyAccountEligibility(*locked.Group, locked.AccountEligibility)
		txEvalRunner := s.Evaluator
		txEvalRunner.Evidence = locked.Evidence
		txEvalRunner.Groups = lockedGroup{inputs: groupInputs}
		txEvalRunner.Forecasts = cachedForecasts
		txEvalRunner.Now = func() time.Time { return cmd.At }

		txEval, txEvidence, err := txEvalRunner.evaluate(txCtx, evalReq)
		if err != nil {
			return AcceptedSharedUpdate{}, err
		}
		if len(txEval.overflows) > 0 {
			return AcceptedSharedUpdate{}, &InvalidInputError{Issues: overflowIssues(txEval.overflows)}
		}
		txSharedEval := buildSharedScheduleEvaluation(locked.Current.ID, locked.Current.RevisionNo, canonicalDays, txEval)
		if len(txEval.Violations) > 0 {
			return AcceptedSharedUpdate{}, &SharedScheduleInvalidError{Evaluation: txSharedEval}
		}
		if txSharedEval.ReviewDigest == nil || *txSharedEval.ReviewDigest != request.ReviewDigest {
			return AcceptedSharedUpdate{}, &SharedScheduleReviewRequiredError{Evaluation: txSharedEval}
		}
		if txEval.Budget == nil {
			return AcceptedSharedUpdate{}, errors.New("an accepted shared update needs an applicable budget")
		}
		return s.buildAcceptedSharedUpdate(actor.AccountID, locked.Current, groupInputs, canonicalDays, txEval, txEvidence), nil
	})
	if err != nil {
		return Schedule{}, err
	}
	return s.project(ctx, actor, committed, request.Language)
}

func (s Saves) buildAcceptedSharedUpdate(editorID string, current StoredSchedule, group GroupInputs, canonicalDays []SharedScheduleDayInput, eval EvaluationResult, evidence EvidenceResult) AcceptedSharedUpdate {
	acceptedStopsByID := make(map[string]string, len(current.Stops))
	for _, st := range current.Stops {
		acceptedStopsByID[st.StopID] = st.PlaceID
	}
	startDate := current.Stops[0].Date
	endDate := current.Stops[len(current.Stops)-1].Date
	if len(current.Days) > 0 {
		if d0, err := parseLocalDate(current.Days[0].Date); err == nil {
			startDate = d0
		}
		if dn, err := parseLocalDate(current.Days[len(current.Days)-1].Date); err == nil {
			endDate = dn
		}
	}
	accepted := AcceptedSharedUpdate{
		NextRevisionNo:   current.RevisionNo + 1,
		AcceptedAt:       eval.EvaluatedAt,
		AcceptedBy:       editorID,
		ReleaseID:        evidence.ReleaseID,
		OriginPlaceID:    current.StartingPlaceID,
		StartDate:        startDate,
		EndDate:          endDate,
		Days:             current.Days,
		BudgetVnd:        int64(eval.Budget.AmountVnd),
		Weather:          weatherEvidence(eval.Forecasts),
		OriginatingRunID: current.OriginatingRunID,
	}
	for _, w := range eval.Warnings {
		accepted.Warnings = append(accepted.Warnings, storedWarning(w.Warning))
	}
	for _, p := range eval.Participants {
		accepted.Participants = append(accepted.Participants, AcceptedParticipant{
			AccountID:   string(p.ParticipantID),
			EstimateVnd: int64(p.EstimateVnd),
			CapVnd:      group.capOf(p.ParticipantID),
		})
	}
	for _, day := range canonicalDays {
		midnight := time.Date(day.Date.Year, day.Date.Month, day.Date.Day, 0, 0, 0, 0, localZone)
		for pos, stop := range day.Stops {
			stopID := stop.StopID
			if prevPlace, ok := acceptedStopsByID[stopID]; !ok || prevPlace != stop.PlaceID {
				stopID = s.newScheduleID()
			}
			var options []AcceptedOption
			for _, sel := range stop.Selections {
				for _, opt := range sel.Options {
					options = append(options, AcceptedOption{
						AccountID: sel.ParticipantID,
						OptionID:  opt.OptionID,
						Quantity:  opt.Quantity,
					})
				}
			}
			accepted.Stops = append(accepted.Stops, AcceptedStop{
				StopID:   stopID,
				Date:     day.Date,
				Position: pos + 1,
				StartsAt: midnight.Add(time.Duration(stop.StartMinute) * time.Minute).UTC(),
				EndsAt:   midnight.Add(time.Duration(stop.EndMinute) * time.Minute).UTC(),
				PlaceID:  stop.PlaceID,
				Options:  options,
			})
		}
	}
	for _, cal := range evidence.Calendars {
		accepted.CalendarVersions = append(accepted.CalendarVersions, cal.Version)
	}
	return accepted
}

func sharedUpdateAccountIDs(editorID string, participants []StoredParticipant) []string {
	seen := make(map[string]struct{}, len(participants)+1)
	seen[editorID] = struct{}{}
	for _, p := range participants {
		seen[p.AccountID] = struct{}{}
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func applyAccountEligibility(group GroupInputs, eligibility map[string]bool) GroupInputs {
	if len(eligibility) == 0 {
		return group
	}
	members := make([]GroupMember, len(group.Members))
	for i, m := range group.Members {
		if ok, seen := eligibility[m.AccountID]; seen && !ok {
			m.Eligible = false
		}
		members[i] = m
	}
	group.Members = members
	return group
}

type cachedForecastEntry struct {
	forecast CellForecast
	err      error
}

type cachedForecastSource struct {
	inner   ForecastSource
	mu      sync.Mutex
	entries map[[2]float64]cachedForecastEntry
}

func (c *cachedForecastSource) Forecast(ctx context.Context, lat, lon float64) (CellForecast, error) {
	key := [2]float64{lat, lon}
	c.mu.Lock()
	if entry, ok := c.entries[key]; ok {
		c.mu.Unlock()
		return entry.forecast, entry.err
	}
	c.mu.Unlock()

	forecast, err := c.inner.Forecast(ctx, lat, lon)
	if err == nil || !errors.Is(err, context.Canceled) {
		c.mu.Lock()
		c.entries[key] = cachedForecastEntry{forecast: forecast, err: err}
		c.mu.Unlock()
	}
	return forecast, err
}

// EvaluateSharedEdit evaluates a proposed update to a saved group schedule
// using the active checked release, applicable holiday calendars, forecast,
// current group budget and participant caps, and the schedule's original mode.
func (s Saves) EvaluateSharedEdit(ctx context.Context, actor Actor, scheduleID string, request SharedScheduleEditRequest, language Language) (SharedScheduleEvaluation, error) {
	stored, err := s.authorizeSharedEdit(ctx, actor, scheduleID)
	if err != nil {
		return SharedScheduleEvaluation{}, err
	}
	canonicalDays, err := validateSharedScheduleEdit(stored, request)
	if err != nil {
		return SharedScheduleEvaluation{}, err
	}
	if request.Revision != stored.RevisionNo {
		return SharedScheduleEvaluation{}, ErrSharedScheduleRevisionStale
	}
	evalReq, err := buildSharedEvaluationRequest(actor, stored, canonicalDays, language)
	if err != nil {
		return SharedScheduleEvaluation{}, err
	}
	eval, _, err := s.Evaluator.evaluate(ctx, evalReq)
	if errors.Is(err, ErrGroupNotFound) {
		return SharedScheduleEvaluation{}, ErrScheduleNotFound
	}
	if err != nil {
		return SharedScheduleEvaluation{}, err
	}
	if len(eval.overflows) > 0 {
		return SharedScheduleEvaluation{}, &InvalidInputError{Issues: overflowIssues(eval.overflows)}
	}
	return buildSharedScheduleEvaluation(stored.ID, stored.RevisionNo, canonicalDays, eval), nil
}

func (s Saves) authorizeSharedEdit(ctx context.Context, actor Actor, scheduleID string) (StoredSchedule, error) {
	if !Eligible(actor) {
		return StoredSchedule{}, ErrAccessDenied
	}
	if s.Store == nil {
		return StoredSchedule{}, errors.New("planning schedule store is not configured")
	}
	id, ok := canonicalSessionID(scheduleID)
	if !ok {
		return StoredSchedule{}, ErrScheduleNotFound
	}
	stored, err := s.Store.ReadSchedule(ctx, id)
	if err != nil {
		return StoredSchedule{}, err
	}
	if stored.GroupID == nil {
		if stored.CreatorID == actor.AccountID {
			return StoredSchedule{}, ErrSharedScheduleRequired
		}
		return StoredSchedule{}, ErrScheduleNotFound
	}
	if s.Evaluator.Groups == nil {
		return StoredSchedule{}, errors.New("planning group source is not configured")
	}
	if _, err := s.Evaluator.Groups.Read(ctx, actor, *stored.GroupID); errors.Is(err, ErrGroupNotFound) {
		return StoredSchedule{}, ErrScheduleNotFound
	} else if err != nil {
		return StoredSchedule{}, fmt.Errorf("read group limits for schedule %s: %w", stored.ID, err)
	}
	return stored, nil
}

func validateSharedScheduleEdit(stored StoredSchedule, request SharedScheduleEditRequest) ([]SharedScheduleDayInput, error) {
	var issues []FieldIssue
	if request.Revision < 1 {
		issues = append(issues, FieldIssue{Pointer: "/revision", Code: IssueInvalid})
	}
	allowedDates := make(map[string]bool, len(stored.Days))
	for _, day := range stored.Days {
		allowedDates[day.Date] = true
	}
	acceptedStops := make(map[string]string, len(stored.Stops))
	for _, stop := range stored.Stops {
		acceptedStops[stop.StopID] = stop.PlaceID
	}
	savedParticipants := make(map[string]bool, len(stored.Participants))
	for _, p := range stored.Participants {
		savedParticipants[p.AccountID] = true
	}

	seenDates := make(map[string]bool, len(request.Itinerary))
	seenStops := make(map[string]bool)
	prevDate := ""
	canonical := make([]SharedScheduleDayInput, len(request.Itinerary))

	for i, day := range request.Itinerary {
		dateStr := day.Date.String()
		if !allowedDates[dateStr] || seenDates[dateStr] || (i > 0 && dateStr <= prevDate) {
			issues = append(issues, FieldIssue{Pointer: fmt.Sprintf("/itinerary/%d/date", i), Code: IssueInvalid})
		}
		seenDates[dateStr] = true
		prevDate = dateStr

		if len(day.Stops) == 0 {
			issues = append(issues, FieldIssue{Pointer: fmt.Sprintf("/itinerary/%d/stops", i), Code: IssueInvalid})
		}
		stops := make([]SharedScheduleStopInput, len(day.Stops))
		for j, stop := range day.Stops {
			canonStopID, ok := canonicalSessionID(stop.StopID)
			if !ok || seenStops[canonStopID] {
				issues = append(issues, FieldIssue{Pointer: fmt.Sprintf("/itinerary/%d/stops/%d/stopId", i, j), Code: IssueInvalid})
			} else {
				seenStops[canonStopID] = true
			}
			if acceptedPlace, exists := acceptedStops[canonStopID]; exists && acceptedPlace != stop.PlaceID {
				issues = append(issues, FieldIssue{Pointer: fmt.Sprintf("/itinerary/%d/stops/%d/placeId", i, j), Code: IssueInvalid})
			}
			if stop.StartMinute < 0 || stop.StartMinute >= 2880 {
				issues = append(issues, FieldIssue{Pointer: fmt.Sprintf("/itinerary/%d/stops/%d/startMinute", i, j), Code: IssueInvalid})
			}
			if stop.EndMinute <= stop.StartMinute || stop.EndMinute > 2880 {
				issues = append(issues, FieldIssue{Pointer: fmt.Sprintf("/itinerary/%d/stops/%d/endMinute", i, j), Code: IssueInvalid})
			}
			seenParticipants := make(map[string]bool, len(stop.Selections))
			selections := make([]SharedScheduleSelectionInput, len(stop.Selections))
			for k, sel := range stop.Selections {
				canonPartID, ok := canonicalSessionID(sel.ParticipantID)
				if !ok || !savedParticipants[canonPartID] || seenParticipants[canonPartID] {
					issues = append(issues, FieldIssue{Pointer: fmt.Sprintf("/itinerary/%d/stops/%d/selections/%d/participantId", i, j, k), Code: IssueInvalid})
				} else {
					seenParticipants[canonPartID] = true
				}
				if len(sel.Options) == 0 {
					issues = append(issues, FieldIssue{Pointer: fmt.Sprintf("/itinerary/%d/stops/%d/selections/%d/options", i, j, k), Code: IssueInvalid})
				}
				seenOptions := make(map[string]bool, len(sel.Options))
				options := make([]SharedScheduleOptionInput, len(sel.Options))
				for m, opt := range sel.Options {
					if opt.OptionID == "" || seenOptions[opt.OptionID] {
						issues = append(issues, FieldIssue{Pointer: fmt.Sprintf("/itinerary/%d/stops/%d/selections/%d/options/%d/optionId", i, j, k, m), Code: IssueInvalid})
					} else {
						seenOptions[opt.OptionID] = true
					}
					if opt.Quantity < 1 || (stored.Mode == ManualMode && opt.Quantity != 1) {
						issues = append(issues, FieldIssue{Pointer: fmt.Sprintf("/itinerary/%d/stops/%d/selections/%d/options/%d/quantity", i, j, k, m), Code: IssueInvalid})
					}
					options[m] = opt
				}
				selections[k] = SharedScheduleSelectionInput{ParticipantID: canonPartID, Options: options}
			}
			stops[j] = SharedScheduleStopInput{
				StopID: canonStopID, PlaceID: stop.PlaceID,
				StartMinute: stop.StartMinute, EndMinute: stop.EndMinute, Selections: selections,
			}
		}
		canonical[i] = SharedScheduleDayInput{Date: day.Date, Stops: stops}
	}
	if len(issues) > 0 {
		return nil, &InvalidInputError{Issues: issues}
	}
	return canonical, nil
}

func buildSharedEvaluationRequest(actor Actor, stored StoredSchedule, canonicalDays []SharedScheduleDayInput, language Language) (EvaluationRequest, error) {
	days := make([]TripDay, len(stored.Days))
	for i, d := range stored.Days {
		date, err := parseLocalDate(d.Date)
		if err != nil {
			return EvaluationRequest{}, fmt.Errorf("stored day date of schedule %s: %w", stored.ID, err)
		}
		days[i] = TripDay{Date: date, OpensAtMinute: d.OpensAtMinute, ClosesAtMinute: d.ClosesAtMinute}
	}
	participants := make([]ParticipantID, len(stored.Participants))
	for i, p := range stored.Participants {
		participants[i] = ParticipantID(p.AccountID)
	}
	itinerary := make([]ItineraryDate, len(canonicalDays))
	for i, day := range canonicalDays {
		stops := make([]Stop, len(day.Stops))
		for j, stop := range day.Stops {
			selections := make(map[ParticipantID][]OptionID, len(stop.Selections))
			quantities := make(map[ParticipantID]map[OptionID]domain.Quantity, len(stop.Selections))
			for _, sel := range stop.Selections {
				pid := ParticipantID(sel.ParticipantID)
				optIDs := make([]OptionID, len(sel.Options))
				qtyMap := make(map[OptionID]domain.Quantity, len(sel.Options))
				for m, opt := range sel.Options {
					oid := OptionID(opt.OptionID)
					optIDs[m] = oid
					qtyMap[oid] = domain.Quantity(opt.Quantity)
				}
				selections[pid] = optIDs
				quantities[pid] = qtyMap
			}
			stops[j] = Stop{
				ID:          StopID(stop.StopID),
				PlaceID:     PlaceID(stop.PlaceID),
				StartMinute: stop.StartMinute,
				EndMinute:   stop.EndMinute,
				Selections:  selections,
				Quantities:  quantities,
			}
		}
		itinerary[i] = ItineraryDate{Date: day.Date, Stops: stops}
	}
	return EvaluationRequest{
		Actor:        actor,
		Mode:         GroupTrip,
		GroupID:      *stored.GroupID,
		PlanningMode: stored.Mode,
		Days:         days,
		StartPlaceID: PlaceID(stored.StartingPlaceID),
		Participants: participants,
		Itinerary:    itinerary,
		Language:     language,
	}, nil
}

func overflowIssues(overflows []domain.Overflow) []FieldIssue {
	issues := make([]FieldIssue, 0, len(overflows))
	for range overflows {
		issues = append(issues, FieldIssue{Pointer: "/itinerary", Code: IssueInvalid})
	}
	return issues
}

func buildSharedScheduleEvaluation(scheduleID string, revision int64, canonicalDays []SharedScheduleDayInput, eval EvaluationResult) SharedScheduleEvaluation {
	var budgetVnd int64
	if eval.Budget != nil {
		budgetVnd = int64(eval.Budget.AmountVnd)
	}
	var digest *string
	if len(eval.Violations) == 0 {
		d := sharedEditReviewDigest(scheduleID, revision, eval.ReleaseVersion, canonicalDays, eval.TotalVnd, eval.Participants)
		digest = &d
	}
	return SharedScheduleEvaluation{
		Revision:              revision,
		CurrentGroupBudgetVnd: budgetVnd,
		Result:                eval,
		ReviewDigest:          digest,
	}
}

type sharedDigestDay struct {
	Date  string             `json:"date"`
	Stops []sharedDigestStop `json:"stops"`
}

type sharedDigestStop struct {
	EndMinute   int                     `json:"endMinute"`
	PlaceID     string                  `json:"placeId"`
	Selections  []sharedDigestSelection `json:"selections"`
	StartMinute int                     `json:"startMinute"`
	StopID      string                  `json:"stopId"`
}

type sharedDigestSelection struct {
	Options       []sharedDigestOption `json:"options"`
	ParticipantID string               `json:"participantId"`
}

type sharedDigestOption struct {
	OptionID string `json:"optionId"`
	Quantity int64  `json:"quantity"`
}

type sharedDigestParticipant struct {
	EstimateVnd   int64  `json:"estimateVnd"`
	ParticipantID string `json:"participantId"`
}

type sharedDigestDocument struct {
	Itinerary    []sharedDigestDay         `json:"itinerary"`
	Participants []sharedDigestParticipant `json:"participants"`
	Release      string                    `json:"release"`
	Revision     int64                     `json:"revision"`
	ScheduleID   string                    `json:"scheduleId"`
	TotalVnd     int64                     `json:"totalVnd"`
}

func sharedEditReviewDigest(scheduleID string, revision int64, releaseVersion string, days []SharedScheduleDayInput, totalVnd Vnd, participants []ParticipantEstimate) string {
	doc := sharedDigestDocument{
		Itinerary:    make([]sharedDigestDay, len(days)),
		Participants: make([]sharedDigestParticipant, len(participants)),
		Release:      releaseVersion,
		Revision:     revision,
		ScheduleID:   scheduleID,
		TotalVnd:     int64(totalVnd),
	}
	for i, d := range days {
		stops := make([]sharedDigestStop, len(d.Stops))
		for j, s := range d.Stops {
			sels := make([]sharedDigestSelection, len(s.Selections))
			for k, sel := range s.Selections {
				opts := make([]sharedDigestOption, len(sel.Options))
				for m, opt := range sel.Options {
					opts[m] = sharedDigestOption{OptionID: opt.OptionID, Quantity: opt.Quantity}
				}
				sels[k] = sharedDigestSelection{Options: opts, ParticipantID: sel.ParticipantID}
			}
			stops[j] = sharedDigestStop{
				EndMinute: s.EndMinute, PlaceID: s.PlaceID, Selections: sels,
				StartMinute: s.StartMinute, StopID: s.StopID,
			}
		}
		doc.Itinerary[i] = sharedDigestDay{Date: d.Date.String(), Stops: stops}
	}
	for i, p := range participants {
		doc.Participants[i] = sharedDigestParticipant{
			EstimateVnd: int64(p.EstimateVnd), ParticipantID: string(p.ParticipantID),
		}
	}
	var canonical bytes.Buffer
	encoder := json.NewEncoder(&canonical)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(doc); err != nil {
		panic("shared edit review digest: " + err.Error())
	}
	sum := sha256.Sum256(bytes.TrimSuffix(canonical.Bytes(), []byte("\n")))
	return "r1." + hex.EncodeToString(sum[:16])
}
