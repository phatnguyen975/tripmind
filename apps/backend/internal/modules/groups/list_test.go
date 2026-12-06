package groups

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"testing"
	"time"
)

type listStoreStub struct {
	calls []listCall
	rows  []MemberGroup
	err   error
}

type listCall struct {
	accountID string
	after     *ListPosition
	limit     int
}

func (s *listStoreStub) ListMemberGroups(_ context.Context, accountID string, after *ListPosition, limit int) ([]MemberGroup, error) {
	s.calls = append(s.calls, listCall{accountID, after, limit})
	return s.rows, s.err
}

func memberGroups(count int) []MemberGroup {
	base := time.Date(2026, 12, 6, 10, 0, 0, 123456000, time.UTC)
	rows := make([]MemberGroup, count)
	for i := range rows {
		rows[i] = MemberGroup{
			GroupSummary: GroupSummary{ID: fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1), Name: fmt.Sprintf("Group %d", i+1), MemberCount: i + 1},
			JoinedAt:     base.Add(-time.Duration(i) * time.Hour),
		}
	}
	return rows
}

func TestListReadsOneExtraRowToDecideTheNextCursor(t *testing.T) {
	rows := memberGroups(3)
	store := &listStoreStub{rows: rows}

	page, err := GroupList{Store: store}.List(context.Background(), memberActor, ListQuery{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.calls) != 1 || store.calls[0].accountID != "member-id" || store.calls[0].after != nil || store.calls[0].limit != 3 {
		t.Fatalf("store calls = %+v, want one read of limit+1 rows for the requester from the start", store.calls)
	}
	if len(page.Items) != 2 || page.Items[0] != rows[0].GroupSummary || page.Items[1] != rows[1].GroupSummary {
		t.Fatalf("items = %+v, want the first two groups", page.Items)
	}
	position, err := DecodeListCursor(page.NextCursor)
	if err != nil || position.GroupID != rows[1].ID || !position.JoinedAt.Equal(rows[1].JoinedAt) {
		t.Fatalf("next cursor = %q decodes to (%+v, %v), want the position of the last item on the page", page.NextCursor, position, err)
	}
}

func TestListLastPageHasNoNextCursor(t *testing.T) {
	for name, count := range map[string]int{"fewer than the limit": 1, "exactly the limit": 2, "none": 0} {
		store := &listStoreStub{rows: memberGroups(count)}
		page, err := GroupList{Store: store}.List(context.Background(), memberActor, ListQuery{Limit: 2})
		if err != nil || page.NextCursor != "" || len(page.Items) != count || page.Items == nil {
			t.Errorf("%s: page = (%+v, %v), want %d items, a non-nil list and no cursor", name, page, err, count)
		}
	}
}

func TestListContinuesAfterTheCursorPosition(t *testing.T) {
	after := &ListPosition{JoinedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), GroupID: "00000000-0000-4000-8000-000000000009"}
	store := &listStoreStub{}
	if _, err := (GroupList{Store: store}).List(context.Background(), memberActor, ListQuery{Limit: 50, After: after}); err != nil {
		t.Fatal(err)
	}
	if len(store.calls) != 1 || store.calls[0].after != after || store.calls[0].limit != 51 {
		t.Fatalf("store calls = %+v, want the cursor position and limit+1", store.calls)
	}
}

func TestListDeniesAnIneligibleActorBeforeReadingAnything(t *testing.T) {
	for _, actor := range []Actor{
		{AccountID: "a", Role: "member", Status: "suspended"},
		{AccountID: "a", Role: "business", Status: "active"},
		{AccountID: "", Role: "member", Status: "active"},
	} {
		store := &listStoreStub{rows: memberGroups(1)}
		_, err := GroupList{Store: store}.List(context.Background(), actor, ListQuery{Limit: 20})
		if !errors.Is(err, ErrAccessDenied) || len(store.calls) != 0 {
			t.Errorf("%+v: error = %v, store calls = %d; want ErrAccessDenied and no read", actor, err, len(store.calls))
		}
	}
}

func TestListRejectsAPageSizeOutsideTheRange(t *testing.T) {
	for _, limit := range []int{-1, 0, 51, 1000} {
		store := &listStoreStub{}
		_, err := GroupList{Store: store}.List(context.Background(), memberActor, ListQuery{Limit: limit})
		if !errors.Is(err, ErrInvalidListQuery) || len(store.calls) != 0 {
			t.Errorf("limit %d: error = %v, store calls = %d; want ErrInvalidListQuery and no read", limit, err, len(store.calls))
		}
	}
}

