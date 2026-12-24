package planning

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

// Limits of a draft.
const (
	// MaxStopsPerDate is the most stops one itinerary date holds.
	MaxStopsPerDate = 12
)

// Planning event kinds a write records.
const (
	EventDraftEdited        = "draft_edited"
	EventInputsChanged      = "inputs_changed"
	EventViolationsObserved = "violations_observed"
)

// ErrRevisionStale reports a write based on a revision that is no longer
// current. A store that returns it also returns the current record.
var ErrRevisionStale = errors.New("the revision is not current")

// StaleRevisionError reports a revision-checked write that was refused because
// the session changed: nothing was written. It carries the current values so the
// client can rebase without another read.
type StaleRevisionError struct {
	InputRevision int64
	DraftRevision int64
	// Itinerary is the stored draft as it is described to the creator.
	Itinerary []ItineraryDayView
}

func (e *StaleRevisionError) Error() string { return "the planning revision is stale" }

// RevisionBasis names the revision a write is checked against.
type RevisionBasis string

const (
	// InputBasis checks input_revision, as a change of the trip inputs does.
	InputBasis RevisionBasis = "input"
	// DraftBasis checks draft_revision, as a draft edit does.
	DraftBasis RevisionBasis = "draft"
)

// SessionEvent is a planning event a store has committed. It carries no names,
// email addresses, caps or free text, so it can be logged.
type SessionEvent struct {
	SessionID string
	// Mode is empty for a rejected Save, which does not read it.
	Mode          string
	Kind          string
	At            time.Time
	InputRevision int64
	DraftRevision int64
	// Reason is why a Save was rejected.
	Reason string
	// Codes are the violation codes the event observed.
	Codes []string
}

// SessionEdit is one accepted change of an open session.
type SessionEdit struct {
	SessionID string
	CreatorID string
	// Basis and ExpectedRevision are the revision the client edited.
	Basis            RevisionBasis
	ExpectedRevision int64
	// ExpectedDraftRevision, when not 0, is a draft revision the change must
	// also find. A change of the inputs that rewrites the draft sets it, so an
	// edit of the draft that lands between the read and the write is not lost.
	ExpectedDraftRevision int64
	// ExpectedInputRevision protects an edit evaluated before inputs changed.
	ExpectedInputRevision int64
	// Request and Draft replace the stored documents when not nil.
	Request *RequestDocument
	Draft   *DraftDocument
	// AdvanceInput and AdvanceDraft say which revisions the change advances.
	AdvanceInput bool
	AdvanceDraft bool
	// Event is EventDraftEdited or EventInputsChanged.
	Event string
	// At is the update time and the time of the events.
	At time.Time
	// ViolationCodes are the distinct codes of the resulting evaluation's
	// violations. A store records them once for the new revision pair and
	// records nothing when there are none.
	ViolationCodes []string
}

// DraftEditSelection is the options a participant selected at a stop as sent:
// OptionIDs for single units or Options with quantities. Options is nil unless
// quantities were sent.
type DraftEditSelection struct {
	ParticipantID string
	OptionIDs     []string
	Options       []DraftOption
}

// selected lists the sent options in order, an option ID as one unit.
func (s DraftEditSelection) selected() []DraftOption {
	if s.Options != nil {
		return slices.Clone(s.Options)
	}
	return DraftSelection{OptionIDs: s.OptionIDs}.Selected()
}

// optionPointer locates the m-th option of the selection at the pointer: its
// identifier, or the field named in the quantity form.
func (s DraftEditSelection) optionPointer(at string, m int, field string) string {
	if s.Options != nil {
		return fmt.Sprintf("%s/options/%d/%s", at, m, field)
	}
	return fmt.Sprintf("%s/optionIds/%d", at, m)
}

// DraftEditStop is one stop of a submitted draft.
type DraftEditStop struct {
	// StopID is the existing stop to keep, or empty for a new stop.
	StopID      string
	PlaceID     PlaceID
	StartMinute int
	EndMinute   int
	Selections  []DraftEditSelection
}

// DraftEditDate is one itinerary date of a submitted draft.
type DraftEditDate struct {
	Date  LocalDate
	Stops []DraftEditStop
}

// DraftEditRequest is a request to replace the draft of a session.
type DraftEditRequest struct {
	// DraftRevision is the revision edited, or 0 when none was sent.
	DraftRevision int64
	Itinerary     []DraftEditDate
	Language      Language
	// Issues are the inputs the transport could not decode.
	Issues []FieldIssue
}

