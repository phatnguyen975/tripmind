//go:build integration

package publishingintegration

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const (
	postContract = "paths/publishing/post.yaml"
	// pho is a business account that likes and comments on nothing.
	phoID = "00000000-0000-0000-0000-0000000000a7"

	editedContent = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Edited: bánh mì, then cà phê sữa đá"}]}]}`
)

// statusMail is the post-commit email port of FEAT-010 account administration.
// It records nothing: delivery is not under test here.
type statusMail struct{}

func (statusMail) SendAccountSuspended(context.Context, string, string, string) error { return nil }
func (statusMail) SendAccountReactivated(context.Context, string, string, *string) error {
	return nil
}

// suspend suspends the account as An through the merged FEAT-010 operation.
func (s *server) suspend(account string) {
	s.t.Helper()
	store := postgres.NewManagedAccountStore(s.pool)
	_, err := accounts.NewManagedAccountSuspendService(store, statusMail{}).Suspend(s.t.Context(), accounts.SuspendManagedAccountInput{
		AccountID: uuid.MustParse(account), AdminID: uuid.MustParse(anID), Reason: "Reported for abuse",
	})
	if err != nil {
		s.t.Fatalf("suspend %s: %v", account, err)
	}
}

// reactivate reactivates the account as An through the merged FEAT-010 operation.
func (s *server) reactivate(account string) {
	s.t.Helper()
	store := postgres.NewManagedAccountStore(s.pool)
	reason := "Appeal accepted"
	_, err := accounts.NewManagedAccountReactivateService(store, statusMail{}).Reactivate(s.t.Context(), accounts.ReactivateManagedAccountInput{
		AccountID: uuid.MustParse(account), AdminID: uuid.MustParse(anID), Reason: &reason,
	})
	if err != nil {
		s.t.Fatalf("reactivate %s: %v", account, err)
	}
}

// readAs reads the post with the Authorization header value, or signed out
// when it is empty.
func (s *server) readAs(authorization, id string) *httptest.ResponseRecorder {
	s.t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/posts/"+id, nil)
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	response := httptest.NewRecorder()
	s.handler.ServeHTTP(response, request)
	return response
}

func (s *server) read(account, id string) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.readAs(s.bearer(account), id)
}

// documentedRead checks a response of GET /posts/{postId} against the contract.
func (s *server) documentedRead(response *httptest.ResponseRecorder, status string) {
	s.t.Helper()
	s.documentedAt(response, postContract, "get", status)
}

// lanMoment publishes Lan's moment through the API and returns its identifier.
func (s *server) lanMoment(document string) string {
	s.t.Helper()
	response := s.publishAs(lanID, keyOne, document)
	s.documented(response, "201")
	id, _ := postOf(s.t, response)["postId"].(string)
	if id == "" {
		s.t.Fatalf("no postId in %s", response.Body.String())
	}
	return id
}

// seedLikes records likes directly; their writes belong to FEAT-012-T02.
func (s *server) seedLikes(post string, accountIDs ...string) {
	s.t.Helper()
	for _, account := range accountIDs {
		s.exec(`INSERT INTO post_likes (post_id, account_id) VALUES ($1, $2)`, post, account)
	}
}

var commentSeq int

// seedComment records a visible comment directly.
func (s *server) seedComment(post, author, body string) {
	s.t.Helper()
	commentSeq++
	key := fmt.Sprintf("seeded-comment-key-%04d", commentSeq)
	s.exec(`INSERT INTO post_comments (id, post_id, author_id, body, created_at, create_key, create_digest)
		VALUES (gen_random_uuid(), $1, $2, $3::text, now(), $4::text, sha256(convert_to($4::text, 'UTF8')))`, post, author, body, key)
}

