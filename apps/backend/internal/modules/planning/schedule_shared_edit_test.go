package planning

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

func sampleStoredGroupSchedule(mode string) StoredSchedule {
	day := NewLocalDate(2027, 1, 1)
	stopStart := time.Date(2027, 1, 1, 2, 0, 0, 0, time.UTC) // 09:00 ICT
	stopEnd := time.Date(2027, 1, 1, 3, 0, 0, 0, time.UTC)   // 10:00 ICT
	group := viewGroupID
	return StoredSchedule{
		ID:                 viewedScheduleID,
		RevisionNo:         3,
		CreatorID:          viewCreatorID,
		CreatorDisplayName: "An",
		GroupID:            &group,
		Mode:               mode,
		SavedAt:            time.Date(2026, 12, 15, 3, 0, 0, 0, time.UTC),
		ReleaseID:          "00000000-0000-0000-0000-0000000000r1",
		ReleaseVersion:     "hcm-r1",
		StartingPlaceID:    "p017",
		Days:               []DayDocument{{Date: day.String(), OpensAtMinute: 480, ClosesAtMinute: 1260}},
		BudgetVnd:          200_000,
		Warnings:           []StoredWarning{},
		Participants: []StoredParticipant{
			{AccountID: viewCreatorID, DisplayName: "An", EstimateVnd: 0},
		},
		Stops: []AcceptedStop{
			{
				StopID:   "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24",
				Date:     day,
				Position: 1,
				StartsAt: stopStart,
				EndsAt:   stopEnd,
				PlaceID:  "p015",
				Options: []AcceptedOption{
					{AccountID: viewCreatorID, OptionID: "p015-m2", Quantity: 1},
				},
			},
		},
	}
}

func TestEvaluateSharedEditAccessAndInputValidation(t *testing.T) {
	day := NewLocalDate(2027, 1, 1)
	validReq := SharedScheduleEditRequest{
		Revision: 3,
		Itinerary: []SharedScheduleDayInput{
			{
				Date: day,
				Stops: []SharedScheduleStopInput{
					{
						StopID:      "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24",
						PlaceID:     "p015",
						StartMinute: 540,
						EndMinute:   600,
						Selections: []SharedScheduleSelectionInput{
							{
								ParticipantID: viewCreatorID,
								Options:       []SharedScheduleOptionInput{{OptionID: "p015-m2", Quantity: 1}},
							},
						},
					},
				},
			},
		},
	}

	t.Run("denies non-active-member before schedule lookup", func(t *testing.T) {
		for _, actor := range []Actor{
			{},
			{AccountID: viewOtherID, Role: "member", Status: "suspended"},
			{AccountID: viewOtherID, Role: "business", Status: "active"},
			{AccountID: viewOtherID, Role: "admin", Status: "active"},
		} {
			store := &viewStoreStub{}
			_, err := Saves{Store: store}.EvaluateSharedEdit(context.Background(), actor, viewedScheduleID, validReq, English)
			if !errors.Is(err, ErrAccessDenied) || len(store.reads) != 0 {
				t.Errorf("%+v: err = %v, reads = %v; want ErrAccessDenied and no lookup", actor, err, store.reads)
			}
		}
	})

	t.Run("returns ErrSharedScheduleRequired for readable individual schedule", func(t *testing.T) {
		indiv := sampleStoredGroupSchedule(ManualMode)
		indiv.GroupID = nil
		store := &viewStoreStub{stored: indiv}
		_, err := Saves{Store: store}.EvaluateSharedEdit(context.Background(), viewActor(viewCreatorID), viewedScheduleID, validReq, English)
		if !errors.Is(err, ErrSharedScheduleRequired) {
			t.Fatalf("err = %v, want ErrSharedScheduleRequired", err)
		}
	})

	t.Run("returns ErrScheduleNotFound for non-member of group", func(t *testing.T) {
		store := &viewStoreStub{stored: sampleStoredGroupSchedule(ManualMode)}
		ev := Evaluator{
			Groups: groupLimitsStub{err: ErrGroupNotFound},
			Now:    func() time.Time { return time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC) },
		}
		_, err := Saves{Store: store, Evaluator: ev}.EvaluateSharedEdit(context.Background(), viewActor(viewOtherID), viewedScheduleID, validReq, English)
		if !errors.Is(err, ErrScheduleNotFound) {
			t.Fatalf("err = %v, want ErrScheduleNotFound", err)
		}
	})

	t.Run("rejects reusing accepted stopId for different placeId", func(t *testing.T) {
		store := &viewStoreStub{stored: sampleStoredGroupSchedule(ManualMode)}
		ev := Evaluator{
			Groups: groupLimitsStub{inputs: GroupInputs{GroupBudgetVnd: ptrInt64(200_000)}},
			Now:    func() time.Time { return time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC) },
		}
		bad := validReq
		bad.Itinerary = []SharedScheduleDayInput{
			{
				Date: day,
				Stops: []SharedScheduleStopInput{
					{
						StopID:      "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24",
						PlaceID:     "p017", // different from p015
						StartMinute: 540,
						EndMinute:   600,
					},
				},
			},
		}
		_, err := Saves{Store: store, Evaluator: ev}.EvaluateSharedEdit(context.Background(), viewActor(viewOtherID), viewedScheduleID, bad, English)
		var invalid *InvalidInputError
		if !errors.As(err, &invalid) {
			t.Fatalf("err = %v, want *InvalidInputError", err)
		}
	})

	t.Run("rejects stale revision", func(t *testing.T) {
		store := &viewStoreStub{stored: sampleStoredGroupSchedule(ManualMode)}
		ev := Evaluator{
			Groups: groupLimitsStub{inputs: GroupInputs{GroupBudgetVnd: ptrInt64(200_000)}},
			Now:    func() time.Time { return time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC) },
		}
		stale := validReq
		stale.Revision = 2
		_, err := Saves{Store: store, Evaluator: ev}.EvaluateSharedEdit(context.Background(), viewActor(viewOtherID), viewedScheduleID, stale, English)
		if !errors.Is(err, ErrSharedScheduleRevisionStale) {
			t.Fatalf("err = %v, want ErrSharedScheduleRevisionStale", err)
		}
	})
}