// ReplaceDraft replaces the whole draft of the actor's open session when the
// revision is current. It checks, in order: access, that the session is the
// actor's, that it is open, that the revision is current, that a checked
// release is active when the draft introduces a place or option, and then the
// draft's structure. Every draft that passes is stored, whatever planning rules
// it breaks: the evaluation reports those. The edit is written, with its events,
// in one transaction before the response, and the response carries the
// evaluation of the stored draft.
func (s Sessions) ReplaceDraft(ctx context.Context, actor Actor, sessionID string, request DraftEditRequest) (Session, error) {
	record, err := s.find(ctx, actor, sessionID)
	if err != nil {
		return Session{}, err
	}
	if record.State != StateOpen {
		return Session{}, &SessionClosedError{State: record.State, ScheduleID: record.ScheduleID}
	}
	if request.DraftRevision != 0 && request.DraftRevision != record.DraftRevision {
		return Session{}, s.stale(ctx, actor, record)
	}
	if len(request.Issues) > 0 {
		return Session{}, &InvalidInputError{Issues: request.Issues}
	}

	plan := planDraft(record, request, s.newStopID())
	released, err := s.introduced(ctx, plan)
	if err != nil {
		return Session{}, err
	}
	if issues := plan.issues(released); len(issues) > 0 {
		return Session{}, &InvalidInputError{Issues: issues}
	}

	next, now := record, s.Evaluator.Now()
	draft := plan.document()
	next.Draft, next.DraftRevision, next.UpdatedAt = draft, record.DraftRevision+1, now
	evaluation, err := next.evaluationRequest(actor, request.Language)
	if err != nil {
		return Session{}, err
	}
	outcome, err := s.assess(ctx, next, evaluation)
	if err != nil {
		return Session{}, err
	}
	// Amounts are checked against the active release, so only when there is
	// one.
	if record.Mode == AgentMode && outcome.evaluation != nil {
		if issues := plan.overflowIssues(outcome.evaluation.overflows); len(issues) > 0 {
			return Session{}, &InvalidInputError{Issues: issues}
		}
	}

	edit := SessionEdit{
		SessionID: record.ID, CreatorID: record.CreatorID, Basis: DraftBasis, ExpectedRevision: record.DraftRevision,
		Draft: &draft, AdvanceDraft: true, Event: EventDraftEdited, At: now, ViolationCodes: violationCodes(outcome.evaluation),
	}
	if record.Mode == AgentMode {
		edit.ExpectedInputRevision = record.InputRevision
	}
	saved, err := s.Store.EditSession(ctx, edit)
	if errors.Is(err, ErrRevisionStale) {
		return Session{}, s.stale(ctx, actor, saved)
	}
	if err != nil {
		return Session{}, err
	}
	return s.compose(ctx, actor, saved, evaluation, outcome)
}

// violationCodes lists the distinct codes of an evaluation's violations in the
// order they are reported, as events record them: scheduleEmpty is left out, so
// an evaluation whose only violation is an empty draft has none (D-10). It is
// nil when there is no evaluation or nothing to record.
func violationCodes(evaluation *EvaluationResult) []string {
	if evaluation == nil {
		return nil
	}
	var codes []string
	for _, violation := range evaluation.Violations {
		if violation.Code != "scheduleEmpty" && !slices.Contains(codes, string(violation.Code)) {
			codes = append(codes, string(violation.Code))
		}
	}
	return codes
}

// stale builds the refusal of a write based on an old revision from the
// session as it is now.
func (s Sessions) stale(ctx context.Context, actor Actor, current SessionRecord) error {
	request, err := current.evaluationRequest(actor, Vietnamese)
	if err != nil {
		return err
	}
	evidence, err := s.Evaluator.Evidence.Describe(ctx, EvidenceRequest{Days: request.Days, Itinerary: request.Itinerary, StartPlaceID: request.StartPlaceID})
	if err != nil {
		return err
	}
	return &StaleRevisionError{
		InputRevision: current.InputRevision, DraftRevision: current.DraftRevision,
		Itinerary: itineraryView(current.Draft, request.Itinerary, evidence, current.Mode == AgentMode),
	}
}

func (s Sessions) newStopID() func() string {
	if s.NewStopID != nil {
		return s.NewStopID
	}
	return randomUUID
}

// randomUUID is a random version 4 UUID.
func randomUUID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		panic(fmt.Sprintf("read random bytes: %v", err)) // the system source of randomness is unavailable
	}
	raw[6], raw[8] = raw[6]&0x0f|0x40, raw[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:])
}

