package planning_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// errNotReadBack ends a Save once its transaction has decided what to store.
var errNotReadBack = errors.New("the schedule is not read back")

// saveStore runs one Save decision over a locked session.
type saveStore struct {
	planning.ScheduleStore
	locked    planning.SessionRecord
	confirmed bool
	evidence  planning.Evidence
	accepted  []planning.AcceptedSchedule
}

func (s *saveStore) FindSaveRequest(context.Context, string, string) (planning.SaveMapping, bool, error) {
	return planning.SaveMapping{}, false, nil
}

func (s *saveStore) SaveSchedule(ctx context.Context, _ planning.SaveCommand, decide planning.DecideSave) (planning.SavedSchedule, error) {
	accepted, err := decide(ctx, planning.LockedSave{Session: s.locked, Evidence: s.evidence, SuppliedSelectionConfirmed: s.confirmed})
	if err != nil {
		return planning.SavedSchedule{}, err
	}
	s.accepted = append(s.accepted, accepted)
	return planning.SavedSchedule{ScheduleID: accepted.ScheduleID}, nil
}

func (s *saveStore) RecordRejectedSave(context.Context, planning.RejectedSave) error { return nil }

func (s *saveStore) ReadSchedule(context.Context, string) (planning.StoredSchedule, error) {
	return planning.StoredSchedule{}, errNotReadBack
}

type noAcceptedRelease struct{}

func (noAcceptedRelease) ReadRelease(context.Context, string, places.PlanningFactsRequest) (places.PlanningFactsResult, error) {
	return places.PlanningFactsResult{}, errNotReadBack
}

// reviewedDraft is Linh's session with an admission and two drinks at p001, in
// the representation of the mode.
func reviewedDraft(mode, runID string) planning.SessionRecord {
	record := emptyDraftSession()
	record.Mode = mode
	selection := planning.DraftSelection{ParticipantID: linh, Options: []planning.DraftOption{units("p001-adm", 1), units("p001-d1", 2)}}
	record.Draft.V = 2
	if mode == planning.ManualMode {
		selection = planning.DraftSelection{ParticipantID: linh, OptionIDs: []string{"p001-adm", "p001-d1"}}
		record.Draft.V = 1
	}
	record.Draft.Itinerary = []planning.DraftDate{{Date: "2026-12-12", Stops: []planning.DraftStop{{
		StopID: "s1", PlaceID: "p001", StartMinute: 540, EndMinute: 630, Selections: []planning.DraftSelection{selection},
	}}}}
	if runID != "" {
		record.Draft.Provenance = &planning.DraftProvenance{RunID: runID, SelectionRevision: 2, ResultRevision: 7}
		record.DraftRunID = &runID
	}
	return record
}

// saveReviewed saves the record with the digest of its own evaluation.
func saveReviewed(t *testing.T, record planning.SessionRecord, confirmed bool) (*saveStore, error) {
	t.Helper()
	r, sessions := agentEditRig(record.Mode)
	sessions.record = record
	evaluator := r.evaluator(readNow)
	store := &saveStore{locked: record, confirmed: confirmed, evidence: evaluator.Evidence}
	saves := planning.Saves{
		Evaluator: evaluator, Sessions: sessions, Store: store,
		Releases: noAcceptedRelease{}, Choices: &sessionChoices{},
	}
	submit := func(digest string) error {
		_, err := saves.Save(context.Background(), linhActor, planning.SaveRequest{
			SaveSubmission: planning.SaveSubmission{SessionID: sessionID, InputRevision: record.InputRevision, DraftRevision: record.DraftRevision, EstimateDigest: digest},
			IdempotencyKey: "save-key-unit-0001", Language: planning.English,
		})
		return err
	}
	var changed *planning.EstimateChangedError
	if err := submit("e1.unknown"); !errors.As(err, &changed) {
		return store, err
	}
	return store, submit(changed.Evaluation.EstimateDigest)
}

// FEAT-006-T05.6-AC-03 and AC-04: an accepted Agent Save keeps the reviewed
// quantities and names the run that supplied the material, or none.
func TestSaveAcceptsAgentQuantitiesAndOrigin(t *testing.T) {
	run := agentDraftRun
	for name, test := range map[string]struct {
		record    planning.SessionRecord
		confirmed bool
		mode      string
		origin    *string
		quantity  []int64
	}{
		"agent material":    {reviewedDraft(planning.AgentMode, run), true, planning.AgentMode, &run, []int64{1, 2}},
		"no agent material": {reviewedDraft(planning.AgentMode, ""), false, planning.AgentMode, nil, []int64{1, 2}},
		"manual":            {reviewedDraft(planning.ManualMode, ""), false, planning.ManualMode, nil, []int64{1, 1}},
	} {
		t.Run(name, func(t *testing.T) {
			store, err := saveReviewed(t, test.record, test.confirmed)

			if !errors.Is(err, errNotReadBack) || len(store.accepted) != 1 {
				t.Fatalf("Save = %v with %d accepted schedules, want one", err, len(store.accepted))
			}
			accepted := store.accepted[0]
			var quantity []int64
			for _, option := range accepted.Stops[0].Options {
				quantity = append(quantity, option.Quantity)
			}
			if !reflect.DeepEqual(quantity, test.quantity) {
				t.Errorf("quantities = %v, want %v", quantity, test.quantity)
			}
			if accepted.Mode != test.mode {
				t.Errorf("mode = %q, want %q", accepted.Mode, test.mode)
			}
			if !reflect.DeepEqual(accepted.OriginatingRunID, test.origin) {
				t.Errorf("originating run = %v, want %v", accepted.OriginatingRunID, test.origin)
			}
		})
	}
}

// FEAT-006-T05.6-AC-03: agent material whose confirmed selection cannot be
// verified is not accepted.
func TestSaveRefusesAgentMaterialItCannotVerify(t *testing.T) {
	other := "00000000-0000-4000-8000-0000000000a2"
	noPointer := reviewedDraft(planning.AgentMode, agentDraftRun)
	noPointer.DraftRunID = nil
	otherPointer := reviewedDraft(planning.AgentMode, agentDraftRun)
	otherPointer.DraftRunID = &other
	for name, test := range map[string]struct {
		record    planning.SessionRecord
		confirmed bool
	}{
		"an unconfirmed selection": {reviewedDraft(planning.AgentMode, agentDraftRun), false},
		"no run pointer":           {noPointer, true},
		"another run pointer":      {otherPointer, true},
	} {
		t.Run(name, func(t *testing.T) {
			store, err := saveReviewed(t, test.record, test.confirmed)

			if err == nil || errors.Is(err, errNotReadBack) || len(store.accepted) != 0 {
				t.Errorf("Save = %v with %d accepted schedules, want a failure and none", err, len(store.accepted))
			}
		})
	}
}
