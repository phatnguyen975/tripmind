package planning

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

const (
	viewedScheduleID = "6a1f0c52-8d3b-4e7a-9c14-2b5d7e9f3a60"
	viewCreatorID    = "00000000-0000-0000-0000-0000000000a1"
	viewOtherID      = "00000000-0000-0000-0000-0000000000a2"
	viewGroupID      = "00000000-0000-0000-0000-0000000000c1"
)

// viewStoreStub answers ReadSchedule and nothing else.
type viewStoreStub struct {
	ScheduleStore
	stored StoredSchedule
	err    error
	reads  []string
}

func (s *viewStoreStub) ReadSchedule(_ context.Context, id string) (StoredSchedule, error) {
	s.reads = append(s.reads, id)
	return s.stored, s.err
}

// viewReleaseStub fails the test's expectation when the release is read.
type viewReleaseStub struct{ reads int }

func (r *viewReleaseStub) ReadRelease(context.Context, string, places.PlanningFactsRequest) (places.PlanningFactsResult, error) {
	r.reads++
	return places.PlanningFactsResult{}, errors.New("the release must not be read")
}

func viewActor(account string) Actor {
	return Actor{AccountID: account, Role: "member", Status: "active"}
}

func TestViewDeniesAnActorWhoIsNotEligibleBeforeAnyLookup(t *testing.T) {
	for _, actor := range []Actor{
		{},
		{AccountID: viewCreatorID, Role: "member", Status: "suspended"},
		{AccountID: viewCreatorID, Role: "member", Status: "pending_activation"},
		{AccountID: viewCreatorID, Role: "business", Status: "active"},
		{AccountID: viewCreatorID, Role: "admin", Status: "active"},
	} {
		store, releases := &viewStoreStub{}, &viewReleaseStub{}
		got, err := Saves{Store: store, Releases: releases}.View(context.Background(), actor, viewedScheduleID, English)
		if !errors.Is(err, ErrAccessDenied) || got.ID != "" || len(store.reads) != 0 || releases.reads != 0 {
			t.Errorf("%+v: (%+v, %v), reads %v; want ErrAccessDenied and no lookup", actor, got, err, store.reads)
		}
	}
}

func TestViewTreatsAMalformedIdentifierAsNotFoundWithoutReading(t *testing.T) {
	for _, id := range []string{"", "not-a-uuid", "6a1f0c528d3b4e7a9c142b5d7e9f3a60", "{6a1f0c52-8d3b-4e7a-9c14-2b5d7e9f3a60}"} {
		store := &viewStoreStub{}
		got, err := Saves{Store: store, Releases: &viewReleaseStub{}}.View(context.Background(), viewActor(viewCreatorID), id, English)
		if !errors.Is(err, ErrScheduleNotFound) || got.ID != "" || len(store.reads) != 0 {
			t.Errorf("%q: (%+v, %v), reads %v; want ErrScheduleNotFound and no read", id, got, err, store.reads)
		}
	}
}

func TestViewCanonicalizesTheIdentifierAndPassesAnUnknownScheduleThrough(t *testing.T) {
	store := &viewStoreStub{err: ErrScheduleNotFound}
	got, err := Saves{Store: store, Releases: &viewReleaseStub{}}.View(context.Background(), viewActor(viewCreatorID), "6A1F0C52-8D3B-4E7A-9C14-2B5D7E9F3A60", English)
	if !errors.Is(err, ErrScheduleNotFound) || got.ID != "" {
		t.Fatalf("View = (%+v, %v), want ErrScheduleNotFound", got, err)
	}
	if len(store.reads) != 1 || store.reads[0] != viewedScheduleID {
		t.Fatalf("reads = %v, want one read of the lower-case identifier", store.reads)
	}
}