// introduced reads the release for the places and options the draft adds to
// the stored one. It returns what the active release holds of them, nothing when
// the draft introduces none, and ErrReleaseUnavailable when it introduces some
// while no release is active.
func (s Sessions) introduced(ctx context.Context, plan *draftPlan) (places.PlanningFactsResult, error) {
	if len(plan.newPlaces) == 0 && len(plan.newOptions) == 0 {
		return places.PlanningFactsResult{}, nil
	}
	if s.Evaluator.Evidence.Releases == nil {
		return places.PlanningFactsResult{}, errors.New("planning evidence sources are not configured")
	}
	read, err := s.Evaluator.Evidence.Releases.Read(ctx, places.PlanningFactsRequest{PlaceIDs: plan.newPlaces, OptionIDs: plan.newOptions})
	switch {
	case errors.Is(err, places.ErrUnavailable):
		return places.PlanningFactsResult{}, ErrReleaseUnavailable
	case err != nil:
		return places.PlanningFactsResult{}, fmt.Errorf("read release facts: %w", err)
	}
	return read, nil
}

// plannedStop is a submitted stop with the identity the stored draft gets.
type plannedStop struct {
	id        string
	submitted DraftEditStop
	renewed   bool
	movedDate bool
}

type plannedDate struct {
	submitted DraftEditDate
	stops     []plannedStop
}

// draftPlan is a submitted draft compared with the stored one.
type draftPlan struct {
	record *SessionRecord
	dates  []plannedDate
	// newPlaces and newOptions are the places and options the draft adds to
	// the stored one, each once, in draft order.
	newPlaces  []string
	newOptions []string
	// kept are the stored stops by identity.
	kept map[string]storedStop
}

type storedStop struct {
	date  string
	place string
}

// planDraft gives every submitted stop its identity: a stop sent with the
// identity of a stored stop keeps it unless its place changed, and any other
// stop gets a new one. A stop whose place changed drops its selections.
func planDraft(record SessionRecord, request DraftEditRequest, newID func() string) *draftPlan {
	plan := &draftPlan{record: &record, kept: map[string]storedStop{}}
	knownPlaces, knownOptions := map[string]bool{}, map[string]bool{}
	for _, date := range record.Draft.Itinerary {
		for _, stop := range date.Stops {
			plan.kept[stop.StopID] = storedStop{date: date.Date, place: stop.PlaceID}
			knownPlaces[stop.PlaceID] = true
			for _, selection := range stop.Selections {
				for _, option := range selection.Selected() {
					knownOptions[option.OptionID] = true
				}
			}
		}
	}
	for _, submitted := range request.Itinerary {
		date := plannedDate{submitted: submitted}
		for _, stop := range submitted.Stops {
			planned := plannedStop{submitted: stop}
			existing, found := plan.kept[stop.StopID]
			switch {
			case stop.StopID != "" && found && existing.place == string(stop.PlaceID):
				planned.id = stop.StopID
				planned.movedDate = existing.date != submitted.Date.String()
			case stop.StopID != "" && found:
				planned.id, planned.renewed = newID(), true
			default:
				planned.id = newID()
			}
			if !knownPlaces[string(stop.PlaceID)] {
				knownPlaces[string(stop.PlaceID)] = true
				plan.newPlaces = append(plan.newPlaces, string(stop.PlaceID))
			}
			if !planned.renewed {
				for _, selection := range stop.Selections {
					for _, option := range selection.selected() {
						if !knownOptions[option.OptionID] {
							knownOptions[option.OptionID] = true
							plan.newOptions = append(plan.newOptions, option.OptionID)
						}
					}
				}
			}
			date.stops = append(date.stops, planned)
		}
		plan.dates = append(plan.dates, date)
	}
	return plan
}