func TestListReportsStorageFailures(t *testing.T) {
	failure := errors.New("connection refused")
	if _, err := (GroupList{Store: &listStoreStub{err: failure}}).List(context.Background(), memberActor, ListQuery{Limit: 20}); !errors.Is(err, failure) {
		t.Fatalf("error = %v, want the storage error", err)
	}
	if _, err := (GroupList{}).List(context.Background(), memberActor, ListQuery{Limit: 20}); err == nil {
		t.Fatal("a missing store must fail")
	}
}

func TestListCursorRoundTripsAtMicrosecondPrecision(t *testing.T) {
	want := ListPosition{JoinedAt: time.Date(2026, 12, 6, 2, 0, 0, 123456000, time.UTC), GroupID: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51"}
	cursor := EncodeListCursor(want)
	if cursor == "" || len(cursor) > 512 {
		t.Fatalf("cursor %q must be non-empty and within the documented 512 characters", cursor)
	}
	got, err := DecodeListCursor(cursor)
	if err != nil || !got.JoinedAt.Equal(want.JoinedAt) || got.GroupID != want.GroupID {
		t.Fatalf("decoded = (%+v, %v), want %+v", got, err, want)
	}
	local := ListPosition{JoinedAt: want.JoinedAt.In(time.FixedZone("ICT", 7*3600)), GroupID: want.GroupID}
	if EncodeListCursor(local) != cursor {
		t.Fatal("the cursor must not depend on the time zone the position carries")
	}
}

func TestDecodeListCursorRejectsWhatWeDidNotIssue(t *testing.T) {
	encode := func(payload string) string { return base64.RawURLEncoding.EncodeToString([]byte(payload)) }
	const id = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51"
	for name, raw := range map[string]string{
		"empty":                  "",
		"not base64":             "!!!",
		"padded base64":          base64.URLEncoding.EncodeToString([]byte(`{"j":"2026-12-06T02:00:00Z","g":"` + id + `"}`)),
		"not JSON":               encode("hello"),
		"empty object":           encode(`{}`),
		"missing group":          encode(`{"j":"2026-12-06T02:00:00Z"}`),
		"missing time":           encode(`{"g":"` + id + `"}`),
		"unknown field":          encode(`{"j":"2026-12-06T02:00:00Z","g":"` + id + `","x":1}`),
		"two values":             encode(`{"j":"2026-12-06T02:00:00Z","g":"` + id + `"}{}`),
		"number time":            encode(`{"j":1,"g":"` + id + `"}`),
		"time without zone":      encode(`{"j":"2026-12-06T02:00:00","g":"` + id + `"}`),
		"time with an offset":    encode(`{"j":"2026-12-06T09:00:00+07:00","g":"` + id + `"}`),
		"date only":              encode(`{"j":"2026-12-06","g":"` + id + `"}`),
		"time before 1970":       encode(`{"j":"1969-12-31T23:59:59Z","g":"` + id + `"}`),
		"time past year 9999":    encode(`{"j":"10000-01-01T00:00:00Z","g":"` + id + `"}`),
		"upper-case group":       encode(`{"j":"2026-12-06T02:00:00Z","g":"0B9C3C1E-6F2A-4D5E-9A87-2F1C7D3E4B51"}`),
		"group without dashes":   encode(`{"j":"2026-12-06T02:00:00Z","g":"0b9c3c1e6f2a4d5e9a872f1c7d3e4b51"}`),
		"group not a UUID":       encode(`{"j":"2026-12-06T02:00:00Z","g":"nope"}`),
		"null group":             encode(`{"j":"2026-12-06T02:00:00Z","g":null}`),
		"trailing zeros in time": encode(`{"j":"2026-12-06T02:00:00.100000Z","g":"` + id + `"}`),
		"nanosecond precision":   encode(`{"j":"2026-12-06T02:00:00.123456789Z","g":"` + id + `"}`),
		"array":                  encode(`["2026-12-06T02:00:00Z","` + id + `"]`),
	} {
		if _, err := DecodeListCursor(raw); !errors.Is(err, ErrMalformedListCursor) {
			t.Errorf("%s: error = %v, want ErrMalformedListCursor", name, err)
		}
	}
	valid := encode(`{"j":"2026-12-06T02:00:00Z","g":"` + id + `"}`)
	if _, err := DecodeListCursor(valid); err != nil {
		t.Errorf("a whole-second position must decode: %v", err)
	}
}
