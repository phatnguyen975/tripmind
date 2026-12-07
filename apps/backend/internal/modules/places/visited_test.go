package places

import (
	"context"
	"errors"
	"testing"
	"time"
)

// fakeVisitedStore serves a fixed list in list order.
type fakeVisitedStore struct {
	records []VisitedPlace
	asked   []int
	account string
	err     error
}

func (f *fakeVisitedStore) ListVisitedPlaces(_ context.Context, accountID string, after *ListPosition, limit int) ([]VisitedPlace, error) {
	f.account, f.asked = accountID, append(f.asked, limit)
	var out []VisitedPlace
	for _, r := range f.records {
		if after != nil && !r.LastCheckedInAt.Before(after.At) && (!r.LastCheckedInAt.Equal(after.At) || r.ID <= after.PlaceID) {
			continue
		}
		if len(out) == limit {
			break
		}
		out = append(out, r)
	}
	return out, f.err
}

func visitedRecords() []VisitedPlace {
	at := time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC)
	return []VisitedPlace{
		{ID: "p003", LastCheckedInAt: at.Add(time.Hour)}, {ID: "p001", LastCheckedInAt: at},
		{ID: "p002", LastCheckedInAt: at}, {ID: "p005", LastCheckedInAt: at.Add(-time.Hour)},
	}
}

func TestVisitedPagesWithOneEntryLookahead(t *testing.T) {
	store := &fakeVisitedStore{records: visitedRecords()}
	lister := VisitedLister{Store: store}
	first, err := lister.List(context.Background(), member, ListQuery{Limit: 2})
	if err != nil || len(first.Items) != 2 || first.Items[0].ID != "p003" || first.Items[1].ID != "p001" || first.NextCursor == "" {
		t.Fatalf("first page = %+v, err %v", first, err)
	}
	if store.asked[0] != 3 || store.account != member.AccountID {
		t.Fatalf("the store was asked for %d entries of %q, want the page size plus one of the actor's", store.asked[0], store.account)
	}
	position, err := DecodeListCursor(first.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	second, err := lister.List(context.Background(), member, ListQuery{Limit: 3, After: &position})
	if err != nil || len(second.Items) != 2 || second.Items[0].ID != "p002" || second.Items[1].ID != "p005" || second.NextCursor != "" {
		t.Fatalf("second page = %+v, err %v; want the remaining entries and no cursor", second, err)
	}
}

func TestVisitedReturnsAnEmptyPageForANewMember(t *testing.T) {
	page, err := VisitedLister{Store: &fakeVisitedStore{}}.List(context.Background(), member, ListQuery{Limit: DefaultListLimit})
	if err != nil || page.Items == nil || len(page.Items) != 0 || page.NextCursor != "" {
		t.Fatalf("page = %+v, err %v; want a non-nil empty list and no cursor", page, err)
	}
}

func TestVisitedChecksAccessAndLimit(t *testing.T) {
	store := &fakeVisitedStore{records: visitedRecords()}
	lister := VisitedLister{Store: store}
	if _, err := lister.List(context.Background(), Actor{AccountID: "a", Role: "admin", Status: "active"}, ListQuery{Limit: 20}); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("administrator list = %v, want ErrAccessDenied", err)
	}
	for _, limit := range []int{0, -1, 51} {
		if _, err := lister.List(context.Background(), member, ListQuery{Limit: limit}); !errors.Is(err, ErrInvalidListQuery) {
			t.Errorf("limit %d = %v, want ErrInvalidListQuery", limit, err)
		}
	}
	if len(store.asked) != 0 {
		t.Fatalf("the store was read for a refused request: %v", store.asked)
	}
}

func TestVisitedDoesNotMaskStoreErrors(t *testing.T) {
	boom := errors.New("database down")
	_, err := VisitedLister{Store: &fakeVisitedStore{err: boom}}.List(context.Background(), member, ListQuery{Limit: 20})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the store error", err)
	}
}