// issues lists every structural error of the draft with the pointer of the
// offending item, in the order of the draft. A stop whose place changed is
// replaced, so its discarded selections are not examined.
func (p *draftPlan) issues(released places.PlanningFactsResult) []FieldIssue {
	issues := &issueList{seen: map[string]bool{}}
	inTrip := map[string]bool{}
	for _, day := range p.record.Request.Days {
		inTrip[day.Date] = true
	}
	participants := map[string]bool{}
	for _, id := range p.record.Request.ParticipantIDs {
		participants[id] = true
	}
	stored := map[string]bool{}
	for _, date := range p.record.Draft.Itinerary {
		for _, stop := range date.Stops {
			stored[stop.PlaceID] = true
		}
	}
	dates, stopIDs := map[string]bool{}, map[string]bool{}
	for i, date := range p.dates {
		at := fmt.Sprintf("/itinerary/%d", i)
		text := date.submitted.Date.String()
		if dates[text] {
			issues.add(at+"/date", IssueInvalid)
		}
		dates[text] = true
		if len(date.stops) > MaxStopsPerDate {
			issues.add(at+"/stops", IssueInvalid)
		}
		for j, stop := range date.stops {
			stopAt := fmt.Sprintf("%s/stops/%d", at, j)
			if id := stop.submitted.StopID; id != "" {
				if stopIDs[id] {
					issues.add(stopAt+"/stopId", IssueInvalid)
				}
				stopIDs[id] = true
			}
			if !inTrip[text] && (stop.renewed || stop.movedDate || stop.submitted.StopID == "" || p.kept[stop.submitted.StopID].date != text) {
				issues.add(at+"/date", IssueInvalid)
			}
			place := string(stop.submitted.PlaceID)
			if _, inRelease := released.Places[place]; !stored[place] && !inRelease {
				issues.add(stopAt+"/placeId", IssueInvalid)
			}
			if stop.submitted.EndMinute <= stop.submitted.StartMinute {
				issues.add(stopAt+"/endMinute", IssueInvalid)
			}
			if stop.renewed {
				continue
			}
			chosen := map[string]map[string]bool{}
			for k, selection := range stop.submitted.Selections {
				selectionAt := fmt.Sprintf("%s/selections/%d", stopAt, k)
				if !participants[selection.ParticipantID] {
					issues.add(selectionAt+"/participantId", IssueInvalid)
				}
				if selection.Options != nil && p.record.Mode != AgentMode {
					issues.add(selectionAt+"/options", IssueInvalid)
					continue
				}
				if chosen[selection.ParticipantID] == nil {
					chosen[selection.ParticipantID] = map[string]bool{}
				}
				for m, sent := range selection.selected() {
					option := sent.OptionID
					optionAt := selection.optionPointer(selectionAt, m, "optionId")
					if chosen[selection.ParticipantID][option] {
						issues.add(optionAt, IssueInvalid)
					}
					chosen[selection.ParticipantID][option] = true
					if _, inRelease := released.Options[option]; !inRelease && p.introducesOption(option) {
						issues.add(optionAt, IssueInvalid)
					}
				}
			}
		}
	}
	return issues.items
}

func (p *draftPlan) introducesOption(option string) bool {
	return slices.Contains(p.newOptions, option)
}

// overflowIssues locates each option of the draft whose amount cannot be
// represented, in the order of the draft.
func (p *draftPlan) overflowIssues(overflows []domain.Overflow) []FieldIssue {
	var issues []FieldIssue
	for i, date := range p.dates {
		for j, stop := range date.stops {
			if stop.renewed {
				continue
			}
			for k, selection := range stop.submitted.Selections {
				at := fmt.Sprintf("/itinerary/%d/stops/%d/selections/%d", i, j, k)
				for m, option := range selection.selected() {
					if slices.Contains(overflows, domain.Overflow{
						StopID: StopID(stop.id), ParticipantID: ParticipantID(selection.ParticipantID), OptionID: OptionID(option.OptionID),
					}) {
						issues = append(issues, FieldIssue{Pointer: selection.optionPointer(at, m, "quantity"), Code: IssueInvalid})
					}
				}
			}
		}
	}
	return issues
}

// document is the stored form of the draft: the dates that have stops, in date
// order, each stop with its identity and its selections merged by participant.
// An Agent Mode draft stores quantities, an option ID as one unit, and keeps
// the stored provenance while it has a stop.
func (p *draftPlan) document() DraftDocument {
	dates := slices.Clone(p.dates)
	slices.SortStableFunc(dates, func(a, b plannedDate) int {
		return strings.Compare(a.submitted.Date.String(), b.submitted.Date.String())
	})
	agent := p.record.Mode == AgentMode
	document := DraftDocument{V: unitDraftVersion, Itinerary: []DraftDate{}}
	if agent {
		document.V = agentDraftVersion
	}
	for _, date := range dates {
		if len(date.stops) == 0 {
			continue
		}
		stored := DraftDate{Date: date.submitted.Date.String(), Stops: make([]DraftStop, len(date.stops))}
		for i, stop := range date.stops {
			stored.Stops[i] = DraftStop{
				StopID: stop.id, PlaceID: string(stop.submitted.PlaceID),
				StartMinute: stop.submitted.StartMinute, EndMinute: stop.submitted.EndMinute, Selections: []DraftSelection{},
			}
			if stop.renewed {
				continue
			}
			for _, selection := range stop.submitted.Selections {
				added := DraftSelection{ParticipantID: selection.ParticipantID}
				if agent {
					added.Options = selection.selected()
				} else {
					added.OptionIDs = slices.Clone(selection.OptionIDs)
				}
				index := slices.IndexFunc(stored.Stops[i].Selections, func(s DraftSelection) bool { return s.ParticipantID == selection.ParticipantID })
				if index < 0 {
					stored.Stops[i].Selections = append(stored.Stops[i].Selections, added)
					continue
				}
				merged := &stored.Stops[i].Selections[index]
				merged.OptionIDs = append(merged.OptionIDs, added.OptionIDs...)
				merged.Options = append(merged.Options, added.Options...)
			}
		}
		document.Itinerary = append(document.Itinerary, stored)
	}
	if agent && len(document.Itinerary) > 0 {
		document.Provenance = p.record.Draft.Provenance
	}
	return document
}
