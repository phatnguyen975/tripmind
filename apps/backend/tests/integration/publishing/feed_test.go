//go:build integration

package publishingintegration

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

const feedContract = "paths/publishing/posts.yaml"

// feedAs reads the feed with the raw query and Authorization value.
func (s *server) feedAs(authorization, rawQuery string) *httptest.ResponseRecorder {
	s.t.Helper()
	target := "/posts"
	if rawQuery != "" {
		target += "?" + rawQuery
	}
	request := httptest.NewRequest(http.MethodGet, target, nil)
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	response := httptest.NewRecorder()
	s.handler.ServeHTTP(response, request)
	return response
}

func (s *server) documentedFeed(response *httptest.ResponseRecorder, status string) {
	s.t.Helper()
	s.documentedAt(response, feedContract, "get", status)
}

// publishFeedMoment publishes a moment as the account at the clock's time.
func (s *server) publishFeedMoment(account, key string, at time.Time, text string) string {
	s.t.Helper()
	s.clock.Set(at)
	response := s.publishAs(account, key, paragraphOf(text))
	s.documented(response, "201")
	id, _ := postOf(s.t, response)["postId"].(string)
	return id
}

func itemsOf(t *testing.T, response *httptest.ResponseRecorder) []map[string]any {
	t.Helper()
	raw, _ := postOf(t, response)["items"].([]any)
	items := make([]map[string]any, len(raw))
	for i, item := range raw {
		items[i], _ = item.(map[string]any)
	}
	return items
}

func idsOf(items []map[string]any) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i], _ = item["postId"].(string)
	}
	return out
}

func nextCursorOf(t *testing.T, response *httptest.ResponseRecorder) any {
	t.Helper()
	cursor, present := postOf(t, response)["nextCursor"]
	if !present {
		t.Fatalf("no nextCursor in %s", response.Body.String())
	}
	return cursor
}

func ict(hour int) time.Time {
	return time.Date(2026, 12, 9, hour, 0, 0, 0, time.FixedZone("ICT", 7*3600))
}

// TestFeedListsNewestFirst covers FEAT-012-T01.5-AC-01.
func TestFeedListsNewestFirst(t *testing.T) {
	s := newServer(t)

	empty := s.feedAs("", "")
	s.documentedFeed(empty, "200")
	if got := strings.TrimSpace(empty.Body.String()); got != `{"items":[],"nextCursor":null}` {
		t.Fatalf("empty feed = %s", got)
	}

	minhPost := s.publishFeedMoment(minhID, keyOne, ict(8), "Minh at eight")
	lanPost := s.publishFeedMoment(lanID, keyTwo, ict(9), "Lan at nine")
	response := s.feedAs("", "")
	s.documentedFeed(response, "200")
	items := itemsOf(t, response)
	if want := []string{lanPost, minhPost}; !reflect.DeepEqual(idsOf(items), want) {
		t.Fatalf("order = %v, want Lan then Minh %v", idsOf(items), want)
	}
	for i, wantAuthor := range []string{"Lan", "Minh"} {
		author, _ := items[i]["author"].(map[string]any)
		if author["displayName"] != wantAuthor || items[i]["viewer"] != nil {
			t.Fatalf("item %d = %v, want author %s and a null viewer", i, items[i], wantAuthor)
		}
	}
	if items[0]["publishedAt"] != "2026-12-09T02:00:00Z" || items[1]["publishedAt"] != "2026-12-09T01:00:00Z" {
		t.Fatalf("publishedAt = %v, %v", items[0]["publishedAt"], items[1]["publishedAt"])
	}
	if nextCursorOf(t, response) != nil {
		t.Fatalf("nextCursor = %v, want null", nextCursorOf(t, response))
	}
}

