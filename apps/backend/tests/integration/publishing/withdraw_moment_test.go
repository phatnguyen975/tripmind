//go:build integration

package publishingintegration

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

// withdrawCall is one DELETE /moments/{id} request. id may carry a query string.
func (s *server) withdrawCall(id string, c call) *httptest.ResponseRecorder {
	s.t.Helper()
	request := httptest.NewRequest(http.MethodDelete, "/moments/"+id, strings.NewReader(c.body))
	if c.contentType != "" {
		request.Header.Set("Content-Type", c.contentType)
	}
	if c.authorization != "" {
		request.Header.Set("Authorization", c.authorization)
	}
	response := httptest.NewRecorder()
	s.handler.ServeHTTP(response, request)
	return response
}

// withdrawAs withdraws the moment as the account.
func (s *server) withdrawAs(account, id string) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.withdrawCall(id, call{authorization: s.bearer(account)})
}

// documentedWithdraw checks a response of DELETE /moments/{postId} against the
// contract: its status, Cache-Control header and, for a problem, its schema.
func (s *server) documentedWithdraw(response *httptest.ResponseRecorder, status string) {
	s.t.Helper()
	s.documentedAt(response, momentContract, "delete", status)
}

// rowsOf is every stored row of the moment: the post, its revisions, likes and
// comments, so a test can show that nothing changed, not only the visible state.
func (s *server) rowsOf(id string) string {
	s.t.Helper()
	var rows string
	err := s.db.QueryRowContext(s.t.Context(), `SELECT
		coalesce((SELECT row_to_json(p)::text FROM posts p WHERE p.id = $1), '') || '|' ||
		coalesce((SELECT string_agg(row_to_json(r)::text, ',' ORDER BY r.revision_no) FROM post_revisions r WHERE r.post_id = $1), '') || '|' ||
		coalesce((SELECT string_agg(row_to_json(l)::text, ',' ORDER BY l.account_id) FROM post_likes l WHERE l.post_id = $1), '') || '|' ||
		coalesce((SELECT string_agg(row_to_json(c)::text, ',' ORDER BY c.id) FROM post_comments c WHERE c.post_id = $1), '')`, id).Scan(&rows)
	if err != nil {
		s.t.Fatal(err)
	}
	return rows
}

// lanMomentWithData is Lan's moment at 09:00 with 3 likes and 2 comments, edited
// once at 11:00 so it has two revisions.
func (s *server) lanMomentWithData() string {
	s.t.Helper()
	s.at(9, 0)
	id := s.lanMoment(breakfast)
	s.seedLikes(id, minhID, bitesID, anID)
	s.seedComment(id, minhID, "Looks delicious")
	s.seedComment(id, bitesID, "Come visit us")
	s.at(11, 0)
	s.documentedEdit(s.editAs(lanID, id, "1", updatedContent), "200")
	return id
}

