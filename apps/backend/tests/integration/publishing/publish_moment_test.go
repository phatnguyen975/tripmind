//go:build integration

package publishingintegration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	keyOne   = "7f3c9a2e-5b1d-4e8f-a6c4-2d9b0e7f1a35"
	keyTwo   = "9b2e4c6a-1d3f-4a5b-8c7d-0e1f2a3b4c5d"
	keyThree = "c1d2e3f4-a5b6-4c7d-8e9f-0a1b2c3d4e5f"
)

func paragraphOf(text string) string {
	encoded, _ := json.Marshal(text)
	return `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":` + string(encoded) + `}]}]}`
}

const breakfast = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Bánh mì at dawn in District 1"}]}]}`

// richMoment has a heading, a bold phrase, a bulleted list and a link.
const richMoment = `{"type":"doc","content":[
	{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Breakfast walk"}]},
	{"type":"paragraph","content":[{"type":"text","text":"Best "},{"type":"text","marks":[{"type":"bold"}],"text":"bánh mì"},{"type":"text","text":" in town"}]},
	{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[
		{"type":"text","marks":[{"type":"link","attrs":{"href":"https://example.com/food","target":"_blank","rel":"noopener noreferrer nofollow","class":null}}],"text":"Stall map"}]}]}]}
]}`