// TestFeedPagesByPositionWithoutRepeats covers FEAT-012-T01.5-AC-02.
func TestFeedPagesByPositionWithoutRepeats(t *testing.T) {
	s := newServer(t)
	var published []string // oldest first
	for i := 0; i < 25; i++ {
		account := lanID
		if i%2 == 1 {
			account = minhID
		}
		at := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Minute)
		published = append(published, s.publishFeedMoment(account, fmt.Sprintf("feed-page-key-%02d-%s", i, account[len(account)-2:]), at, fmt.Sprintf("Moment %02d", i)))
	}
	newestFirst := make([]string, len(published))
	for i, id := range published {
		newestFirst[len(published)-1-i] = id
	}

	first := s.feedAs("", "limit=10")
	s.documentedFeed(first, "200")
	if !reflect.DeepEqual(idsOf(itemsOf(t, first)), newestFirst[:10]) {
		t.Fatalf("first page = %v, want %v", idsOf(itemsOf(t, first)), newestFirst[:10])
	}

	// A moment published after the first page does not shift the later pages.
	late := s.publishFeedMoment(minhID, "feed-late-key-0001", time.Date(2026, 12, 9, 6, 0, 0, 0, time.UTC), "Published late")

	cursor, _ := nextCursorOf(t, first).(string)
	second := s.feedAs("", "cursor="+url.QueryEscape(cursor)) // default size
	s.documentedFeed(second, "200")
	if want := newestFirst[10:25]; !reflect.DeepEqual(idsOf(itemsOf(t, second)), want) {
		t.Fatalf("second page = %v, want the remaining 15 %v", idsOf(itemsOf(t, second)), want)
	}
	if nextCursorOf(t, second) != nil {
		t.Fatalf("the last page has nextCursor %v, want null", nextCursorOf(t, second))
	}

	// The same cursor with another size still starts after the first page.
	smaller := s.feedAs("", "limit=10&cursor="+url.QueryEscape(cursor))
	s.documentedFeed(smaller, "200")
	if want := newestFirst[10:20]; !reflect.DeepEqual(idsOf(itemsOf(t, smaller)), want) {
		t.Fatalf("page of 10 = %v, want %v", idsOf(itemsOf(t, smaller)), want)
	}
	third := s.feedAs("", "limit=10&cursor="+url.QueryEscape(nextCursorOf(t, smaller).(string)))
	s.documentedFeed(third, "200")
	if want := newestFirst[20:25]; !reflect.DeepEqual(idsOf(itemsOf(t, third)), want) {
		t.Fatalf("third page = %v, want %v", idsOf(itemsOf(t, third)), want)
	}
	if nextCursorOf(t, third) != nil {
		t.Fatalf("third page nextCursor = %v, want null", nextCursorOf(t, third))
	}

	// A fresh read from the start shows the late moment first; no limit is at most 20.
	fresh := s.feedAs("", "")
	s.documentedFeed(fresh, "200")
	items := itemsOf(t, fresh)
	if len(items) != 20 || items[0]["postId"] != late {
		t.Fatalf("fresh read = %d items starting %v, want 20 starting with the late moment %s", len(items), idsOf(items)[:1], late)
	}
}

// Moments with the same publication time are ordered by identifier and are
// not skipped or repeated across a page boundary.
func TestFeedOrdersEqualTimesByIdentifier(t *testing.T) {
	s := newServer(t)
	same := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)
	for i, account := range []string{lanID, minhID} {
		for j := 0; j < 3; j++ {
			s.publishFeedMoment(account, fmt.Sprintf("feed-tie-key-%d-%d-aaaa", i, j), same, fmt.Sprintf("Tie %d %d", i, j))
		}
	}
	var want []string
	rows, err := s.db.QueryContext(t.Context(), `SELECT id::text FROM posts ORDER BY visible_since DESC, id ASC`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		want = append(want, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}

	var got []string
	query := "limit=4"
	for pages := 0; pages < 4; pages++ {
		response := s.feedAs("", query)
		s.documentedFeed(response, "200")
		got = append(got, idsOf(itemsOf(t, response))...)
		cursor, _ := nextCursorOf(t, response).(string)
		if cursor == "" {
			break
		}
		query = "limit=4&cursor=" + url.QueryEscape(cursor)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("paged order = %v, want identifier order %v", got, want)
	}
}

// TestFeedRejectsAnInvalidQuery covers FEAT-012-T01.5-AC-03.
func TestFeedRejectsAnInvalidQuery(t *testing.T) {
	s := newServer(t)
	for i := 0; i < 3; i++ {
		s.publishFeedMoment(lanID, fmt.Sprintf("feed-query-key-%04d", i), ict(9).Add(time.Duration(i)*time.Minute), "Some moment")
	}
	first := s.feedAs("", "limit=1")
	s.documentedFeed(first, "200")
	cursor := nextCursorOf(t, first).(string)

	altered := []byte(cursor)
	altered[len(altered)/2] ^= 0x01
	for name, rawQuery := range map[string]string{
		"limit zero":        "limit=0",
		"limit 51":          "limit=51",
		"non-numeric limit": "limit=ten",
		"malformed cursor":  "cursor=not-a-cursor",
		"altered cursor":    "cursor=" + url.QueryEscape(string(altered)),
		"repeated limit":    "limit=1&limit=2",
		"repeated cursor":   "cursor=" + url.QueryEscape(cursor) + "&cursor=" + url.QueryEscape(cursor),
		"unknown parameter": "authorId=" + lanID,
	} {
		t.Run(name, func(t *testing.T) {
			response := s.feedAs("", rawQuery)
			s.documentedFeed(response, "400")
			if got := problemType(t, response); got != "invalid-post-list-query" {
				t.Fatalf("type = %q, want invalid-post-list-query", got)
			}
		})
	}
	// The boundaries are accepted.
	for _, rawQuery := range []string{"limit=1", "limit=50"} {
		s.documentedFeed(s.feedAs("", rawQuery), "200")
	}
}