// Access is decided on the stored schedule before any release fact is read, so
// a schedule the viewer may not read is not described.
func TestViewHidesAnotherMembersIndividualScheduleBeforeProjecting(t *testing.T) {
	store, releases := &viewStoreStub{stored: StoredSchedule{ID: viewedScheduleID, CreatorID: viewOtherID}}, &viewReleaseStub{}
	got, err := Saves{Store: store, Releases: releases}.View(context.Background(), viewActor(viewCreatorID), viewedScheduleID, English)
	if !errors.Is(err, ErrScheduleNotFound) || got.ID != "" || releases.reads != 0 {
		t.Fatalf("View = (%+v, %v), release reads %d; want ErrScheduleNotFound and no projection", got, err, releases.reads)
	}
}

// viewGroupStub is the group side of a View: the access read, which names the
// group, and the read of its current limits. Both record their order.
type viewGroupStub struct {
	calls  *[]string
	choice GroupChoices
	access error
	limits GroupInputs
	read   error
}

func (g viewGroupStub) Read(_ context.Context, actor Actor, groupID string) (GroupChoices, error) {
	*g.calls = append(*g.calls, "access:"+actor.AccountID+":"+groupID)
	return g.choice, g.access
}

type viewLimitsStub struct{ viewGroupStub }

func (g viewLimitsStub) Read(_ context.Context, actor Actor, groupID string) (GroupInputs, error) {
	*g.calls = append(*g.calls, "limits:"+actor.AccountID+":"+groupID)
	return g.limits, g.read
}

// orderedReleaseStub records that the release was read, and reads nothing.
type orderedReleaseStub struct{ calls *[]string }

func (r orderedReleaseStub) ReadRelease(context.Context, string, places.PlanningFactsRequest) (places.PlanningFactsResult, error) {
	*r.calls = append(*r.calls, "release")
	return places.PlanningFactsResult{}, nil
}

func groupViewSources(group viewGroupStub) (Saves, *[]string) {
	calls := &[]string{}
	group.calls = calls
	budget := int64(3_000_000)
	if group.limits.GroupBudgetVnd == nil {
		group.limits.GroupBudgetVnd = &budget
	}
	stored := StoredSchedule{
		ID: viewedScheduleID, CreatorID: viewOtherID, CreatorDisplayName: "Minh", GroupID: ptrTo(viewGroupID),
		BudgetVnd: 3_000_000, StartingPlaceID: "p017",
		Participants: []StoredParticipant{
			{AccountID: viewCreatorID, DisplayName: "Linh", EstimateVnd: 900_000},
			{AccountID: viewOtherID, DisplayName: "Minh", EstimateVnd: 900_000},
		},
	}
	saves := Saves{
		Store: &viewStoreStub{stored: stored}, Releases: orderedReleaseStub{calls: calls},
		Choices: group, Evaluator: Evaluator{Groups: viewLimitsStub{group}},
	}
	return saves, calls
}

func ptrTo[T any](v T) *T { return &v }

// A current member reads a group schedule of someone else, whether or not they
// took part. The group is read through Travel Groups before anything is
// projected, and the status comes from the limits read now.
func TestViewServesAGroupScheduleToACurrentMemberAfterTheAccessCheck(t *testing.T) {
	saves, calls := groupViewSources(viewGroupStub{
		choice: GroupChoices{GroupID: viewGroupID, Name: "Saigon Weekend"},
		limits: GroupInputs{Members: []GroupMember{{AccountID: viewCreatorID, Eligible: true}, {AccountID: viewOtherID, Eligible: true}}},
	})

	got, err := saves.View(context.Background(), viewActor(viewCreatorID), viewedScheduleID, English)
	if err != nil {
		t.Fatal(err)
	}
	if got.Scope != GroupTrip || got.Group == nil || *got.Group != (StartedGroup{ID: viewGroupID, Name: "Saigon Weekend"}) {
		t.Fatalf("scope %v, group %+v, want a group schedule of Saigon Weekend", got.Scope, got.Group)
	}
	if got.CreatorDisplayName != "Minh" || got.TotalVnd != 1_800_000 || got.BudgetAtAcceptanceVnd != 3_000_000 {
		t.Errorf("creator %q, total %d, budget at acceptance %d; want Minh, 1800000, 3000000", got.CreatorDisplayName, got.TotalVnd, got.BudgetAtAcceptanceVnd)
	}
	if got.BudgetStatus == nil || got.BudgetStatus.State != WithinLimits || got.BudgetStatus.CurrentGroupBudgetVnd != 3_000_000 {
		t.Errorf("budget status = %+v, want withinLimits under 3000000", got.BudgetStatus)
	}
	access := "access:" + viewCreatorID + ":" + viewGroupID
	if len(*calls) != 3 || (*calls)[0] != access || !slices.Contains(*calls, "limits:"+viewCreatorID+":"+viewGroupID) || !slices.Contains(*calls, "release") {
		t.Errorf("reads = %v, want the access check first, then the limits and the release", *calls)
	}
}

