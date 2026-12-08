package planning

import (
	"context"
	"errors"
	"testing"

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
func TestViewHidesSchedulesTheViewerMayNotReadBeforeProjecting(t *testing.T) {
	group := viewGroupID
	for name, stored := range map[string]StoredSchedule{
		"another member's individual schedule": {ID: viewedScheduleID, CreatorID: viewOtherID},
		"a group schedule of the viewer":       {ID: viewedScheduleID, CreatorID: viewCreatorID, GroupID: &group},
		"a group schedule of another creator":  {ID: viewedScheduleID, CreatorID: viewOtherID, GroupID: &group},
	} {
		store, releases := &viewStoreStub{stored: stored}, &viewReleaseStub{}
		got, err := Saves{Store: store, Releases: releases}.View(context.Background(), viewActor(viewCreatorID), viewedScheduleID, English)
		if !errors.Is(err, ErrScheduleNotFound) || got.ID != "" || releases.reads != 0 {
			t.Errorf("%s: (%+v, %v), release reads %d; want ErrScheduleNotFound and no projection", name, got, err, releases.reads)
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