// seedTombstone records a deleted comment directly: no text, a deletion time.
func (s *server) seedTombstone(post, author string) {
	s.t.Helper()
	commentSeq++
	key := fmt.Sprintf("seeded-comment-key-%04d", commentSeq)
	s.exec(`INSERT INTO post_comments (id, post_id, author_id, body, created_at, deleted_at, create_key, create_digest)
		VALUES (gen_random_uuid(), $1, $2, NULL, now(), now(), $3::text, sha256(convert_to($3::text, 'UTF8')))`, post, author, key)
}

// seedRevisionTwo records an edit at 11:30 Ho Chi Minh City time directly; the
// edit operation belongs to FEAT-012-T01.6.
func (s *server) seedRevisionTwo(post, document string) {
	s.t.Helper()
	mustExecTx(s.t, s.t.Context(), s.db,
		fmt.Sprintf(`INSERT INTO post_revisions (post_id, revision_no, content, submitted_at) VALUES ('%s', 2, '%s'::jsonb, '2026-12-09 04:30:00+00')`, post, document),
		fmt.Sprintf(`UPDATE posts SET current_revision_no = 2 WHERE id = '%s'`, post))
}

// withdraw withdraws the moment directly; the operation belongs to
// FEAT-012-T01.7.
func (s *server) withdraw(post string) {
	s.t.Helper()
	s.exec(`UPDATE posts SET state = 'withdrawn', visible_since = NULL WHERE id = $1`, post)
}

// addPho adds a business account that has reacted to nothing.
func (s *server) addPho() {
	s.t.Helper()
	seedAccount(s.t, s.t.Context(), s.db, phoID, "pho@example.test", "Pho Corner", "business", "active")
}

func viewerOf(t *testing.T, response *httptest.ResponseRecorder) any {
	t.Helper()
	return postOf(t, response)["viewer"]
}

// TestSignedOutReaderSeesThePostWithCounts covers FEAT-012-T01.4-AC-01.
func TestSignedOutReaderSeesThePostWithCounts(t *testing.T) {
	s := newServer(t)
	id := s.lanMoment(richMoment)
	s.seedLikes(id, minhID, bitesID, anID)
	s.seedComment(id, minhID, "Looks delicious")
	s.seedComment(id, bitesID, "Come visit us")
	s.seedTombstone(id, minhID)

	response := s.readAs("", id)
	s.documentedRead(response, "200")
	want := map[string]any{
		"postId": id, "kind": "moment", "revision": float64(1),
		"author":      map[string]any{"displayName": "Lan", "avatarUrl": nil},
		"content":     jsonOf(t, richMoment),
		"publishedAt": "2026-12-09T02:00:00Z", "editedAt": nil,
		"likeCount": float64(3), "commentCount": float64(2), "viewer": nil,
	}
	if got := postOf(t, response); !reflect.DeepEqual(got, want) {
		t.Fatalf("body = %v\nwant   %v", got, want)
	}

	// A revision 2 changes the revision, the content and editedAt, not the
	// publication time or the counts.
	s.seedRevisionTwo(id, editedContent)
	response = s.readAs("", id)
	s.documentedRead(response, "200")
	want["revision"], want["editedAt"], want["content"] = float64(2), "2026-12-09T04:30:00Z", jsonOf(t, editedContent)
	if got := postOf(t, response); !reflect.DeepEqual(got, want) {
		t.Fatalf("after an edit, body = %v\nwant   %v", got, want)
	}
}

// TestAuthorAvatarIsReturnedWhenSet shows the author's avatar in the read.
func TestAuthorAvatarIsReturnedWhenSet(t *testing.T) {
	s := newServer(t)
	response := s.publishAs(minhID, keyOne, breakfast)
	s.documented(response, "201")
	id, _ := postOf(t, response)["postId"].(string)
	read := s.readAs("", id)
	s.documentedRead(read, "200")
	if got := postOf(t, read)["author"]; !reflect.DeepEqual(got, map[string]any{"displayName": "Minh", "avatarUrl": minhAvatar}) {
		t.Fatalf("author = %v", got)
	}
}