// A viewer who is not a current member of the group, the creator after leaving
// included, is refused by Travel Groups before the release is read.
func TestViewHidesAGroupScheduleFromAViewerTheGroupRefusesBeforeProjecting(t *testing.T) {
	saves, calls := groupViewSources(viewGroupStub{access: ErrGroupNotFound})

	got, err := saves.View(context.Background(), viewActor(viewOtherID), viewedScheduleID, English)
	if !errors.Is(err, ErrScheduleNotFound) || got.ID != "" {
		t.Fatalf("View = (%+v, %v), want ErrScheduleNotFound", got, err)
	}
	if len(*calls) != 1 {
		t.Fatalf("reads = %v, want only the refused access check", *calls)
	}
}

// FEAT-004-T06.3-AC-04: the access check grants the viewer and the read of the
// limits then refuses them, for example because they left the group in between.
// The answer is not found, never a schedule without its group or its status.
func TestViewNeverReturnsAGroupScheduleWithoutItsGroupOrStatus(t *testing.T) {
	saves, _ := groupViewSources(viewGroupStub{choice: GroupChoices{GroupID: viewGroupID, Name: "Saigon Weekend"}, read: ErrGroupNotFound})

	got, err := saves.View(context.Background(), viewActor(viewCreatorID), viewedScheduleID, English)
	if !errors.Is(err, ErrScheduleNotFound) || got.ID != "" || got.Group != nil || got.BudgetStatus != nil {
		t.Fatalf("View = (%+v, %v), want ErrScheduleNotFound and no schedule", got, err)
	}
}

func TestViewNeedsItsGroupSourcesForAGroupSchedule(t *testing.T) {
	saves, _ := groupViewSources(viewGroupStub{})
	saves.Choices = nil
	if _, err := saves.View(context.Background(), viewActor(viewCreatorID), viewedScheduleID, English); err == nil || errors.Is(err, ErrScheduleNotFound) {
		t.Fatalf("View = %v, want a configuration error", err)
	}
}

func TestViewPassesGroupReadFailuresThrough(t *testing.T) {
	failure := errors.New("connection refused")
	for name, group := range map[string]viewGroupStub{
		"access check": {access: failure},
		"limits read":  {choice: GroupChoices{GroupID: viewGroupID, Name: "Saigon Weekend"}, read: failure},
	} {
		saves, _ := groupViewSources(group)
		if got, err := saves.View(context.Background(), viewActor(viewCreatorID), viewedScheduleID, English); !errors.Is(err, failure) || got.ID != "" {
			t.Errorf("%s: (%+v, %v), want the failure and no data", name, got, err)
		}
	}
}