func TestEvaluateSharedEditDigestAndModeRules(t *testing.T) {
	day := NewLocalDate(2027, 1, 1)
	now := func() time.Time { return time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC) }

	enOrigin := "Origin"
	enCathedral := "Cathedral"
	freeCharge := int64(0)
	facts := places.PlanningFactsResult{
		Release: places.Release{ID: "00000000-0000-0000-0000-0000000000r1", Version: "hcm-r1"},
		Places: map[string]places.PlanningPlace{
			"p017": {
				ID: "p017", NameVI: "Origin", NameEN: &enOrigin, Outdoor: false,
				Latitude: 10.77, Longitude: 106.70,
			},
			"p015": {
				ID: "p015", NameVI: "Cathedral", NameEN: &enCathedral, Outdoor: true,
				Latitude: 10.78, Longitude: 106.69,
				WeeklyHours:           [7][]places.Period{4: {{OpensAt: 480, ClosesAt: 1200}}},
				DefaultVisitChargeVND: &freeCharge,
			},
		},
		Options: map[string]places.PlanningOption{
			"p015-m2":   {ID: "p015-m2", PlaceID: "p015", Name: "Parking", PriceVND: 5_000, VisitChargeRelation: "addOn"},
			"p015-free": {ID: "p015-free", PlaceID: "p015", Name: "Free Entry", PriceVND: 0, VisitChargeRelation: "coversVisit"},
		},
		TravelMinutes: map[places.TravelLeg]int{
			{From: "p017", To: "p015"}: 10,
			{From: "p015", To: "p017"}: 10,
		},
	}

	makeSaves := func(stored StoredSchedule, budget int64, members []GroupMember, relErr error, clock func() time.Time) Saves {
		rel := sharedReleaseStub{result: facts, err: relErr}
		return Saves{
			Store: &viewStoreStub{stored: stored},
			Evaluator: Evaluator{
				Evidence: Evidence{
					Releases:  rel,
					Calendars: sharedCalendarStub{},
					Display:   rel,
				},
				Groups:    groupLimitsStub{inputs: GroupInputs{GroupBudgetVnd: &budget, Members: members}},
				Forecasts: sharedForecastStub{err: errors.New("forecast unavailable")},
				Now:       clock,
			},
		}
	}

	baseReq := SharedScheduleEditRequest{
		Revision: 3,
		Itinerary: []SharedScheduleDayInput{
			{
				Date: day,
				Stops: []SharedScheduleStopInput{
					{
						StopID:      "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24",
						PlaceID:     "p015",
						StartMinute: 540,
						EndMinute:   600,
						Selections: []SharedScheduleSelectionInput{
							{
								ParticipantID: viewCreatorID,
								Options:       []SharedScheduleOptionInput{{OptionID: "p015-m2", Quantity: 1}},
							},
						},
					},
				},
			},
		},
	}

	t.Run("non-participant lower cap is ignored and warnings allow reviewDigest", func(t *testing.T) {
		members := []GroupMember{
			{AccountID: viewCreatorID, DisplayName: "An", Eligible: true, PersonalCapVnd: nil},
			{AccountID: viewOtherID, DisplayName: "Linh", Eligible: true, PersonalCapVnd: ptrInt64(1_000)}, // non-participant
		}
		saves := makeSaves(sampleStoredGroupSchedule(ManualMode), 200_000, members, nil, now)
		got, err := saves.EvaluateSharedEdit(context.Background(), viewActor(viewOtherID), viewedScheduleID, baseReq, English)
		if err != nil {
			t.Fatalf("EvaluateSharedEdit: %v", err)
		}
		if got.Result.TotalVnd != 5_000 {
			t.Errorf("TotalVnd = %d, want 5000", got.Result.TotalVnd)
		}
		if len(got.Result.Violations) != 0 || got.ReviewDigest == nil {
			t.Errorf("violations = %+v, digest = %v; want no violations and non-nil digest", got.Result.Violations, got.ReviewDigest)
		}
		if len(got.Result.Warnings) == 0 {
			t.Errorf("expected forecastUnavailable warning to be preserved")
		}
	})

	t.Run("agent mode multiplies quantities and requires explicit free-entry selection", func(t *testing.T) {
		members := []GroupMember{{AccountID: viewCreatorID, DisplayName: "An", Eligible: true}}
		saves := makeSaves(sampleStoredGroupSchedule(AgentMode), 200_000, members, nil, now)

		agentReq := baseReq
		agentReq.Itinerary = []SharedScheduleDayInput{
			{
				Date: day,
				Stops: []SharedScheduleStopInput{
					{
						StopID:      "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24",
						PlaceID:     "p015",
						StartMinute: 540,
						EndMinute:   600,
						Selections: []SharedScheduleSelectionInput{
							{
								ParticipantID: viewCreatorID,
								Options: []SharedScheduleOptionInput{
									{OptionID: "p015-free", Quantity: 1},
									{OptionID: "p015-m2", Quantity: 3},
								},
							},
						},
					},
				},
			},
		}
		got, err := saves.EvaluateSharedEdit(context.Background(), viewActor(viewOtherID), viewedScheduleID, agentReq, English)
		if err != nil {
			t.Fatalf("EvaluateSharedEdit(Agent valid): %v", err)
		}
		if got.Result.TotalVnd != 15_000 || got.ReviewDigest == nil {
			t.Errorf("Agent valid: total=%d digest=%v, want 15000 and non-nil digest", got.Result.TotalVnd, got.ReviewDigest)
		}

		// Missing selection in Agent Mode -> incomplete spending violation, nil reviewDigest.
		emptyReq := baseReq
		emptyReq.Itinerary = []SharedScheduleDayInput{
			{
				Date: day,
				Stops: []SharedScheduleStopInput{
					{StopID: "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24", PlaceID: "p015", StartMinute: 540, EndMinute: 600},
				},
			},
		}
		incomplete, err := saves.EvaluateSharedEdit(context.Background(), viewActor(viewOtherID), viewedScheduleID, emptyReq, English)
		if err != nil {
			t.Fatalf("EvaluateSharedEdit(Agent incomplete): %v", err)
		}
		if len(incomplete.Result.Violations) == 0 || incomplete.ReviewDigest != nil {
			t.Errorf("Agent incomplete: violations=%+v digest=%v; want violation and nil digest", incomplete.Result.Violations, incomplete.ReviewDigest)
		}
	})

	t.Run("tripDatePast in Ho Chi Minh City returns violation and nil digest", func(t *testing.T) {
		members := []GroupMember{{AccountID: viewCreatorID, DisplayName: "An", Eligible: true}}
		pastClock := func() time.Time { return time.Date(2027, 1, 1, 17, 1, 0, 0, time.UTC) } // 00:01 ICT on 2027-01-02
		saves := makeSaves(sampleStoredGroupSchedule(ManualMode), 200_000, members, nil, pastClock)
		got, err := saves.EvaluateSharedEdit(context.Background(), viewActor(viewOtherID), viewedScheduleID, baseReq, English)
		if err != nil {
			t.Fatalf("EvaluateSharedEdit(past): %v", err)
		}
		if len(got.Result.Violations) == 0 || got.Result.Violations[0].Code != "tripDatePast" || got.ReviewDigest != nil {
			t.Errorf("past: violations=%+v digest=%v; want tripDatePast and nil digest", got.Result.Violations, got.ReviewDigest)
		}
	})

	t.Run("missing active release returns ErrReleaseUnavailable", func(t *testing.T) {
		members := []GroupMember{{AccountID: viewCreatorID, DisplayName: "An", Eligible: true}}
		saves := makeSaves(sampleStoredGroupSchedule(ManualMode), 200_000, members, ErrReleaseUnavailable, now)
		if _, err := saves.EvaluateSharedEdit(context.Background(), viewActor(viewOtherID), viewedScheduleID, baseReq, English); !errors.Is(err, ErrReleaseUnavailable) {
			t.Fatalf("err = %v, want ErrReleaseUnavailable", err)
		}
	})
}

