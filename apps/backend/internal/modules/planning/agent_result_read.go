package planning

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

// ErrAgentResultUnavailable reports a run that offers no result to read.
var ErrAgentResultUnavailable = errors.New("the run has no result to read")

// offered is the result a run offers for a selection revision: the one a stage
// outcome published, with its stops. A checkpoint of work in progress offers
// none.
func (d AgentStageData) offered(selectionRevision *int64) (AgentResultPublication, AgentStageResult, bool) {
	d = d.ForSelection(selectionRevision)
	if d.Published == nil || d.Result == nil || d.Result.Value.Projection == nil {
		return AgentResultPublication{}, AgentStageResult{}, false
	}
	return *d.Published, d.Result.Value, true
}

// Offer records on r the result its checkpoint offers.
func (r *AgentAdmissionResult) Offer(data AgentStageData) {
	published, result, ok := data.offered(r.SelectionRevision)
	r.ResultValidation, r.ResultApplied = "", false
	if ok {
		r.ResultValidation, r.ResultApplied = result.Validation, published.AppliedDraftRevision != nil
	}
}

// ResultAvailable reports whether the run offers a result.
func (r AgentAdmissionResult) ResultAvailable() bool { return r.ResultValidation != "" }

// ResultAdoptable reports whether the offered result can be adopted: a checked
// draft with violations, on the current workspace.
func (r AgentAdmissionResult) ResultAdoptable() bool {
	return r.CurrentWorkspace && r.ResultValidation == "invalid" && !r.ResultApplied
}

// AgentResults reads the result a run offers. It changes nothing.
type AgentResults struct {
	// Runs decides who may read the run.
	Runs    AgentSnapshots
	Results AgentProposalReader
	// Releases names and prices the result from the run's pinned release.
	Releases AcceptedReleaseSource
	// Display says which places and options the active release still holds.
	Display DisplayFactsSource
}

// AgentResultView is a result as its creator sees it.
type AgentResultView struct {
	RunID                                            string
	ResultRevision, InputRevision, SelectionRevision int64
	AppliedDraftRevision                             *int64
	ReleaseVersion                                   string
	Itinerary                                        []ItineraryDayView
	// Validation is valid, invalid or unchecked.
	Validation string
	// Spending is nil for an unchecked result.
	Spending   *AgentResultSpendingView
	Violations []ExplainedViolation
	Warnings   []ExplainedWarning
}

// AgentResultSpendingView is what a checked result costs.
type AgentResultSpendingView struct {
	Participants []ParticipantEstimate
	Stops        []StopSpending
	TotalVnd     Vnd
}

// Get returns the result of a run to its creator. Facts come from the release
// the run pinned, so the result reads the same after later releases.
func (a AgentResults) Get(ctx context.Context, actor Actor, sessionID, runID string, language Language) (AgentResultView, error) {
	var none AgentResultView
	run, err := a.Runs.Get(ctx, actor, sessionID, runID)
	if err != nil {
		return none, err
	}
	if !run.ResultAvailable() {
		return none, ErrAgentResultUnavailable
	}
	// The run lookup has accepted the identifier.
	sessionID, _ = canonicalSessionID(sessionID)
	kept, err := a.Results.FindAgentProposal(ctx, actor.AccountID, sessionID, run.RunID)
	if err != nil {
		return none, err
	}
	var checkpoint AgentStageCheckpoint
	if json.Unmarshal(kept.Checkpoint, &checkpoint) != nil || checkpoint.Version != 1 || checkpoint.Data.Validate() != nil {
		return none, ErrAgentResultUnavailable
	}
	// The run can have left the result behind since its lookup.
	published, result, ok := checkpoint.Data.offered(kept.SelectionRevision)
	if !ok {
		return none, ErrAgentResultUnavailable
	}
	accounts, names, err := a.travelers(ctx, actor, sessionID, kept.InputSnapshot)
	if err != nil {
		return none, err
	}
	projection := *result.Projection
	facts, err := a.facts(ctx, kept.ReleaseID, projection)
	if err != nil {
		return none, err
	}
	view := AgentResultView{
		RunID: run.RunID, ResultRevision: published.ResultRevision, InputRevision: kept.InputRevision,
		SelectionRevision: published.SelectionRevision, AppliedDraftRevision: published.AppliedDraftRevision,
		ReleaseVersion: kept.ReleaseVersion, Validation: result.Validation,
	}
	projected := agentResultProjector{
		projection: projection, facts: facts, accounts: accounts, names: names,
		stopIDs: agentResultStopIDs(run.RunID, published.ResultRevision, len(projection.Stops)),
	}
	if err := projected.into(&view, language); err != nil {
		return none, err
	}
	return view, nil
}

