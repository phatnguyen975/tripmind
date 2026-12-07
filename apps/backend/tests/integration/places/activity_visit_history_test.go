//go:build integration

package placesintegration

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

func TestPlanningVisitHistoryReturnsDistinctPlaceIDsAndEmptyForUnvisited(t *testing.T) {
	s := newActivityServer(t)

	// Lan (activityMember) checks in twice at p079 on separate local days,
	// once at p002, rates p079, and saves p019 without checking in there.
	s.checkInAt(activityMember, "p079", visitEpoch)
	s.checkInAt(activityMember, "p079", visitEpoch.Add(24*time.Hour))
	s.checkInAt(activityMember, "p002", visitEpoch)
	s.rate(activityMember, "p079", 4, "2026-12-09T05:00:00Z")
	s.saveAt(activityMember, "p019", visitEpoch)

	// Minh (activityOther) has no check-ins, only a saved place.
	s.saveAt(activityOther, "p019", visitEpoch)

	// A third unrequested member checks in at p019 and p079.
	thirdID := "00000000-0000-0000-0000-0000000000d9"
	s.exec(`INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES ($1, 'third@example.test', 'Third', 'member', 'active', 'hash', now())`, thirdID)
	s.checkInAt(thirdID, "p019", visitEpoch)
	s.checkInAt(thirdID, "p079", visitEpoch)

	reader := places.VisitHistoryReader{Store: postgres.PlaceActivity{Pool: s.pool}}
	got, err := reader.Read(s.ctx, []string{activityMember, activityOther})
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	want := map[string][]string{
		activityMember: {"p002", "p079"},
		activityOther:  {},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Read() = %#v, want %#v", got, want)
	}
	if got[activityOther] == nil {
		t.Fatal("unvisited participant history is nil, want non-nil empty slice")
	}
	if _, leaked := got[thirdID]; leaked {
		t.Fatalf("unrequested account %q leaked into visit history", thirdID)
	}
}

func TestPlanningVisitHistoryWorksForRetiredPlacesAndWithoutActiveRelease(t *testing.T) {
	s := newActivityServer(t)

	s.checkInAt(activityMember, "p019", visitEpoch)
	s.checkInAt(activityMember, "p002", visitEpoch)
	s.retire("p019")

	reader := places.VisitHistoryReader{Store: postgres.PlaceActivity{Pool: s.pool}}
	got, err := reader.Read(s.ctx, []string{activityMember})
	if err != nil {
		t.Fatalf("Read() after retire error = %v", err)
	}
	want := []string{"p002", "p019"}
	if !reflect.DeepEqual(got[activityMember], want) {
		t.Fatalf("after retire: Read() = %#v, want %#v", got[activityMember], want)
	}

	s.exec(`UPDATE checked_releases SET is_active = false`)
	got, err = reader.Read(s.ctx, []string{activityMember})
	if err != nil {
		t.Fatalf("Read() without active release error = %v", err)
	}
	if !reflect.DeepEqual(got[activityMember], want) {
		t.Fatalf("without active release: Read() = %#v, want %#v", got[activityMember], want)
	}
}

func TestPlanningVisitHistoryCanonicalizesDeduplicatesAndValidates(t *testing.T) {
	s := newActivityServer(t)
	s.checkInAt(activityMember, "p002", visitEpoch)

	reader := places.VisitHistoryReader{Store: postgres.PlaceActivity{Pool: s.pool}}

	empty, err := reader.Read(s.ctx, nil)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("Read(nil) = %#v, err %v; want non-nil empty map", empty, err)
	}

	got, err := reader.Read(s.ctx, []string{strings.ToUpper(activityMember), activityMember})
	if err != nil {
		t.Fatalf("Read(duplicate) error = %v", err)
	}
	if len(got) != 1 || !reflect.DeepEqual(got[activityMember], []string{"p002"}) {
		t.Fatalf("Read(duplicate) = %#v", got)
	}

	if _, err := reader.Read(s.ctx, []string{activityMember, "not-a-uuid"}); !errors.Is(err, places.ErrInvalidParticipantID) {
		t.Fatalf("Read(invalid) error = %v, want ErrInvalidParticipantID", err)
	}
}

func TestPlanningVisitHistoryScopesOverlappingParticipants(t *testing.T) {
	s := newActivityServer(t)

	s.checkInAt(activityMember, "p002", visitEpoch)
	s.checkInAt(activityMember, "p079", visitEpoch)
	s.checkInAt(activityOther, "p019", visitEpoch)
	s.checkInAt(activityOther, "p079", visitEpoch)

	reader := places.VisitHistoryReader{Store: postgres.PlaceActivity{Pool: s.pool}}
	got, err := reader.Read(s.ctx, []string{activityMember, activityOther})
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	want := map[string][]string{
		activityMember: {"p002", "p079"},
		activityOther:  {"p019", "p079"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Read() = %#v, want %#v", got, want)
	}
}