// TestLanWithdrawsHerMomentAndItsDataIsKept covers FEAT-012-T01.7-AC-01.
func TestLanWithdrawsHerMomentAndItsDataIsKept(t *testing.T) {
	s := newServer(t)
	lan := s.lanMomentWithData()
	s.at(10, 0)
	minhResponse := s.publishAs(minhID, keyTwo, paragraphOf("Bún bò Huế"))
	s.documented(minhResponse, "201")
	minh, _ := postOf(t, minhResponse)["postId"].(string)
	if got := s.feedOrder(); !reflect.DeepEqual(got, []string{minh, lan}) {
		t.Fatalf("feed before = %v, want both moments", got)
	}

	response := s.withdrawAs(lanID, lan)
	s.documentedWithdraw(response, "204")
	if response.Body.Len() != 0 {
		t.Fatalf("body = %q, want none", response.Body.String())
	}

	if got := s.feedOrder(); !reflect.DeepEqual(got, []string{minh}) {
		t.Fatalf("feed = %v, want only Minh's moment: %v", got, []string{minh})
	}
	for name, account := range map[string]string{"signed out": "", "Minh": minhID, "Lan": lanID} {
		read := s.read(account, lan)
		s.documentedRead(read, "404")
		if got := problemType(t, read); got != "post-not-found" {
			t.Errorf("%s: type = %q, want post-not-found", name, got)
		}
	}
	state := s.stateOf(lan)
	if state.state != "withdrawn" || state.visible != "" {
		t.Fatalf("state = %+v, want withdrawn with no visible_since", state)
	}
	if state.revisions != 2 || state.revision != 2 {
		t.Fatalf("revisions = %d at %d, want both kept", state.revisions, state.revision)
	}
	if got := s.count(`SELECT count(*) FROM post_likes WHERE post_id = $1`, lan); got != 3 {
		t.Fatalf("likes = %d, want 3 kept", got)
	}
	if got := s.count(`SELECT count(*) FROM post_comments WHERE post_id = $1`, lan); got != 2 {
		t.Fatalf("comments = %d, want 2 kept", got)
	}

	// A repeated withdrawal succeeds again and changes nothing.
	withdrawn := s.rowsOf(lan)
	repeat := s.withdrawAs(lanID, lan)
	s.documentedWithdraw(repeat, "204")
	if got := s.rowsOf(lan); got != withdrawn {
		t.Fatalf("a repeated withdrawal changed the rows:\n%s\nwas\n%s", got, withdrawn)
	}
}

// TestAWithdrawnMomentCannotBeEditedOrReplayed covers FEAT-012-T01.7-AC-02.
func TestAWithdrawnMomentCannotBeEditedOrReplayed(t *testing.T) {
	s := newServer(t)
	lan := s.lanMomentWithData()
	s.documentedWithdraw(s.withdrawAs(lanID, lan), "204")
	withdrawn := s.rowsOf(lan)
	posts := s.count(`SELECT count(*) FROM posts`)

	edit := s.editAs(lanID, lan, "2", updatedContent)
	s.documentedEdit(edit, "404")
	if got := problemType(t, edit); got != "post-not-found" {
		t.Fatalf("edit type = %q, want post-not-found", got)
	}

	retry := s.publishAs(lanID, keyOne, breakfast)
	s.documentedAt(retry, momentsContract, "post", "404")
	if got := problemType(t, retry); got != "post-not-found" {
		t.Fatalf("publish retry type = %q, want post-not-found", got)
	}
	if got := s.count(`SELECT count(*) FROM posts`); got != posts {
		t.Fatalf("posts = %d, want %d: the retry created one", got, posts)
	}
	if got := s.rowsOf(lan); got != withdrawn {
		t.Fatalf("the rows changed:\n%s\nwas\n%s", got, withdrawn)
	}
}