// travelers maps the run-local references to accounts, and accounts to the
// names an evaluation shows: the group's members, or the creator alone.
func (a AgentResults) travelers(ctx context.Context, actor Actor, sessionID string, inputSnapshot []byte) (map[string]ParticipantID, map[ParticipantID]string, error) {
	var snapshot AgentAdmissionSnapshot
	if err := json.Unmarshal(inputSnapshot, &snapshot); err != nil {
		return nil, nil, fmt.Errorf("decode the admitted inputs: %w", err)
	}
	session, err := a.Runs.Sessions.FindSession(ctx, actor.AccountID, sessionID)
	if err != nil {
		return nil, nil, err
	}
	names := map[ParticipantID]string{}
	if session.GroupID != nil {
		group, err := a.Runs.Groups.Read(ctx, actor, *session.GroupID)
		if err != nil {
			return nil, nil, fmt.Errorf("read group: %w", err)
		}
		for _, member := range group.Members {
			names[ParticipantID(member.AccountID)] = member.DisplayName
		}
	}
	accounts := make(map[string]ParticipantID, len(snapshot.Participants))
	for _, participant := range snapshot.Participants {
		account := ParticipantID(participant.AccountID)
		accounts[participant.Ref] = account
		if session.GroupID == nil {
			names[account] = session.CreatorDisplayName
		}
	}
	return accounts, names, nil
}

type agentResultFacts struct {
	pinned places.PlanningFactsResult
	// active holds the places and options the active release still has.
	active places.PlanningFactsResult
}

func (a AgentResults) facts(ctx context.Context, releaseID string, projection AgentResultProjection) (agentResultFacts, error) {
	var request places.PlanningFactsRequest
	for _, stop := range projection.Stops {
		request.PlaceIDs = append(request.PlaceIDs, stop.Place)
		for _, selection := range stop.Selections {
			for _, option := range selection.Options {
				request.OptionIDs = append(request.OptionIDs, option.OptionID)
			}
		}
	}
	pinned, err := a.Releases.ReadRelease(ctx, releaseID, request)
	if err != nil {
		return agentResultFacts{}, fmt.Errorf("read the pinned release: %w", err)
	}
	active, err := a.Display.ReadForDisplay(ctx, request)
	if err != nil {
		return agentResultFacts{}, fmt.Errorf("read the active release: %w", err)
	}
	return agentResultFacts{pinned: pinned, active: active}, nil
}

// agentResultStopIDs names the stops of one result. A result keeps no stop
// identities, so they are derived from it and every read gives the same ones.
// They are for display and authorize no edit.
func agentResultStopIDs(runID string, resultRevision int64, count int) []StopID {
	ids := make([]StopID, count)
	for i := range ids {
		sum := sha256.Sum256(fmt.Appendf(nil, "%s/%d/%d", runID, resultRevision, i))
		raw := sum[:16]
		raw[6] = raw[6]&0x0f | 0x80
		raw[8] = raw[8]&0x3f | 0x80
		ids[i] = StopID(fmt.Sprintf("%x-%x-%x-%x-%x", raw[:4], raw[4:6], raw[6:8], raw[8:10], raw[10:]))
	}
	return ids
}