// TestViewerStateComesOnlyFromAnActiveSession covers FEAT-012-T01.4-AC-02.
func TestViewerStateComesOnlyFromAnActiveSession(t *testing.T) {
	s := newServer(t)
	s.addPho()
	id := s.lanMoment(richMoment)
	s.seedLikes(id, minhID, bitesID, anID)

	for name, test := range map[string]struct {
		account string
		want    map[string]any
	}{
		"Minh liked it":            {minhID, map[string]any{"likedByMe": true, "canEdit": false, "canWithdraw": false}},
		"Lan wrote it":             {lanID, map[string]any{"likedByMe": false, "canEdit": true, "canWithdraw": true}},
		"a business that liked it": {bitesID, map[string]any{"likedByMe": true, "canEdit": false, "canWithdraw": false}},
		"a business that did not":  {phoID, map[string]any{"likedByMe": false, "canEdit": false, "canWithdraw": false}},
		"an administrator":         {anID, map[string]any{"likedByMe": true, "canEdit": false, "canWithdraw": false}},
	} {
		t.Run(name, func(t *testing.T) {
			response := s.read(test.account, id)
			s.documentedRead(response, "200")
			if got := viewerOf(t, response); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("viewer = %v, want %v", got, test.want)
			}
		})
	}

	// Every other token is a signed-out read: 200 with a null viewer, never 401
	// or 403, and no authentication challenge.
	expired, err := s.tokens.Issue(minhID, 1, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	minhBefore := s.bearer(minhID)
	s.suspend(minhID)
	// A token issued after the suspension names the new session generation, so
	// it is the account's status, not a stale generation, that refuses it.
	var version int64
	if err := s.db.QueryRowContext(t.Context(), `SELECT auth_version FROM accounts WHERE id = $1`, minhID).Scan(&version); err != nil {
		t.Fatal(err)
	}
	minhAfter, err := s.tokens.Issue(minhID, version, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	signedOut := map[string]string{
		"no token":                             "",
		"garbage token":                        "Bearer not-a-token",
		"expired token":                        "Bearer " + expired,
		"pending account":                      s.bearer(pendingID),
		"Minh's token from before suspension":  minhBefore,
		"Minh's token issued after suspension": "Bearer " + minhAfter,
	}
	for name, authorization := range signedOut {
		t.Run(name, func(t *testing.T) {
			response := s.readAs(authorization, id)
			s.documentedRead(response, "200")
			if got := viewerOf(t, response); got != nil {
				t.Fatalf("viewer = %v, want null", got)
			}
			if got := response.Header().Get("WWW-Authenticate"); got != "" {
				t.Fatalf("WWW-Authenticate = %q, want none", got)
			}
		})
	}
}

// TestUnavailablePostsAreNotFoundForEveryone covers FEAT-012-T01.4-AC-03.
func TestUnavailablePostsAreNotFoundForEveryone(t *testing.T) {
	s := newServer(t)
	id := s.lanMoment(richMoment)
	s.withdraw(id)

	missing := "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"
	var bodies []string
	for name, target := range map[string]string{
		"an unknown identifier":  missing,
		"a malformed identifier": "not-a-uuid",
		"a withdrawn moment":     id,
	} {
		for reader, authorization := range map[string]string{"signed out": "", "Lan": s.bearer(lanID)} {
			response := s.readAs(authorization, target)
			s.documentedRead(response, "404")
			if got := problemType(t, response); got != "post-not-found" {
				t.Fatalf("%s as %s: type = %q, want post-not-found", name, reader, got)
			}
			bodies = append(bodies, response.Body.String())
		}
	}
	for _, body := range bodies {
		if body != bodies[0] {
			t.Fatalf("a 404 differs between readers or causes:\n%s\n%s", bodies[0], body)
		}
	}
}

// TestSuspendedAuthorHidesThePostUntilReactivation covers FEAT-012-T01.4-AC-04.
func TestSuspendedAuthorHidesThePostUntilReactivation(t *testing.T) {
	s := newServer(t)
	id := s.lanMoment(richMoment)
	s.seedLikes(id, minhID, bitesID)
	s.seedComment(id, minhID, "Looks delicious")
	lanSession := s.bearer(lanID)

	response := s.readAs("", id)
	s.documentedRead(response, "200")

	s.suspend(lanID)
	for name, authorization := range map[string]string{
		"signed out":              "",
		"Lan's prior session":     lanSession,
		"Lan with a fresh token":  s.bearer(lanID),
		"Minh":                    s.bearer(minhID),
		"the administrator":       s.bearer(anID),
		"a pending account token": s.bearer(pendingID),
	} {
		response := s.readAs(authorization, id)
		s.documentedRead(response, "404")
		if got := problemType(t, response); got != "post-not-found" {
			t.Fatalf("%s: type = %q, want post-not-found", name, got)
		}
	}
	for table, want := range map[string]int{"posts": 1, "post_likes": 2, "post_comments": 1} {
		if got := s.count(`SELECT count(*) FROM ` + table); got != want {
			t.Fatalf("suspension left %d %s rows, want %d", got, table, want)
		}
	}

	s.reactivate(lanID)
	response = s.readAs("", id)
	s.documentedRead(response, "200")
	body := postOf(t, response)
	if body["likeCount"] != float64(2) || body["commentCount"] != float64(1) {
		t.Fatalf("after reactivation, counts = %v likes, %v comments; want 2 and 1", body["likeCount"], body["commentCount"])
	}
}

// TestSuspendedWritersLeaveTheCountsUntilReactivation covers
// FEAT-012-T01.4-AC-05.
func TestSuspendedWritersLeaveTheCountsUntilReactivation(t *testing.T) {
	s := newServer(t)
	id := s.lanMoment(richMoment)
	s.seedLikes(id, minhID, bitesID)
	s.seedComment(id, minhID, "Looks delicious")
	s.seedComment(id, bitesID, "Come visit us")

	counts := func(want int) {
		t.Helper()
		response := s.readAs("", id)
		s.documentedRead(response, "200")
		body := postOf(t, response)
		if body["likeCount"] != float64(want) || body["commentCount"] != float64(want) {
			t.Fatalf("counts = %v likes, %v comments; want %d of each", body["likeCount"], body["commentCount"], want)
		}
	}
	counts(2)

	s.suspend(minhID)
	counts(1)
	for table, want := range map[string]int{"post_likes": 2, "post_comments": 2} {
		if got := s.count(`SELECT count(*) FROM ` + table); got != want {
			t.Fatalf("suspension left %d %s rows, want %d: nothing is deleted", got, table, want)
		}
	}

	s.reactivate(minhID)
	counts(2)
}

// TestReadResponsesAreUncachedAndLogsAreClean covers FEAT-012-T01.4-AC-06. The
// documented checks assert Cache-Control and the schema of every response.
func TestReadResponsesAreUncachedAndLogsAreClean(t *testing.T) {
	s := newServer(t)
	id := s.lanMoment(richMoment)
	s.seedLikes(id, minhID)
	s.seedComment(id, minhID, "Looks delicious")
	token := s.bearer(lanID)

	s.documentedRead(s.readAs(token, id), "200")
	s.documentedRead(s.readAs("", id), "200")
	s.documentedRead(s.readAs(token, "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"), "404")
	s.documentedRead(s.readAs("", "not-a-uuid"), "404")

	logs := s.logs.String()
	if !strings.Contains(logs, "GET") {
		t.Fatalf("the access log recorded nothing: %q", logs)
	}
	for name, secret := range map[string]string{
		"display name": "Lan", "other display name": "Minh", "email": "lan@example.test",
		"access token": strings.TrimPrefix(token, "Bearer "), "moment text": "Breakfast walk", "comment text": "delicious",
	} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs hold the %s %q:\n%s", name, secret, logs)
		}
	}
}