// TestRejectedWithdrawalsLeaveTheMomentVisible covers FEAT-012-T01.7-AC-03.
func TestRejectedWithdrawalsLeaveTheMomentVisible(t *testing.T) {
	s := newServer(t)
	lan := s.lanMomentWithData()
	before := s.rowsOf(lan)

	requireUntouched := func(t *testing.T) {
		t.Helper()
		if got := s.rowsOf(lan); got != before {
			t.Fatalf("the rows changed:\n%s\nwas\n%s", got, before)
		}
	}

	t.Run("another member, also when the request names Lan", func(t *testing.T) {
		for name, c := range map[string]call{
			"plain":                  {authorization: s.bearer(minhID)},
			"body naming Lan":        {authorization: s.bearer(minhID), contentType: "application/json", body: `{"authorId":"` + lanID + `"}`},
			"JSON that is not valid": {authorization: s.bearer(minhID), contentType: "application/json", body: `{"authorId":`},
		} {
			response := s.withdrawCall(lan, c)
			s.documentedWithdraw(response, "403")
			if got := problemType(t, response); got != "not-author" {
				t.Errorf("%s: type = %q, want not-author", name, got)
			}
		}
		query := s.withdrawCall(lan+"?authorId="+lanID, call{authorization: s.bearer(minhID)})
		s.documentedWithdraw(query, "403")
		if got := problemType(t, query); got != "not-author" {
			t.Errorf("query naming Lan: type = %q, want not-author", got)
		}
		requireUntouched(t)
	})

	t.Run("accounts that are not active members", func(t *testing.T) {
		// A malformed identifier shows that access is checked before the moment.
		for name, account := range map[string]string{"business": bitesID, "administrator": anID, "pending": pendingID, "suspended": suspendedID} {
			response := s.withdrawAs(account, "not-a-uuid")
			s.documentedWithdraw(response, "403")
			if got := problemType(t, response); got != "access-denied" {
				t.Errorf("%s: type = %q, want access-denied", name, got)
			}
			s.documentedWithdraw(s.withdrawAs(account, lan), "403")
		}
		requireUntouched(t)
	})

	t.Run("requests without a valid token", func(t *testing.T) {
		expired, err := s.tokens.Issue(lanID, 1, time.Now().Add(-time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		for name, authorization := range map[string]string{
			"signed out": "", "garbage": "Bearer not-a-token", "expired": "Bearer " + expired,
		} {
			response := s.withdrawCall("not-a-uuid", call{authorization: authorization})
			s.documentedWithdraw(response, "401")
			if got := problemType(t, response); got != "invalid-access-token" {
				t.Errorf("%s: type = %q, want invalid-access-token", name, got)
			}
			s.documentedWithdraw(s.withdrawCall(lan, call{authorization: authorization}), "401")
		}
		requireUntouched(t)
	})

	read := s.read("", lan)
	s.documentedRead(read, "200")
	if got := s.stateOf(lan); got.state != "published" || got.visible == "" {
		t.Fatalf("state = %+v, want Lan's moment published and visible", got)
	}
}

// TestWithdrawalsThatNameNoVisibleMomentChangeNothing covers
// FEAT-012-T01.7-AC-04.
func TestWithdrawalsThatNameNoVisibleMomentChangeNothing(t *testing.T) {
	s := newServer(t)
	lan := s.lanMomentWithData()
	untouched := s.rowsOf(lan)

	t.Run("an unknown or malformed identifier", func(t *testing.T) {
		for _, id := range []string{unknownPostID, "not-a-uuid", "5b7d9f1a3c5e4a7b9d1f2e4a6c8e0a24", lan + "0", "%20"} {
			response := s.withdrawAs(minhID, id)
			s.documentedWithdraw(response, "404")
			if got := problemType(t, response); got != "post-not-found" {
				t.Errorf("id %q: type = %q, want post-not-found", id, got)
			}
			s.documentedWithdraw(s.withdrawAs(lanID, id), "404")
		}
		if got := s.rowsOf(lan); got != untouched {
			t.Fatalf("the rows changed:\n%s\nwas\n%s", got, untouched)
		}
	})

	t.Run("a moment another member already withdrew", func(t *testing.T) {
		other := s.publishAs(lanID, keyThree, paragraphOf("Soon withdrawn"))
		s.documented(other, "201")
		otherID, _ := postOf(t, other)["postId"].(string)
		s.documentedWithdraw(s.withdrawAs(lanID, otherID), "204")
		withdrawn := s.rowsOf(otherID)

		response := s.withdrawAs(minhID, otherID)
		s.documentedWithdraw(response, "404")
		if got := problemType(t, response); got != "post-not-found" {
			t.Fatalf("type = %q, want post-not-found", got)
		}
		if got := s.rowsOf(otherID); got != withdrawn {
			t.Fatalf("the rows changed:\n%s\nwas\n%s", got, withdrawn)
		}
	})

	// Lan is suspended last: reactivation ends her earlier sessions.
	t.Run("another member's withdrawal after the author is suspended", func(t *testing.T) {
		s.suspend(lanID)
		response := s.withdrawAs(minhID, lan)
		s.documentedWithdraw(response, "404")
		if got := problemType(t, response); got != "post-not-found" {
			t.Fatalf("type = %q, want post-not-found", got)
		}
		if got := s.rowsOf(lan); got != untouched {
			t.Fatalf("the rows changed:\n%s\nwas\n%s", got, untouched)
		}
	})
}

// Concurrent withdrawals by one author all succeed, and the moment is withdrawn
// once: the loser of the update finds it withdrawn by the same author.
func TestConcurrentWithdrawalsByTheAuthorAllSucceed(t *testing.T) {
	s := newServer(t)
	lan := s.lanMomentWithData()

	const attempts = 8
	var wg sync.WaitGroup
	codes := make([]int, attempts)
	for i := range attempts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = s.withdrawAs(lanID, lan).Code
		}()
	}
	wg.Wait()
	for i, code := range codes {
		if code != http.StatusNoContent {
			t.Errorf("attempt %d: status = %d, want 204", i, code)
		}
	}
	if got := s.stateOf(lan); got.state != "withdrawn" || got.visible != "" || got.revisions != 2 {
		t.Fatalf("state = %+v, want withdrawn once with both revisions", got)
	}
}