// agentResultProjector turns a stored projection, which names stops by position
// and travelers by reference, into what its creator reads.
type agentResultProjector struct {
	projection AgentResultProjection
	facts      agentResultFacts
	accounts   map[string]ParticipantID
	names      map[ParticipantID]string
	stopIDs    []StopID
}

// errAgentResultInconsistent is returned without the stored values.
var errAgentResultInconsistent = errors.New("the stored agent result is inconsistent with its run")

func (p agentResultProjector) account(ref string) (ParticipantID, error) {
	account, known := p.accounts[ref]
	if !known || account == "" {
		return "", errAgentResultInconsistent
	}
	return account, nil
}

// stop is the identity of a stored stop position, or none.
func (p agentResultProjector) stop(index *int) (StopID, error) {
	if index == nil {
		return "", nil
	}
	if *index < 0 || *index >= len(p.stopIDs) {
		return "", errAgentResultInconsistent
	}
	return p.stopIDs[*index], nil
}

func (p agentResultProjector) into(view *AgentResultView, language Language) error {
	messages := Messages{Language: language, Names: MessageNames{
		Places: map[PlaceID]Names{}, Options: map[OptionID]Names{},
		StopPlaces: map[StopID]PlaceID{}, OptionPlaces: map[OptionID]PlaceID{},
	}}
	for id, place := range p.facts.pinned.Places {
		messages.Names.Places[PlaceID(id)] = Names{VI: place.NameVI, EN: place.NameEN}
	}
	for id, option := range p.facts.pinned.Options {
		messages.Names.Options[OptionID(id)] = Names{VI: option.Name}
		messages.Names.OptionPlaces[OptionID(id)] = PlaceID(option.PlaceID)
	}

	// Stops are read in date order, keeping their checked order within a date.
	order := make([]int, len(p.projection.Stops))
	for i := range order {
		order[i] = i
		messages.Names.StopPlaces[p.stopIDs[i]] = PlaceID(p.projection.Stops[i].Place)
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Compare(p.projection.Stops[a].Date, p.projection.Stops[b].Date)
	})
	view.Itinerary = []ItineraryDayView{}
	for _, i := range order {
		stop, err := p.stopView(i)
		if err != nil {
			return err
		}
		date, err := parseLocalDate(p.projection.Stops[i].Date)
		if err != nil {
			return errAgentResultInconsistent
		}
		if last := len(view.Itinerary) - 1; last < 0 || view.Itinerary[last].Date != date {
			view.Itinerary = append(view.Itinerary, ItineraryDayView{Date: date})
		}
		day := &view.Itinerary[len(view.Itinerary)-1]
		day.Stops = append(day.Stops, stop)
	}

	var err error
	if view.Spending, err = p.spending(order); err != nil {
		return err
	}
	view.Violations, view.Warnings = []ExplainedViolation{}, []ExplainedWarning{}
	for _, stored := range p.projection.Violations {
		violation := Violation{Code: stored.Code, OptionID: stored.Item}
		if violation.StopID, err = p.stop(stored.StopIndex); err != nil {
			return err
		}
		if stored.Ref != "" {
			if violation.ParticipantID, err = p.account(stored.Ref); err != nil {
				return err
			}
		}
		if violation.Date, violation.CivilDate, err = agentResultDates(stored.Date, stored.CivilDate); err != nil {
			return err
		}
		view.Violations = append(view.Violations, ExplainedViolation{Violation: violation, Message: messages.Violation(violation)})
	}
	for _, stored := range p.projection.Warnings {
		warning := Warning{Code: stored.Code}
		if warning.StopID, err = p.stop(stored.StopIndex); err != nil {
			return err
		}
		if warning.Date, warning.CivilDate, err = agentResultDates(stored.Date, stored.CivilDate); err != nil {
			return err
		}
		view.Warnings = append(view.Warnings, ExplainedWarning{Warning: warning, Message: messages.Warning(warning)})
	}
	return nil
}