type sharedReleaseStub struct {
	result places.PlanningFactsResult
	err    error
}

func (r sharedReleaseStub) Read(context.Context, places.PlanningFactsRequest) (places.PlanningFactsResult, error) {
	return r.result, r.err
}

func (r sharedReleaseStub) ReadForDisplay(context.Context, places.PlanningFactsRequest) (places.PlanningFactsResult, error) {
	return r.result, r.err
}

type sharedCalendarStub struct{}

func (sharedCalendarStub) ActiveHolidayCalendars(context.Context, []int) ([]HolidayCalendarRelease, error) {
	return nil, nil
}

type sharedForecastStub struct{ err error }

func (f sharedForecastStub) Forecast(context.Context, float64, float64) (CellForecast, error) {
	return CellForecast{}, f.err
}

type updateStoreStub struct {
	viewStoreStub
	releasesStub  sharedReleaseStub
	lastCmd       SharedScheduleUpdateCommand
	lastAccepted  AcceptedSharedUpdate
	updateCalls   int
	committed     StoredSchedule
	updateErr     error
	lockedAccount map[string]bool
	lockedGroup   *GroupInputs
}

func (u *updateStoreStub) UpdateSharedSchedule(ctx context.Context, cmd SharedScheduleUpdateCommand, decide DecideSharedScheduleUpdate) (StoredSchedule, error) {
	u.updateCalls++
	u.lastCmd = cmd
	if u.updateErr != nil {
		return StoredSchedule{}, u.updateErr
	}
	elig := u.lockedAccount
	if elig == nil {
		elig = map[string]bool{}
		for _, id := range cmd.AccountIDs {
			elig[id] = true
		}
	}
	accepted, err := decide(ctx, LockedSharedScheduleUpdate{
		Current:            u.stored,
		Evidence:           u.viewReleaseEvidence(),
		Group:              u.lockedGroup,
		AccountEligibility: elig,
	})
	if err != nil {
		return StoredSchedule{}, err
	}
	u.lastAccepted = accepted
	committed := u.stored
	committed.RevisionNo = accepted.NextRevisionNo
	committed.BudgetVnd = accepted.BudgetVnd
	committed.Warnings = accepted.Warnings
	committed.Stops = accepted.Stops
	for i := range committed.Participants {
		for _, ap := range accepted.Participants {
			if committed.Participants[i].AccountID == ap.AccountID {
				committed.Participants[i].EstimateVnd = ap.EstimateVnd
			}
		}
	}
	u.committed = committed
	return committed, nil
}