// The adapter keeps its own contract, whatever the operation above it checks:
// the write is scoped to the member it is given and applies only to a visible
// moment, so a withdrawn moment is not written again.
func TestTheAdapterWithdrawsOnlyTheMembersVisibleMomentOnce(t *testing.T) {
	s := newServer(t)
	lan := s.lanMomentWithData()
	store := postgres.Publishing{Pool: s.pool}
	before := s.rowsOf(lan)

	applied, err := store.WithdrawMoment(t.Context(), lan, minhID)
	if err != nil || applied {
		t.Fatalf("another member's write = %v, %v; want applied false", applied, err)
	}
	if got := s.rowsOf(lan); got != before {
		t.Fatalf("another member's write changed the rows:\n%s\nwas\n%s", got, before)
	}
	if withdrawn, err := store.HasWithdrawnMoment(t.Context(), lan, lanID); err != nil || withdrawn {
		t.Fatalf("withdrawn before = %v, %v; want false", withdrawn, err)
	}

	applied, err = store.WithdrawMoment(t.Context(), lan, lanID)
	if err != nil || !applied {
		t.Fatalf("the author's write = %v, %v; want applied", applied, err)
	}
	withdrawn := s.rowsOf(lan)
	if withdrawn == before {
		t.Fatal("the author's write changed nothing")
	}
	var writes int
	if err := s.db.QueryRowContext(t.Context(), `SELECT xmin::text::int FROM posts WHERE id = $1`, lan).Scan(&writes); err != nil {
		t.Fatal(err)
	}

	applied, err = store.WithdrawMoment(t.Context(), lan, lanID)
	if err != nil || applied {
		t.Fatalf("a second write = %v, %v; want applied false", applied, err)
	}
	var again int
	if err := s.db.QueryRowContext(t.Context(), `SELECT xmin::text::int FROM posts WHERE id = $1`, lan).Scan(&again); err != nil {
		t.Fatal(err)
	}
	if again != writes || s.rowsOf(lan) != withdrawn {
		t.Fatal("a second write touched the withdrawn row")
	}

	// The withdrawn check is scoped to the member it is given.
	for member, want := range map[string]bool{lanID: true, minhID: false} {
		if got, err := store.HasWithdrawnMoment(t.Context(), lan, member); err != nil || got != want {
			t.Fatalf("withdrawn for %s = %v, %v; want %v", member, got, err, want)
		}
	}
	if got, err := store.HasWithdrawnMoment(t.Context(), "not-a-uuid", lanID); err != nil || got {
		t.Fatalf("withdrawn for a malformed identifier = %v, %v; want false", got, err)
	}
}

// A member suspended after sign-in cannot withdraw: the write takes the
// member's account row and confirms it is still an active member.
func TestTheAdapterRefusesAWithdrawalByASuspendedMember(t *testing.T) {
	s := newServer(t)
	lan := s.lanMomentWithData()
	s.suspend(lanID)
	before := s.rowsOf(lan)

	applied, err := postgres.Publishing{Pool: s.pool}.WithdrawMoment(t.Context(), lan, lanID)
	if !errors.Is(err, publishing.ErrAccessDenied) || applied {
		t.Fatalf("write = %v, %v; want ErrAccessDenied", applied, err)
	}
	if got := s.rowsOf(lan); got != before {
		t.Fatalf("the rows changed:\n%s\nwas\n%s", got, before)
	}
}