func TestViewPassesStorageErrorsThroughAndNeedsItsSources(t *testing.T) {
	failure := errors.New("connection refused")
	if got, err := (Saves{Store: &viewStoreStub{err: failure}, Releases: &viewReleaseStub{}}).View(context.Background(), viewActor(viewCreatorID), viewedScheduleID, English); !errors.Is(err, failure) || got.ID != "" {
		t.Fatalf("View = (%+v, %v), want the storage error and no data", got, err)
	}
	if _, err := (Saves{}).View(context.Background(), viewActor(viewCreatorID), viewedScheduleID, English); err == nil {
		t.Fatal("missing sources must fail")
	}
}

// FEAT-006-T05.7-AC-03 and AC-04: only an Agent Mode schedule shows the units
// of its options.
func TestViewShowsQuantitiesOnlyForAnAgentSchedule(t *testing.T) {
	for mode, want := range map[string]int64{AgentMode: 3, ManualMode: 0} {
		stored := StoredSchedule{
			ID: viewedScheduleID, CreatorID: viewCreatorID, Mode: mode, StartingPlaceID: "p017",
			Participants: []StoredParticipant{{AccountID: viewCreatorID, DisplayName: "Linh", EstimateVnd: 45_000}},
			Stops: []AcceptedStop{{
				StopID: "s1", Date: NewLocalDate(2026, time.December, 12), Position: 1, PlaceID: "p001",
				Options: []AcceptedOption{{AccountID: viewCreatorID, OptionID: "p001-d1", Quantity: 3}},
			}},
		}
		saves := Saves{Store: &viewStoreStub{stored: stored}, Releases: orderedReleaseStub{calls: &[]string{}}}

		got, err := saves.View(context.Background(), viewActor(viewCreatorID), viewedScheduleID, English)
		if err != nil {
			t.Fatal(err)
		}
		if quantity := got.Itinerary[0].Stops[0].Selections[0].Options[0].Quantity; quantity != want {
			t.Errorf("%s quantity = %d, want %d", mode, quantity, want)
		}
	}
}

func TestViewAttachesSharedEditOnlyForGroupSchedulesAndChecksHoChiMinhDate(t *testing.T) {
	firstDay := NewLocalDate(2026, time.December, 12)
	groupSaves, _ := groupViewSources(viewGroupStub{
		choice: GroupChoices{GroupID: viewGroupID, Name: "Saigon Weekend"},
		limits: GroupInputs{Members: []GroupMember{{AccountID: viewCreatorID, Eligible: true}}},
	})
	store := groupSaves.Store.(*viewStoreStub)
	store.stored.RevisionNo = 3
	store.stored.Days = []DayDocument{{Date: firstDay.String(), OpensAtMinute: 480, ClosesAtMinute: 1260}}

	groupSaves.Evaluator.Now = func() time.Time { return time.Date(2026, time.December, 12, 16, 59, 0, 0, time.UTC) } // 23:59 ICT on Dec 12
	gotEditable, err := groupSaves.View(context.Background(), viewActor(viewCreatorID), viewedScheduleID, English)
	if err != nil {
		t.Fatal(err)
	}
	if gotEditable.SharedEdit == nil || *gotEditable.SharedEdit != (SharedEdit{Revision: 3, State: SharedEditEditable}) {
		t.Errorf("SharedEdit at 23:59 ICT = %+v, want {Revision:3 State:editable}", gotEditable.SharedEdit)
	}

	groupSaves.Evaluator.Now = func() time.Time { return time.Date(2026, time.December, 12, 17, 0, 0, 0, time.UTC) } // 00:00 ICT on Dec 13
	gotPast, err := groupSaves.View(context.Background(), viewActor(viewCreatorID), viewedScheduleID, English)
	if err != nil {
		t.Fatal(err)
	}
	if gotPast.SharedEdit == nil || *gotPast.SharedEdit != (SharedEdit{Revision: 3, State: SharedEditTripDatePast}) {
		t.Errorf("SharedEdit at 00:00 ICT = %+v, want {Revision:3 State:tripDatePast}", gotPast.SharedEdit)
	}

	indivSaves := Saves{
		Store: &viewStoreStub{stored: StoredSchedule{
			ID: viewedScheduleID, RevisionNo: 1, CreatorID: viewCreatorID, Mode: ManualMode, StartingPlaceID: "p017",
			Days: []DayDocument{{Date: firstDay.String(), OpensAtMinute: 480, ClosesAtMinute: 1260}},
		}},
		Releases:  orderedReleaseStub{calls: &[]string{}},
		Evaluator: Evaluator{Now: groupSaves.Evaluator.Now},
	}
	gotIndiv, err := indivSaves.View(context.Background(), viewActor(viewCreatorID), viewedScheduleID, English)
	if err != nil {
		t.Fatal(err)
	}
	if gotIndiv.SharedEdit != nil {
		t.Errorf("individual SharedEdit = %+v, want nil", gotIndiv.SharedEdit)
	}
}