func (p agentResultProjector) stopView(i int) (StopView, error) {
	stored := p.projection.Stops[i]
	place, found := p.facts.pinned.Places[stored.Place]
	if !found {
		return StopView{}, fmt.Errorf("the pinned release lacks place %q", stored.Place)
	}
	_, available := p.facts.active.Places[stored.Place]
	view := StopView{ID: p.stopIDs[i], StartMinute: stored.StartMinute, EndMinute: stored.EndMinute,
		Place: PlaceView{ID: PlaceID(stored.Place), NameVI: place.NameVI, NameEN: place.NameEN,
			Outdoor: place.Outdoor, Available: available},
		Selections: []SelectionView{}}
	for _, selection := range stored.Selections {
		account, err := p.account(selection.Ref)
		if err != nil {
			return StopView{}, err
		}
		chosen := SelectionView{ParticipantID: account}
		for _, option := range selection.Options {
			fact, found := p.facts.pinned.Options[option.OptionID]
			if !found {
				return StopView{}, fmt.Errorf("the pinned release lacks option %q", option.OptionID)
			}
			price, relation := Vnd(fact.PriceVND), visitChargeRelation(visitEffect(fact.VisitChargeRelation))
			_, held := p.facts.active.Options[option.OptionID]
			chosen.Options = append(chosen.Options, SelectedOptionView{
				ID: OptionID(option.OptionID), Name: fact.Name, Quantity: option.Quantity,
				PriceVnd: &price, VisitChargeRelation: &relation, Available: held,
			})
		}
		view.Selections = append(view.Selections, chosen)
	}
	return view, nil
}

// spending is nil for a preview. Its stop costs follow the itinerary.
func (p agentResultProjector) spending(order []int) (*AgentResultSpendingView, error) {
	stored := p.projection.Spending
	if stored == nil {
		return nil, nil
	}
	view := &AgentResultSpendingView{TotalVnd: stored.TotalVnd, Participants: []ParticipantEstimate{}, Stops: []StopSpending{}}
	for _, estimate := range stored.Participants {
		account, err := p.account(estimate.Ref)
		if err != nil {
			return nil, err
		}
		name := cmp.Or(p.names[account], string(account))
		view.Participants = append(view.Participants, ParticipantEstimate{
			ParticipantID: account, DisplayName: name, EstimateVnd: estimate.EstimateVnd,
			Complete: estimate.Complete, ExceedsApplicableCap: estimate.ExceedsApplicableCap,
		})
	}
	for _, i := range order {
		at := slices.IndexFunc(stored.Stops, func(cost AgentResultStopCost) bool { return cost.StopIndex == i })
		if at < 0 {
			continue
		}
		stop := StopSpending{StopID: p.stopIDs[i]}
		for _, cost := range stored.Stops[at].Costs {
			account, err := p.account(cost.Ref)
			if err != nil {
				return nil, err
			}
			stop.Costs = append(stop.Costs, domain.ParticipantCost{
				ParticipantID: account, VisitChargeVnd: cost.VisitChargeVnd, AddOnsVnd: cost.AddOnsVnd, TotalVnd: cost.TotalVnd,
			})
		}
		view.Stops = append(view.Stops, stop)
	}
	return view, nil
}

// agentResultDates reads the stored dates, an empty one as no date.
func agentResultDates(date, civilDate string) (LocalDate, LocalDate, error) {
	var out [2]LocalDate
	for i, text := range []string{date, civilDate} {
		if text == "" {
			continue
		}
		parsed, err := parseLocalDate(text)
		if err != nil {
			return LocalDate{}, LocalDate{}, errAgentResultInconsistent
		}
		out[i] = parsed
	}
	return out[0], out[1], nil
}
