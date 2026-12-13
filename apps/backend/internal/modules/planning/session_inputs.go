package planning

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// MaxParticipants is the most participants a group trip selects.
const MaxParticipants = 20

// InputsChange is a request to change the trip inputs of an open session. A
// field the client did not send has its Has flag false (or is nil) and is left
// unchanged.
type InputsChange struct {
	// InputRevision is the revision edited, or 0 when none was sent.
	InputRevision int64

	HasDays bool
	Days    []DayInput

	HasStartPlace bool
	StartPlaceID  PlaceID

	// IndividualBudgetVnd is the budget as sent, or nil when none was sent.
	IndividualBudgetVnd *int64

	// ParticipantIDs are the canonical (lower-case) identifiers as sent, in
	// order. An entry the transport could not read is an empty string.
	HasParticipants bool
	ParticipantIDs  []string

	Language Language
	// Issues are the inputs the transport could not decode.
	Issues []FieldIssue
}

// ChangeInputs changes the trip inputs of the actor's open session. It checks,
// in order: access, that the session is the actor's, that it is open, that the
// input revision is current, that a checked release is active when the starting
// place is sent, and then the values sent, and only those. The stops are kept,
// including stops on dates that left the trip; the evaluation reports them. A
// participant who is removed loses their selections, which advances the draft
// revision. The change is written, with its event, in one transaction before the
// response, and the response carries the evaluation of the stored session.
func (s Sessions) ChangeInputs(ctx context.Context, actor Actor, sessionID string, change InputsChange) (Session, error) {
	record, err := s.find(ctx, actor, sessionID)
	if err != nil {
		return Session{}, err
	}
	if record.State != StateOpen {
		return Session{}, &SessionClosedError{State: record.State, ScheduleID: record.ScheduleID}
	}
	hideGroupAccessLoss := func(err error) error {
		if record.Mode == AgentMode && errors.Is(err, ErrGroupNotFound) {
			return ErrSessionNotFound
		}
		return err
	}
	if change.InputRevision != 0 && change.InputRevision != record.InputRevision {
		return Session{}, hideGroupAccessLoss(s.stale(ctx, actor, record))
	}
	// The release decides before any value does: a change that sends the starting
	// place cannot be answered while none is active, whatever else it holds.
	var read EvidenceResult
	if change.HasStartPlace {
		if read, err = s.Evaluator.Evidence.Resolve(ctx, EvidenceRequest{StartPlaceID: change.StartPlaceID}); err != nil {
			return Session{}, err
		}
	}
	var choices *GroupChoices
	if change.HasParticipants && record.GroupID != nil {
		if s.Choices == nil {
			return Session{}, errors.New("planning group source is not configured")
		}
		members, err := s.Choices.Read(ctx, actor, *record.GroupID)
		if err != nil {
			return Session{}, hideGroupAccessLoss(err)
		}
		choices = &members
	}
	now := s.Evaluator.Now()
	issues, err := inputsIssues(record, change, localInstant(now).Date, read, choices)
	if err != nil {
		return Session{}, err
	}
	if len(issues) > 0 {
		return Session{}, &InvalidInputError{Issues: issues}
	}

	request, draft := appliedInputs(record, change, choices)
	next := record
	next.Request, next.UpdatedAt, next.InputRevision = request, now, record.InputRevision+1
	if draft != nil {
		next.Draft, next.DraftRevision = *draft, record.DraftRevision+1
	}
	evaluation, err := next.evaluationRequest(actor, change.Language)
	if err != nil {
		return Session{}, err
	}
	outcome, err := s.assess(ctx, next, evaluation)
	if err != nil {
		return Session{}, hideGroupAccessLoss(err)
	}

	saved, err := s.Store.EditSession(ctx, SessionEdit{
		SessionID: record.ID, CreatorID: record.CreatorID, Basis: InputBasis, ExpectedRevision: record.InputRevision,
		// The draft the change was evaluated against must still be the stored one,
		// whether or not the change rewrites it.
		ExpectedDraftRevision: record.DraftRevision,
		Request:               &request, Draft: draft, AdvanceInput: true, AdvanceDraft: draft != nil,
		Event: EventInputsChanged, At: now, ViolationCodes: violationCodes(outcome.evaluation),
	})
	if errors.Is(err, ErrRevisionStale) {
		return Session{}, hideGroupAccessLoss(s.stale(ctx, actor, saved))
	}
	if err != nil {
		return Session{}, err
	}
	response, err := s.compose(ctx, actor, saved, evaluation, outcome)
	return response, hideGroupAccessLoss(err)
}