type replayStoreStub struct {
	ScheduleStore
	mapping    SaveMapping
	byRevision map[int64]StoredSchedule
	readRev    []int64
}

func (s *replayStoreStub) FindSaveRequest(context.Context, string, string) (SaveMapping, bool, error) {
	return s.mapping, true, nil
}

func (s *replayStoreStub) ReadSchedule(context.Context, string) (StoredSchedule, error) {
	return StoredSchedule{}, errors.New("replay must read the mapped revision, not current")
}

func (s *replayStoreStub) ReadScheduleRevision(_ context.Context, _ string, revisionNo int64) (StoredSchedule, error) {
	s.readRev = append(s.readRev, revisionNo)
	stored, ok := s.byRevision[revisionNo]
	if !ok {
		return StoredSchedule{}, ErrScheduleNotFound
	}
	return stored, nil
}

func TestSaveReplayReadsMappedRevisionWhenSuccessorExists(t *testing.T) {
	req := SaveRequest{
		SessionID: viewedScheduleID, InputRevision: 1, DraftRevision: 1,
		EstimateDigest: "e1.digest", IdempotencyKey: "save-key-replay-test-0001", Language: English,
	}
	store := &replayStoreStub{
		mapping: SaveMapping{ScheduleID: viewedScheduleID, RevisionNo: 1, RequestDigest: req.RequestDigest()},
		byRevision: map[int64]StoredSchedule{
			1: {
				ID: viewedScheduleID, RevisionNo: 1, CreatorID: viewCreatorID, Mode: ManualMode, StartingPlaceID: "p017",
				Days: []DayDocument{{Date: "2026-12-12", OpensAtMinute: 480, ClosesAtMinute: 1260}},
			},
			2: {
				ID: viewedScheduleID, RevisionNo: 2, CreatorID: viewCreatorID, Mode: ManualMode, StartingPlaceID: "p017",
				Days: []DayDocument{{Date: "2026-12-12", OpensAtMinute: 480, ClosesAtMinute: 1260}},
			},
		},
	}
	saves := Saves{
		Sessions: fakeSessions{record: SessionRecord{ID: viewedScheduleID, CreatorID: viewCreatorID, Mode: ManualMode, State: StateSaved}},
		Store:    store,
		Releases: orderedReleaseStub{calls: &[]string{}},
		Choices:  viewGroupStub{},
		Evaluator: Evaluator{
			Now: func() time.Time { return time.Date(2026, time.December, 7, 10, 0, 0, 0, time.UTC) },
		},
	}

	outcome, err := saves.Save(context.Background(), viewActor(viewCreatorID), req)
	if err != nil {
		t.Fatalf("Save replay: %v", err)
	}
	if !outcome.Replayed {
		t.Errorf("Replayed = false, want true")
	}
	if !slices.Equal(store.readRev, []int64{1}) {
		t.Errorf("ReadScheduleRevision calls = %v, want [1]", store.readRev)
	}
}

type fakeSessions struct {
	SessionStore
	record SessionRecord
}

func (f fakeSessions) FindSession(context.Context, string, string) (SessionRecord, error) {
	return f.record, nil
}
