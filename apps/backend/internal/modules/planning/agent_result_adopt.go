package planning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

var (
	// ErrAgentResultStale reports an adoption of a result the run has replaced
	// or a run the workspace has left behind.
	ErrAgentResultStale = errors.New("the run offers a newer result")
	// ErrAgentResultNotEditable reports a run without a checked draft that has
	// violations and has not replaced the draft.
	ErrAgentResultNotEditable = errors.New("the run has no checked result to adopt")
)

// AgentResultAdoption names the result the creator reviewed and the workspace
// revisions they intend to replace.
type AgentResultAdoption struct {
	InputRevision, DraftRevision, ResultRevision int64
}

// AgentAdoptionCommand is one authorized adoption. Edit names the revisions it
// replaces and holds the draft the result becomes.
type AgentAdoptionCommand struct {
	Edit           SessionEdit
	RunID          string
	ResultRevision int64
}

// AgentAdoptionStore replaces the draft and records the adoption in one
// transaction. It decides again under its locks. On ErrRevisionStale it returns
// the current session.
type AgentAdoptionStore interface {
	AdoptAgentResult(context.Context, AgentAdoptionCommand) (SessionRecord, error)
}

// Adopt decides whether the reviewed result may become the draft: the offered
// one of the current run, checked with violations and not yet applied.
func (d AgentStageData) Adopt(selectionRevision *int64, currentRun bool, resultRevision int64) (AgentResultPublication, AgentStageResult, error) {
	published, result, ok := d.offered(selectionRevision)
	switch {
	case !ok:
		return published, result, ErrAgentResultNotEditable
	case published.ResultRevision != resultRevision || !currentRun:
		return published, result, ErrAgentResultStale
	case result.Validation != "invalid" || published.AppliedDraftRevision != nil || len(result.Projection.Stops) == 0:
		return published, result, ErrAgentResultNotEditable
	}
	return published, result, nil
}

// AgentResultAdoptions opens a checked result with violations as the draft.
type AgentResultAdoptions struct {
	Sessions Sessions
	// Runs decides who may adopt the result of the run.
	Runs    AgentSnapshots
	Results AgentProposalReader
	Store   AgentAdoptionStore
}

// Adopt replaces the draft with the reviewed result and returns the session
// with its evaluation. It checks, in order: access to the run, that the session
// is open, that both workspace revisions are current, and then the result, so a
// repeat of an accepted adoption is stale.
func (a AgentResultAdoptions) Adopt(ctx context.Context, actor Actor, sessionID, runID string, request AgentResultAdoption, language Language) (Session, error) {
	run, err := a.Runs.Get(ctx, actor, sessionID, runID)
	if err != nil {
		return Session{}, err
	}
	record, err := a.Sessions.find(ctx, actor, sessionID)
	if err != nil {
		return Session{}, err
	}
	if record.State != StateOpen {
		return Session{}, &SessionClosedError{State: record.State, ScheduleID: record.ScheduleID}
	}
	if request.InputRevision != record.InputRevision || request.DraftRevision != record.DraftRevision {
		return Session{}, a.Sessions.stale(ctx, actor, record)
	}

	draft, err := a.draft(ctx, actor, record, run, request, language)
	if err != nil {
		return Session{}, err
	}
	next, now := record, a.Sessions.Evaluator.Now()
	next.Draft, next.DraftRevision, next.UpdatedAt = draft, record.DraftRevision+1, now
	evaluation, err := next.evaluationRequest(actor, language)
	if err != nil {
		return Session{}, err
	}
	outcome, err := a.Sessions.assess(ctx, next, evaluation)
	if err != nil {
		return Session{}, err
	}

	saved, err := a.Store.AdoptAgentResult(ctx, AgentAdoptionCommand{
		RunID: run.RunID, ResultRevision: request.ResultRevision,
		Edit: SessionEdit{
			SessionID: record.ID, CreatorID: record.CreatorID, Basis: DraftBasis,
			ExpectedRevision: record.DraftRevision, ExpectedInputRevision: record.InputRevision,
			Draft: &draft, AdvanceDraft: true, Event: EventDraftEdited, At: now,
			ViolationCodes: violationCodes(outcome.evaluation),
		},
	})
	if errors.Is(err, ErrRevisionStale) {
		return Session{}, a.Sessions.stale(ctx, actor, saved)
	}
	if err != nil {
		return Session{}, err
	}
	return a.Sessions.compose(ctx, actor, saved, evaluation, outcome)
}

// draft is the reviewed result as a draft of the session. It passes the guards
// of a direct edit that introduces the same dates, places and options.
func (a AgentResultAdoptions) draft(ctx context.Context, actor Actor, record SessionRecord, run AgentAdmissionResult, request AgentResultAdoption, language Language) (DraftDocument, error) {
	var none DraftDocument
	kept, err := a.Results.FindAgentProposal(ctx, actor.AccountID, record.ID, run.RunID)
	if err != nil {
		return none, err
	}
	checkpoint, err := DecodeAgentCheckpoint(kept.Checkpoint)
	if err != nil {
		return none, ErrAgentResultNotEditable
	}
	published, result, err := checkpoint.Data.Adopt(kept.SelectionRevision, run.CurrentWorkspace, request.ResultRevision)
	if err != nil {
		return none, err
	}
	var admitted AgentAdmissionSnapshot
	if err := json.Unmarshal(kept.InputSnapshot, &admitted); err != nil {
		return none, fmt.Errorf("decode the admitted inputs: %w", err)
	}
	accounts := make(map[string]string, len(admitted.Participants))
	for _, participant := range admitted.Participants {
		accounts[participant.Ref] = participant.AccountID
	}
	provenance := DraftProvenance{RunID: run.RunID, SelectionRevision: published.SelectionRevision, ResultRevision: published.ResultRevision}
	document, err := AgentResultDraft(result.Projection.Stops, accounts, provenance, a.Sessions.newStopID())
	if err != nil {
		return none, err
	}

	edit := DraftEditRequest{DraftRevision: request.DraftRevision, Language: language}
	for _, date := range document.Itinerary {
		day, err := parseLocalDate(date.Date)
		if err != nil {
			return none, errAgentResultInconsistent
		}
		submitted := DraftEditDate{Date: day}
		for _, stop := range date.Stops {
			added := DraftEditStop{PlaceID: PlaceID(stop.PlaceID), StartMinute: stop.StartMinute, EndMinute: stop.EndMinute}
			for _, selection := range stop.Selections {
				added.Selections = append(added.Selections,
					DraftEditSelection{ParticipantID: selection.ParticipantID, Options: selection.Options})
			}
			submitted.Stops = append(submitted.Stops, added)
		}
		edit.Itinerary = append(edit.Itinerary, submitted)
	}
	plan := planDraft(record, edit, a.Sessions.newStopID())
	released, err := a.Sessions.introduced(ctx, plan)
	if err != nil {
		return none, err
	}
	if issues := plan.issues(released); len(issues) > 0 {
		return none, &InvalidInputError{Issues: issues}
	}
	draft := plan.document()
	draft.Provenance = &provenance
	return draft, nil
}

// DecodeAgentCheckpoint reads a stored checkpoint of the current version.
func DecodeAgentCheckpoint(raw []byte) (AgentStageCheckpoint, error) {
	var checkpoint AgentStageCheckpoint
	if json.Unmarshal(raw, &checkpoint) != nil || checkpoint.Version != 1 || checkpoint.Data.Validate() != nil {
		return AgentStageCheckpoint{}, ErrAgentCheckpointInvalid
	}
	return checkpoint, nil
}
