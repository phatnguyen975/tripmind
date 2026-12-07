package places

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type fakeVisitHistoryStore struct {
	records map[string][]string
	asked   [][]string
	err     error
}

func (f *fakeVisitHistoryStore) ListVisitedPlaceIDsByAccounts(_ context.Context, accountIDs []string) (map[string][]string, error) {
	f.asked = append(f.asked, append([]string(nil), accountIDs...))
	if f.err != nil {
		return nil, f.err
	}
	return f.records, nil
}

func TestVisitHistoryReturnsDistinctSortedIDsAndEmptySlice(t *testing.T) {
	lanID := "00000000-0000-0000-0000-0000000000d1"
	minhID := "00000000-0000-0000-0000-0000000000d2"
	otherID := "00000000-0000-0000-0000-0000000000d9"

	store := &fakeVisitHistoryStore{
		records: map[string][]string{
			lanID:   {"p079", "p002", "p079"},
			otherID: {"p019"},
		},
	}
	reader := VisitHistoryReader{Store: store}

	got, err := reader.Read(context.Background(), []string{lanID, minhID})
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	want := map[string][]string{
		lanID:  {"p002", "p079"},
		minhID: {},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Read() = %#v, want %#v", got, want)
	}
	if got[minhID] == nil {
		t.Fatalf("minh history is nil, want non-nil empty slice")
	}
	if _, leaked := got[otherID]; leaked {
		t.Fatalf("unexpected unrequested account %q in result", otherID)
	}
}

func TestVisitHistoryCanonicalizesAndDeduplicatesParticipants(t *testing.T) {
	upperID := "00000000-0000-0000-0000-0000000000D1"
	lowerID := "00000000-0000-0000-0000-0000000000d1"
	secondID := "00000000-0000-0000-0000-0000000000d2"

	store := &fakeVisitHistoryStore{
		records: map[string][]string{
			lowerID: {"p002"},
		},
	}
	reader := VisitHistoryReader{Store: store}

	got, err := reader.Read(context.Background(), []string{upperID, lowerID, secondID})
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if len(store.asked) != 1 || !reflect.DeepEqual(store.asked[0], []string{lowerID, secondID}) {
		t.Fatalf("store asked = %#v, want single deduplicated canonical slice", store.asked)
	}
	if !reflect.DeepEqual(got[lowerID], []string{"p002"}) || len(got[secondID]) != 0 || got[secondID] == nil {
		t.Fatalf("Read() = %#v", got)
	}
}

func TestVisitHistoryEmptyInputSkipsStore(t *testing.T) {
	store := &fakeVisitHistoryStore{}
	reader := VisitHistoryReader{Store: store}

	for _, input := range [][]string{nil, {}} {
		got, err := reader.Read(context.Background(), input)
		if err != nil {
			t.Fatalf("Read(%v) error = %v", input, err)
		}
		if got == nil || len(got) != 0 {
			t.Fatalf("Read(%v) = %#v, want non-nil empty map", input, got)
		}
	}
	if len(store.asked) != 0 {
		t.Fatalf("store was called for empty input: %#v", store.asked)
	}
}

func TestVisitHistoryRejectsInvalidParticipantIDs(t *testing.T) {
	validID := "00000000-0000-0000-0000-0000000000d1"
	store := &fakeVisitHistoryStore{}
	reader := VisitHistoryReader{Store: store}

	for _, badID := range []string{
		"",
		"not-a-uuid",
		"000000000000000000000000000000d1",
		"{00000000-0000-0000-0000-0000000000d1}",
	} {
		_, err := reader.Read(context.Background(), []string{validID, badID})
		if !errors.Is(err, ErrInvalidParticipantID) {
			t.Errorf("Read(%q) error = %v, want ErrInvalidParticipantID", badID, err)
		}
	}
	if len(store.asked) != 0 {
		t.Fatalf("store was called for invalid participant IDs: %#v", store.asked)
	}
}

func TestVisitHistoryRequiresConfiguredStoreAndPropagatesErrors(t *testing.T) {
	validID := "00000000-0000-0000-0000-0000000000d1"
	if _, err := (VisitHistoryReader{}).Read(context.Background(), []string{validID}); err == nil {
		t.Fatal("expected error when store is nil")
	}

	boom := errors.New("database unavailable")
	_, err := VisitHistoryReader{Store: &fakeVisitHistoryStore{err: boom}}.Read(context.Background(), []string{validID})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want store error", err)
	}
}