// TestFeedCarriesViewerStateAndHidesWithdrawnMoments covers
// FEAT-012-T01.5-AC-04.
func TestFeedCarriesViewerStateAndHidesWithdrawnMoments(t *testing.T) {
	s := newServer(t)
	lanPost := s.publishFeedMoment(lanID, keyOne, ict(9), "Lan at nine")
	minhPost := s.publishFeedMoment(minhID, keyTwo, ict(8), "Minh at eight")
	bitesPost := s.publishFeedMoment(minhID, keyThree, ict(7), "To be withdrawn")
	s.seedLikes(lanPost, minhID, bitesID)
	s.seedLikes(minhPost, lanID)
	s.withdraw(bitesPost)

	response := s.feedAs(s.bearer(minhID), "")
	s.documentedFeed(response, "200")
	items := itemsOf(t, response)
	if want := []string{lanPost, minhPost}; !reflect.DeepEqual(idsOf(items), want) {
		t.Fatalf("feed = %v, want the withdrawn moment absent: %v", idsOf(items), want)
	}
	wantViewers := []map[string]any{
		{"likedByMe": true, "canEdit": false, "canWithdraw": false},
		{"likedByMe": false, "canEdit": true, "canWithdraw": true},
	}
	for i, want := range wantViewers {
		if !reflect.DeepEqual(items[i]["viewer"], want) {
			t.Fatalf("item %d viewer = %v, want %v", i, items[i]["viewer"], want)
		}
	}
	if items[0]["likeCount"] != float64(2) {
		t.Fatalf("likeCount = %v, want 2", items[0]["likeCount"])
	}

	// A suspended Minh, whatever token he sends, reads the feed signed out.
	minhBefore := s.bearer(minhID)
	s.suspend(minhID)
	for name, authorization := range map[string]string{"token from before": minhBefore, "garbage": "Bearer nope", "pending account": s.bearer(pendingID)} {
		response := s.feedAs(authorization, "")
		s.documentedFeed(response, "200")
		for _, item := range itemsOf(t, response) {
			if item["viewer"] != nil {
				t.Fatalf("%s: viewer = %v, want null on every item", name, item["viewer"])
			}
		}
	}
}

// TestFeedHidesASuspendedAuthorWithoutGaps covers FEAT-012-T01.5-AC-05.
func TestFeedHidesASuspendedAuthorWithoutGaps(t *testing.T) {
	s := newServer(t)
	var ids []string // oldest first
	for i := 0; i < 6; i++ {
		account := minhID
		if i%2 == 0 {
			account = lanID
		}
		ids = append(ids, s.publishFeedMoment(account, fmt.Sprintf("feed-suspend-key-%02d-%s", i, account[len(account)-2:]),
			time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC).Add(time.Duration(i)*time.Minute), fmt.Sprintf("Moment %d", i)))
	}
	s.seedLikes(ids[4], bitesID, anID)
	original := idsOf(itemsOf(t, s.feedAs("", "")))
	likesAtFive := func() any { return itemsOf(t, s.feedAs("", ""))[1]["likeCount"] }
	if likesAtFive() != float64(2) {
		t.Fatalf("likeCount of Lan's moment = %v, want 2", likesAtFive())
	}

	first := s.feedAs("", "limit=2") // takes ids[5], ids[4]
	s.documentedFeed(first, "200")
	cursor := nextCursorOf(t, first).(string)

	s.suspend(lanID)
	remaining := []string{ids[5], ids[3], ids[1]} // Minh's moments, newest first
	response := s.feedAs("", "")
	s.documentedFeed(response, "200")
	if got := idsOf(itemsOf(t, response)); !reflect.DeepEqual(got, remaining) {
		t.Fatalf("feed after suspension = %v, want %v", got, remaining)
	}
	// Paging from a cursor taken before the suspension leaves no gap or repeat.
	next := s.feedAs("", "cursor="+url.QueryEscape(cursor))
	s.documentedFeed(next, "200")
	if got := idsOf(itemsOf(t, next)); !reflect.DeepEqual(got, []string{ids[3], ids[1]}) {
		t.Fatalf("page after the cursor = %v, want %v", got, []string{ids[3], ids[1]})
	}
	var paged []string
	query := "limit=1"
	for pages := 0; pages < 5; pages++ {
		page := s.feedAs("", query)
		s.documentedFeed(page, "200")
		paged = append(paged, idsOf(itemsOf(t, page))...)
		c, _ := nextCursorOf(t, page).(string)
		if c == "" {
			break
		}
		query = "limit=1&cursor=" + url.QueryEscape(c)
	}
	if !reflect.DeepEqual(paged, remaining) {
		t.Fatalf("paged feed = %v, want %v", paged, remaining)
	}

	s.reactivate(lanID)
	if got := idsOf(itemsOf(t, s.feedAs("", ""))); !reflect.DeepEqual(got, original) {
		t.Fatalf("feed after reactivation = %v, want the original order %v", got, original)
	}
	if likesAtFive() != float64(2) {
		t.Fatalf("likeCount after reactivation = %v, want 2", likesAtFive())
	}
}