// inputsIssues checks the values of an inputs change. The issues the transport
// found come first. Only the values sent are checked.
func inputsIssues(record SessionRecord, change InputsChange, today LocalDate, read EvidenceResult, choices *GroupChoices) ([]FieldIssue, error) {
	issues := &issueList{seen: map[string]bool{}}
	for _, issue := range change.Issues {
		issues.add(issue.Pointer, issue.Code)
	}
	if change.HasDays {
		var stored *LocalDate
		if len(record.Request.Days) > 0 {
			first, err := parseLocalDate(record.Request.Days[0].Date)
			if err != nil {
				return nil, fmt.Errorf("first trip date of session %s: %w", record.ID, err)
			}
			stored = &first
		}
		dayIssues(issues, change.Days, today, stored)
	}
	if change.HasStartPlace {
		startPlaceIssue(issues, change.StartPlaceID, read)
	}
	if budget := change.IndividualBudgetVnd; budget != nil && (record.GroupID != nil || *budget < MinBudgetVnd || *budget > MaxBudgetVnd) {
		issues.add("/individualBudgetVnd", IssueInvalid)
	}
	if change.HasParticipants {
		participantIssues(issues, record, change.ParticipantIDs, choices)
	}
	return issues.items, nil
}

// participantIssues checks a new selection of a group trip: it is not empty or
// too long, each participant appears once, and each participant who is added is
// an eligible member of the group now. A participant who is selected already is
// not checked again.
func participantIssues(issues *issueList, record SessionRecord, ids []string, choices *GroupChoices) {
	if choices == nil {
		issues.add("/participantIds", IssueInvalid)
		return
	}
	if len(ids) < 1 || len(ids) > MaxParticipants {
		issues.add("/participantIds", IssueInvalid)
		return
	}
	selected := map[string]bool{}
	for _, id := range record.Request.ParticipantIDs {
		selected[id] = true
	}
	eligible := map[string]bool{}
	for _, member := range choices.Eligible {
		eligible[member.AccountID] = true
	}
	seen := map[string]bool{}
	for i, id := range ids {
		at := fmt.Sprintf("/participantIds/%d", i)
		if seen[id] || (!selected[id] && !eligible[id]) {
			issues.add(at, IssueInvalid)
		}
		seen[id] = true
	}
}

// appliedInputs returns the stored inputs after the change, and the draft when
// the change rewrites it, which it does when a participant is removed.
func appliedInputs(record SessionRecord, change InputsChange, choices *GroupChoices) (RequestDocument, *DraftDocument) {
	request := record.Request
	request.Days = slices.Clone(request.Days)
	request.ParticipantIDs = slices.Clone(request.ParticipantIDs)
	if change.HasDays {
		request.Days = dayDocuments(tripDays(change.Days))
	}
	if change.HasStartPlace {
		request.StartingPlaceID = string(change.StartPlaceID)
	}
	if change.IndividualBudgetVnd != nil {
		budget := *change.IndividualBudgetVnd
		request.IndividualBudgetVnd = &budget
	}
	if !change.HasParticipants {
		return request, nil
	}
	request.ParticipantIDs = orderedParticipants(change.ParticipantIDs, record.Request.ParticipantIDs, choices)
	var removed []string
	for _, id := range record.Request.ParticipantIDs {
		if !slices.Contains(request.ParticipantIDs, id) {
			removed = append(removed, id)
		}
	}
	if len(removed) == 0 {
		return request, nil
	}
	draft := withoutSelections(record.Draft, removed)
	return request, &draft
}

// orderedParticipants lists the selected participants as the group lists its
// members, the organizer first, so the order does not depend on the request.
// A participant the group no longer lists keeps their earlier place after them.
func orderedParticipants(selected, earlier []string, choices *GroupChoices) []string {
	want := map[string]bool{}
	for _, id := range selected {
		want[id] = true
	}
	var out []string
	take := func(id string) {
		if want[id] {
			out = append(out, id)
			delete(want, id)
		}
	}
	for _, member := range slices.Concat(choices.Eligible, choices.Unavailable) {
		take(member.AccountID)
	}
	for _, id := range earlier {
		take(id)
	}
	return out
}

// withoutSelections is the draft with the selections of the participants
// removed. Every stop, the version and the provenance are kept.
func withoutSelections(draft DraftDocument, removed []string) DraftDocument {
	out := DraftDocument{V: draft.V, Provenance: draft.Provenance, Itinerary: make([]DraftDate, len(draft.Itinerary))}
	for i, date := range draft.Itinerary {
		out.Itinerary[i] = DraftDate{Date: date.Date, Stops: make([]DraftStop, len(date.Stops))}
		for j, stop := range date.Stops {
			kept := DraftStop{StopID: stop.StopID, PlaceID: stop.PlaceID, StartMinute: stop.StartMinute, EndMinute: stop.EndMinute, Selections: []DraftSelection{}}
			for _, selection := range stop.Selections {
				if !slices.Contains(removed, selection.ParticipantID) {
					selection.OptionIDs, selection.Options = slices.Clone(selection.OptionIDs), slices.Clone(selection.Options)
					kept.Selections = append(kept.Selections, selection)
				}
			}
			out.Itinerary[i].Stops[j] = kept
		}
	}
	return out
}