func (u *updateStoreStub) viewReleaseEvidence() Evidence {
	return Evidence{
		Releases:  u.releasesStub,
		Calendars: sharedCalendarStub{},
		Display:   u.releasesStub,
	}
}

type releaseByIDStub struct{ result places.PlanningFactsResult }

func (r releaseByIDStub) ReadRelease(context.Context, string, places.PlanningFactsRequest) (places.PlanningFactsResult, error) {
	return r.result, nil
}

type groupChoicesStub struct{ name string }

func (g groupChoicesStub) Read(context.Context, Actor, string) (GroupChoices, error) {
	return GroupChoices{Name: g.name}, nil
}

func TestUpdateSharedScheduleValidationDigestAndAcceptance(t *testing.T) {
	day := NewLocalDate(2027, 1, 1)
	now := func() time.Time { return time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC) }
	enOrigin := "Origin"
	enCathedral := "Cathedral"
	freeCharge := int64(0)
	facts := places.PlanningFactsResult{
		Release: places.Release{ID: "00000000-0000-0000-0000-0000000000r1", Version: "hcm-r1"},
		Places: map[string]places.PlanningPlace{
			"p017": {ID: "p017", NameVI: "Origin", NameEN: &enOrigin, Latitude: 10.77, Longitude: 106.70},
			"p015": {
				ID: "p015", NameVI: "Cathedral", NameEN: &enCathedral, Outdoor: true,
				Latitude: 10.78, Longitude: 106.69,
				WeeklyHours:           [7][]places.Period{4: {{OpensAt: 480, ClosesAt: 1200}}},
				DefaultVisitChargeVND: &freeCharge,
			},
		},
		Options: map[string]places.PlanningOption{
			"p015-m2": {ID: "p015-m2", PlaceID: "p015", Name: "Parking", PriceVND: 5_000, VisitChargeRelation: "addOn"},
		},
		TravelMinutes: map[places.TravelLeg]int{
			{From: "p017", To: "p015"}: 10,
			{From: "p015", To: "p017"}: 10,
		},
	}

	makeSaves := func(stored StoredSchedule, budget int64, lockedBudget *int64) (Saves, *updateStoreStub) {
		rel := sharedReleaseStub{result: facts}
		members := []GroupMember{{AccountID: viewCreatorID, DisplayName: "An", Eligible: true}}
		if lockedBudget == nil {
			lockedBudget = &budget
		}
		store := &updateStoreStub{
			viewStoreStub: viewStoreStub{stored: stored},
			releasesStub:  rel,
			lockedGroup:   &GroupInputs{GroupBudgetVnd: lockedBudget, Members: members},
		}
		saves := Saves{
			Store:    store,
			Releases: releaseByIDStub{result: facts},
			Choices:  groupChoicesStub{name: "Saigon Weekend"},
			Evaluator: Evaluator{
				Evidence:  Evidence{Releases: rel, Calendars: sharedCalendarStub{}, Display: rel},
				Groups:    groupLimitsStub{inputs: GroupInputs{GroupBudgetVnd: &budget, Members: members}},
				Forecasts: sharedForecastStub{err: errors.New("forecast unavailable")},
				Now:       now,
			},
			NewScheduleID: func() string { return "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" },
		}
		return saves, store
	}

	retainedStopID := "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24"
	addedStopClientID := "99999999-9999-4999-8999-999999999999"
	editReq := SharedScheduleEditRequest{
		Revision: 3,
		Itinerary: []SharedScheduleDayInput{
			{
				Date: day,
				Stops: []SharedScheduleStopInput{
					{
						StopID: retainedStopID, PlaceID: "p015", StartMinute: 540, EndMinute: 600,
						Selections: []SharedScheduleSelectionInput{{ParticipantID: viewCreatorID, Options: []SharedScheduleOptionInput{{OptionID: "p015-m2", Quantity: 1}}}},
					},
					{
						StopID: addedStopClientID, PlaceID: "p015", StartMinute: 630, EndMinute: 690,
						Selections: []SharedScheduleSelectionInput{{ParticipantID: viewCreatorID, Options: []SharedScheduleOptionInput{{OptionID: "p015-m2", Quantity: 1}}}},
					},
				},
			},
		},
	}

	runID := "00000000-0000-0000-0000-0000000000f1"
	stored := sampleStoredGroupSchedule(ManualMode)
	stored.OriginatingRunID = &runID
	saves, store := makeSaves(stored, 200_000, nil)
	eval, err := saves.EvaluateSharedEdit(context.Background(), viewActor(viewOtherID), viewedScheduleID, editReq, English)
	if err != nil || eval.ReviewDigest == nil {
		t.Fatalf("EvaluateSharedEdit = (%+v, %v), want valid digest", eval, err)
	}

	t.Run("rejects mismatched reviewDigest without calling store write", func(t *testing.T) {
		_, err := saves.UpdateSharedSchedule(context.Background(), viewActor(viewOtherID), viewedScheduleID, SharedScheduleUpdateRequest{
			SharedScheduleEditRequest: editReq,
			ReviewDigest:              "r1.00000000000000000000000000000000",
			Language:                  English,
		})
		var reviewReq *SharedScheduleReviewRequiredError
		if !errors.As(err, &reviewReq) || store.updateCalls != 0 {
			t.Fatalf("err = %v, updateCalls = %d; want *SharedScheduleReviewRequiredError and 0 store calls", err, store.updateCalls)
		}
	})

	t.Run("rejects invalid proposal without calling store write", func(t *testing.T) {
		bad := editReq
		bad.Itinerary = []SharedScheduleDayInput{}
		_, err := saves.UpdateSharedSchedule(context.Background(), viewActor(viewOtherID), viewedScheduleID, SharedScheduleUpdateRequest{
			SharedScheduleEditRequest: bad,
			ReviewDigest:              *eval.ReviewDigest,
			Language:                  English,
		})
		var invalid *SharedScheduleInvalidError
		if !errors.As(err, &invalid) || store.updateCalls != 0 {
			t.Fatalf("err = %v, updateCalls = %d; want *SharedScheduleInvalidError and 0 store calls", err, store.updateCalls)
		}
	})

	t.Run("rechecks lowered budget inside transaction and rejects", func(t *testing.T) {
		tightSaves, tightStore := makeSaves(stored, 200_000, ptrInt64(5_000))
		_, err := tightSaves.UpdateSharedSchedule(context.Background(), viewActor(viewOtherID), viewedScheduleID, SharedScheduleUpdateRequest{
			SharedScheduleEditRequest: editReq,
			ReviewDigest:              *eval.ReviewDigest,
			Language:                  English,
		})
		var invalid *SharedScheduleInvalidError
		if !errors.As(err, &invalid) || tightStore.updateCalls != 1 {
			t.Fatalf("err = %v, updateCalls = %d; want *SharedScheduleInvalidError after tx recheck", err, tightStore.updateCalls)
		}
	})

	t.Run("accepts valid update, retains same-place stopId, assigns new stopId to added stop, preserves originatingRunId", func(t *testing.T) {
		got, err := saves.UpdateSharedSchedule(context.Background(), viewActor(viewOtherID), viewedScheduleID, SharedScheduleUpdateRequest{
			SharedScheduleEditRequest: editReq,
			ReviewDigest:              *eval.ReviewDigest,
			Language:                  English,
		})
		if err != nil {
			t.Fatalf("UpdateSharedSchedule: %v", err)
		}
		if got.SharedEdit == nil || got.SharedEdit.Revision != 4 || got.SharedEdit.State != SharedEditEditable {
			t.Errorf("SharedEdit = %+v, want {Revision:4 State:editable}", got.SharedEdit)
		}
		if store.lastAccepted.OriginatingRunID == nil || *store.lastAccepted.OriginatingRunID != runID {
			t.Errorf("OriginatingRunID = %v, want %s", store.lastAccepted.OriginatingRunID, runID)
		}
		if store.lastAccepted.Stops[0].StopID != retainedStopID {
			t.Errorf("retained stopId = %s, want %s", store.lastAccepted.Stops[0].StopID, retainedStopID)
		}
		if store.lastAccepted.Stops[1].StopID != "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" {
			t.Errorf("added stopId = %s, want server-assigned UUID", store.lastAccepted.Stops[1].StopID)
		}
	})
}

type groupLimitsStub struct {
	inputs GroupInputs
	err    error
}

func (g groupLimitsStub) Read(context.Context, Actor, string) (GroupInputs, error) {
	return g.inputs, g.err
}

func ptrInt64(v int64) *int64 { return &v }