func jsonOf(t *testing.T, text string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

// TestLanPublishesAMoment covers FEAT-012-T01.3-AC-01.
func TestLanPublishesAMoment(t *testing.T) {
	s := newServer(t)
	response := s.publishAs(lanID, keyOne, breakfast)
	s.documented(response, "201")

	body := postOf(t, response)
	postID, _ := body["postId"].(string)
	if postID == "" {
		t.Fatalf("no postId in %v", body)
	}
	want := map[string]any{
		"postId": postID, "kind": "moment", "revision": float64(1),
		"author":      map[string]any{"displayName": "Lan", "avatarUrl": nil},
		"content":     jsonOf(t, breakfast),
		"publishedAt": "2026-12-09T02:00:00Z", "editedAt": nil, "likeCount": float64(0), "commentCount": float64(0),
		"viewer": map[string]any{"likedByMe": false, "canEdit": true, "canWithdraw": true},
	}
	if !reflect.DeepEqual(body, want) {
		t.Fatalf("body = %v\nwant   %v", body, want)
	}
	if got := response.Header().Get("Location"); got != "/posts/"+postID {
		t.Fatalf("Location = %q, want /posts/%s", got, postID)
	}

	if got := s.count(`SELECT count(*) FROM posts WHERE author_id = $1 AND kind = 'moment' AND state = 'published'
		AND visible_since = '2026-12-09T02:00:00Z' AND created_at = '2026-12-09T02:00:00Z' AND current_revision_no = 1`, lanID); got != 1 {
		t.Fatalf("Lan's published moments = %d, want 1", got)
	}
	if got := s.count(`SELECT count(*) FROM post_revisions WHERE post_id = $1 AND revision_no = 1 AND submitted_at = '2026-12-09T02:00:00Z'`, postID); got != 1 {
		t.Fatalf("revision 1 rows = %d, want 1", got)
	}
	if got := s.count(`SELECT count(*) FROM posts`); got != 1 {
		t.Fatalf("posts = %d, want 1", got)
	}
}

func TestPublishedContentComesBackAsSubmitted(t *testing.T) {
	s := newServer(t)
	response := s.publishAs(lanID, keyOne, richMoment)
	s.documented(response, "201")
	if got := postOf(t, response)["content"]; !reflect.DeepEqual(got, jsonOf(t, richMoment)) {
		t.Fatalf("content = %v, want what was submitted", got)
	}
	var stored string
	if err := s.db.QueryRowContext(t.Context(), `SELECT content::text FROM post_revisions`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	var storedValue any
	if err := json.Unmarshal([]byte(stored), &storedValue); err != nil || !reflect.DeepEqual(storedValue, jsonOf(t, richMoment)) {
		t.Fatalf("stored content = %s (%v), want what was submitted", stored, err)
	}
}

func TestAuthorShowsTheAvatarWhenOneIsSet(t *testing.T) {
	s := newServer(t)
	response := s.publishAs(minhID, keyOne, breakfast)
	s.documented(response, "201")
	author, _ := postOf(t, response)["author"].(map[string]any)
	if author["displayName"] != "Minh" || author["avatarUrl"] != minhAvatar {
		t.Fatalf("author = %v, want Minh with his avatar", author)
	}
}

// TestMomentLengthBoundsAndRejectedContent covers FEAT-012-T01.3-AC-02.
func TestMomentLengthBoundsAndRejectedContent(t *testing.T) {
	s := newServer(t)
	for i, text := range []string{"a", strings.Repeat("a", 5000)} {
		s.documented(s.publishAs(lanID, fmt.Sprintf("accepted-length-key-%02d", i), paragraphOf(text)), "201")
	}
	if got := s.count(`SELECT count(*) FROM posts`); got != 2 {
		t.Fatalf("posts after the bounds = %d, want 2", got)
	}

	for name, test := range map[string]struct {
		document string
		pointer  string
		code     string
	}{
		"empty text":       {`{"type":"doc","content":[{"type":"paragraph"}]}`, "/content", "required"},
		"whitespace only":  {paragraphOf("   "), "/content", "required"},
		"5001 code points": {paragraphOf(strings.Repeat("a", 5001)), "/content", "tooLong"},
		"image node":       {`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"a"}]},{"type":"image"}]}`, "/content/content/1", "invalid"},
		"javascript link":  {`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"a","marks":[{"type":"link","attrs":{"href":"javascript:alert(1)"}}]}]}]}`, "/content/content/0/content/0/marks/0/attrs/href", "invalid"},
	} {
		t.Run(name, func(t *testing.T) {
			before := s.count(`SELECT count(*) FROM posts`)
			response := s.publishAs(lanID, keyThree, test.document)
			s.documented(response, "422")
			var problem struct {
				Errors []struct{ Pointer, Code string }
			}
			if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
				t.Fatal(err)
			}
			if len(problem.Errors) != 1 || problem.Errors[0].Pointer != test.pointer || problem.Errors[0].Code != test.code {
				t.Fatalf("errors = %+v, want %s %s", problem.Errors, test.pointer, test.code)
			}
			if got := s.count(`SELECT count(*) FROM posts`); got != before {
				t.Fatalf("a rejected request created a post")
			}
		})
	}

	t.Run("unknown body property", func(t *testing.T) {
		response := s.publish(call{authorization: s.bearer(lanID), contentType: "application/json", key: keyThree,
			body: `{"authorId":"` + minhID + `","content":` + breakfast + `}`})
		s.documented(response, "422")
	})

	t.Run("unreadable requests", func(t *testing.T) {
		valid := `{"content":` + breakfast + `}`
		for name, test := range map[string]struct {
			c       call
			status  string
			problem string
		}{
			"missing key":           {call{authorization: s.bearer(lanID), contentType: "application/json", body: valid}, "400", "invalid-idempotency-key"},
			"malformed key":         {call{authorization: s.bearer(lanID), contentType: "application/json", key: "short", body: valid}, "400", "invalid-idempotency-key"},
			"body that is not JSON": {call{authorization: s.bearer(lanID), contentType: "application/json", key: keyThree, body: `{"content":`}, "400", "invalid-json"},
			"non-JSON media type":   {call{authorization: s.bearer(lanID), contentType: "text/plain", key: keyThree, body: valid}, "415", "unsupported-media-type"},
		} {
			response := s.publish(test.c)
			s.documented(response, test.status)
			if got := problemType(t, response); got != test.problem {
				t.Errorf("%s: type = %q, want %s", name, got, test.problem)
			}
		}
	})

	if got := s.count(`SELECT count(*) FROM posts`); got != 2 {
		t.Fatalf("posts after every rejection = %d, want still 2", got)
	}
	// None of the rejected requests bound the key.
	s.documented(s.publishAs(lanID, keyThree, breakfast), "201")
}

// TestAccessIsCheckedBeforeBodyAndKey covers FEAT-012-T01.3-AC-03.
func TestAccessIsCheckedBeforeBodyAndKey(t *testing.T) {
	s := newServer(t)
	broken := func(authorization string) call {
		return call{authorization: authorization, contentType: "text/plain", body: `{`}
	}

	t.Run("401", func(t *testing.T) {
		expired, err := s.tokens.Issue(lanID, 1, time.Now().Add(-time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		for name, authorization := range map[string]string{
			"signed out": "", "invalid token": "Bearer not-a-token", "expired token": "Bearer " + expired,
		} {
			response := s.publish(broken(authorization))
			s.documented(response, "401")
			if got := response.Header().Get("WWW-Authenticate"); got != "Bearer" {
				t.Errorf("%s: WWW-Authenticate = %q", name, got)
			}
			if got := problemType(t, response); got != "invalid-access-token" {
				t.Errorf("%s: type = %q", name, got)
			}
		}
	})

	t.Run("403", func(t *testing.T) {
		signedInBeforeSuspension := s.bearer(minhID)
		s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, minhID)
		for name, authorization := range map[string]string{
			"pending":                 s.bearer(pendingID),
			"suspended":               s.bearer(suspendedID),
			"suspended after sign-in": signedInBeforeSuspension,
			"business":                s.bearer(bitesID),
			"administrator":           s.bearer(anID),
		} {
			response := s.publish(broken(authorization))
			s.documented(response, "403")
			if got := problemType(t, response); got != "access-denied" {
				t.Errorf("%s: type = %q", name, got)
			}
		}
	})

	if got := s.count(`SELECT count(*) FROM posts`); got != 0 {
		t.Fatalf("a refused request created %d posts", got)
	}
}

func TestTheAuthorIsAlwaysTheSessionAccount(t *testing.T) {
	s := newServer(t)
	s.documented(s.publish(call{authorization: s.bearer(lanID), contentType: "application/json", key: keyOne,
		body: `{"authorId":"` + minhID + `","content":` + breakfast + `}`}), "422")
	s.documented(s.publishAs(lanID, keyOne, breakfast), "201")
	if got := s.count(`SELECT count(*) FROM posts WHERE author_id = $1`, lanID); got != 1 {
		t.Fatalf("Lan's moments = %d, want 1", got)
	}
	if got := s.count(`SELECT count(*) FROM posts WHERE author_id <> $1`, lanID); got != 0 {
		t.Fatalf("another account authored %d moments", got)
	}
}

// TestRetriesReplayAndKeysAreScopedToTheAuthor covers FEAT-012-T01.3-AC-04.
func TestRetriesReplayAndKeysAreScopedToTheAuthor(t *testing.T) {
	s := newServer(t)
	first := s.publishAs(lanID, keyOne, breakfast)
	s.documented(first, "201")
	postID := postOf(t, first)["postId"]

	t.Run("same key and same content replays", func(t *testing.T) {
		retry := s.publishAs(lanID, keyOne, breakfast)
		s.documented(retry, "200")
		if got := postOf(t, retry); got["postId"] != postID || got["revision"] != float64(1) {
			t.Fatalf("replay = %v, want post %v at revision 1", got, postID)
		}
		if retry.Header().Get("Location") != "" {
			t.Error("a replay sets no Location")
		}
	})

	t.Run("content with keys in another order is the same content", func(t *testing.T) {
		reordered := `{"content":[{"content":[{"text":"Bánh mì at dawn in District 1","type":"text"}],"type":"paragraph"}],"type":"doc"}`
		retry := s.publishAs(lanID, keyOne, reordered)
		s.documented(retry, "200")
		if postOf(t, retry)["postId"] != postID {
			t.Fatal("a reordered retry returned another post")
		}
	})

	t.Run("same key with different content conflicts", func(t *testing.T) {
		response := s.publishAs(lanID, keyOne, paragraphOf("Bún bò Huế"))
		s.documented(response, "409")
		if got := problemType(t, response); got != "idempotency-key-reused" {
			t.Fatalf("type = %q", got)
		}
		// The key wins over the content check: invalid content is a conflict too.
		s.documented(s.publishAs(lanID, keyOne, `{"type":"doc","content":[{"type":"image"}]}`), "409")
	})

	t.Run("a bound key conflicts before the body's shape is judged", func(t *testing.T) {
		for name, body := range map[string]string{
			"missing content":  `{}`,
			"null content":     `{"content":null}`,
			"unknown property": `{"authorId":"` + minhID + `","content":` + breakfast + `}`,
		} {
			response := s.publish(call{authorization: s.bearer(lanID), contentType: "application/json", key: keyOne, body: body})
			s.documented(response, "409")
			if got := problemType(t, response); got != "idempotency-key-reused" {
				t.Errorf("%s: type = %q", name, got)
			}
		}
	})

	t.Run("another member may use the same key", func(t *testing.T) {
		response := s.publishAs(minhID, keyOne, breakfast)
		s.documented(response, "201")
		if postOf(t, response)["postId"] == postID {
			t.Fatal("Minh's moment is Lan's")
		}
	})

	if got := s.count(`SELECT count(*) FROM posts WHERE author_id = $1`, lanID); got != 1 {
		t.Fatalf("Lan's moments = %d, want 1", got)
	}

	t.Run("a key first sent with invalid content publishes the valid content later", func(t *testing.T) {
		s.documented(s.publishAs(lanID, keyTwo, paragraphOf("   ")), "422")
		s.documented(s.publishAs(lanID, keyTwo, breakfast), "201")
	})

	t.Run("a replay of a moment that is no longer visible is not found", func(t *testing.T) {
		s.exec(`UPDATE posts SET state = 'withdrawn', visible_since = NULL WHERE id = $1`, postID)
		response := s.publishAs(lanID, keyOne, breakfast)
		s.documented(response, "404")
		if got := problemType(t, response); got != "post-not-found" {
			t.Fatalf("type = %q", got)
		}
		if got := s.count(`SELECT count(*) FROM posts WHERE author_id = $1`, lanID); got != 2 {
			t.Fatalf("a replay of a withdrawn moment created a post: Lan has %d", got)
		}
	})
}

func TestAReplayShowsTheMomentAsItIsNow(t *testing.T) {
	s := newServer(t)
	first := s.publishAs(lanID, keyOne, breakfast)
	s.documented(first, "201")
	postID := postOf(t, first)["postId"]
	// Seeded reactions and a later edit, which FEAT-012-T02 and T01.6 write.
	s.exec(`INSERT INTO post_likes (post_id, account_id) VALUES ($1, $2), ($1, $3)`, postID, minhID, bitesID)
	s.exec(`INSERT INTO post_comments (id, post_id, author_id, body, created_at, create_key, create_digest)
		VALUES (gen_random_uuid(), $1, $2, 'Looks great', now(), 'comment-key-000001', sha256('c'::bytea))`, postID, minhID)
	s.exec(`INSERT INTO post_revisions (post_id, revision_no, content, submitted_at)
		VALUES ($1, 2, $2::jsonb, '2026-12-09T04:00:00Z')`, postID, paragraphOf("Edited"))
	s.exec(`UPDATE posts SET current_revision_no = 2 WHERE id = $1`, postID)

	retry := s.publishAs(lanID, keyOne, breakfast)
	s.documented(retry, "200")
	got := postOf(t, retry)
	if got["revision"] != float64(2) || got["editedAt"] != "2026-12-09T04:00:00Z" || got["publishedAt"] != "2026-12-09T02:00:00Z" ||
		got["likeCount"] != float64(2) || got["commentCount"] != float64(1) || !reflect.DeepEqual(got["content"], jsonOf(t, paragraphOf("Edited"))) {
		t.Fatalf("replay = %v, want revision 2 with its edit time, 2 likes, 1 comment and the current content", got)
	}
}

// TestTenConcurrentIdenticalPublishesYieldOneMoment covers
// FEAT-012-T01.3-AC-05.
func TestTenConcurrentIdenticalPublishesYieldOneMoment(t *testing.T) {
	s := newServer(t)
	const requests = 10
	responses := make([]string, requests)
	statuses := make([]int, requests)
	var ready, done sync.WaitGroup
	start := make(chan struct{})
	ready.Add(requests)
	done.Add(requests)
	for i := range requests {
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			response := s.publishAs(lanID, keyOne, breakfast)
			statuses[i], responses[i] = response.Code, response.Body.String()
		}()
	}
	ready.Wait()
	close(start)
	done.Wait()

	created, replayed := 0, 0
	ids := map[any]bool{}
	for i, status := range statuses {
		switch status {
		case http.StatusCreated:
			created++
		case http.StatusOK:
			replayed++
		default:
			t.Errorf("request %d: status = %d: %s", i, status, responses[i])
			continue
		}
		var body map[string]any
		if err := json.Unmarshal([]byte(responses[i]), &body); err != nil {
			t.Fatal(err)
		}
		ids[body["postId"]] = true
	}
	if created != 1 || replayed != requests-1 {
		t.Fatalf("created %d and replayed %d, want 1 and %d", created, replayed, requests-1)
	}
	if len(ids) != 1 {
		t.Fatalf("responses name %d distinct posts, want 1: %v", len(ids), ids)
	}
	if got := s.count(`SELECT count(*) FROM posts`); got != 1 {
		t.Fatalf("posts = %d, want 1", got)
	}
	if got := s.count(`SELECT count(*) FROM post_revisions`); got != 1 {
		t.Fatalf("revisions = %d, want 1", got)
	}
}

// TestPublishResponsesAreNotStoredAndLogsHoldNoContent covers
// FEAT-012-T01.3-AC-06.
func TestPublishResponsesAreNotStoredAndLogsHoldNoContent(t *testing.T) {
	s := newServer(t)
	token := s.bearer(lanID)
	s.documented(s.publishAs(lanID, keyOne, breakfast), "201")
	s.documented(s.publishAs(lanID, keyOne, breakfast), "200")
	s.documented(s.publishAs(lanID, keyOne, paragraphOf("Different")), "409")
	s.documented(s.publish(call{authorization: token, contentType: "application/json", key: keyTwo, body: `{`}), "400")
	s.documented(s.publish(call{authorization: token, contentType: "text/plain", key: keyTwo, body: `{}`}), "415")
	s.documented(s.publishAs(lanID, keyTwo, paragraphOf(" ")), "422")
	s.documented(s.publish(call{contentType: "application/json", key: keyTwo, body: `{}`}), "401")
	s.documented(s.publishAs(bitesID, keyTwo, breakfast), "403")

	logs := s.logs.String()
	if !strings.Contains(logs, "POST") {
		t.Fatalf("the access log recorded nothing: %q", logs)
	}
	for name, secret := range map[string]string{
		"display name": "Lan", "email": "lan@example.test", "access token": strings.TrimPrefix(token, "Bearer "),
		"moment text": "Bánh mì", "other moment text": "Different",
	} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs hold the %s %q:\n%s", name, secret, logs)
		}
	}
}

// PostgreSQL cannot store an unpaired surrogate escape in jsonb, and a Go
// decoder would turn it into U+FFFD without a word. The rule must reject it,
// not let the insert fail as a 500.
func TestUnpairedSurrogateEscapesAreRejected(t *testing.T) {
	s := newServer(t)
	for _, text := range []string{
		`a\ud800b`,
		`a\udc00b`,
		`\ud83dx`,
		`\ude00\ud83d`,
	} {
		document := `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"` + text + `"}]}]}`
		s.documented(s.publishAs(lanID, keyOne, document), "422")
	}
	if got := s.count(`SELECT count(*) FROM posts`); got != 0 {
		t.Fatalf("a rejected surrogate created %d posts", got)
	}
	// A valid pair and a literal U+FFFD are ordinary text.
	s.documented(s.publishAs(lanID, keyOne, `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"\ud83d\ude00 \ufffd \u00e9"}]}]}`), "201")
}
