//go:build integration

package publishingintegration

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	momentContract = "paths/publishing/moment.yaml"
	updatedContent = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Bánh mì at dawn in District 1, near Bến Thành"}]}]}`
	unknownPostID  = "00000000-0000-0000-0000-00000000dead"
)

// editCall is one PUT /moments/{id} request.
func (s *server) editCall(id string, c call) *httptest.ResponseRecorder {
	s.t.Helper()
	request := httptest.NewRequest(http.MethodPut, "/moments/"+id, strings.NewReader(c.body))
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

// editAs edits the moment as the account, naming the revision it replaces.
func (s *server) editAs(account, id, revision, document string) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.editCall(id, call{authorization: s.bearer(account), contentType: "application/json",
		body: `{"revision":` + revision + `,"content":` + document + `}`})
}

// documentedEdit checks a response of PUT /moments/{postId} against the contract.
func (s *server) documentedEdit(response *httptest.ResponseRecorder, status string) {
	s.t.Helper()
	s.documentedAt(response, momentContract, "put", status)
}

// at sets the controlled clock to the Ho Chi Minh City wall time on 2026-12-09.
func (s *server) at(hour, minute int) {
	s.clock.Set(time.Date(2026, 12, 9, hour, minute, 0, 0, time.FixedZone("ICT", 7*3600)))
}

// momentState is what the moment's rows hold now.
type momentState struct {
	revision  int
	state     string
	revisions int
	content   string
	digest    string
	visible   string
}

func (s *server) stateOf(id string) momentState {
	s.t.Helper()
	var m momentState
	err := s.db.QueryRowContext(s.t.Context(), `SELECT p.current_revision_no, p.state, (SELECT count(*) FROM post_revisions WHERE post_id = p.id),
		(SELECT content::text FROM post_revisions r WHERE r.post_id = p.id AND r.revision_no = p.current_revision_no),
		encode(p.create_digest, 'hex'), coalesce(p.visible_since::text, '')
		FROM posts p WHERE p.id = $1`, id).Scan(&m.revision, &m.state, &m.revisions, &m.content, &m.digest, &m.visible)
	if err != nil {
		s.t.Fatal(err)
	}
	return m
}

// requireUnchanged fails unless the moment's rows are exactly as before.
func (s *server) requireUnchanged(id string, before momentState) {
	s.t.Helper()
	if got := s.stateOf(id); !reflect.DeepEqual(got, before) {
		s.t.Fatalf("the moment changed: %+v, was %+v", got, before)
	}
}

// feedOrder is the identifiers of the feed, newest first.
func (s *server) feedOrder() []string {
	s.t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/posts", nil)
	response := httptest.NewRecorder()
	s.handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		s.t.Fatalf("feed status = %d: %s", response.Code, response.Body.String())
	}
	var ids []string
	items, _ := postOf(s.t, response)["items"].([]any)
	for _, item := range items {
		entry, _ := item.(map[string]any)
		id, _ := entry["postId"].(string)
		ids = append(ids, id)
	}
	return ids
}

// TestLanEditsHerMomentAndItKeepsItsPlace covers FEAT-012-T01.6-AC-01.
func TestLanEditsHerMomentAndItKeepsItsPlace(t *testing.T) {
	s := newServer(t)
	s.at(9, 0)
	lan := s.lanMoment(breakfast)
	s.seedLikes(lan, minhID, bitesID, anID)
	s.seedComment(lan, minhID, "Looks delicious")
	s.seedComment(lan, bitesID, "Come visit us")
	s.at(10, 0)
	minhResponse := s.publishAs(minhID, keyTwo, paragraphOf("Bún bò Huế"))
	s.documented(minhResponse, "201")
	minh, _ := postOf(t, minhResponse)["postId"].(string)
	digestBefore := s.stateOf(lan).digest

	s.at(11, 0)
	response := s.editAs(lanID, lan, "1", updatedContent)
	s.documentedEdit(response, "200")
	want := map[string]any{
		"postId": lan, "kind": "moment", "revision": float64(2),
		"author":      map[string]any{"displayName": "Lan", "avatarUrl": nil},
		"content":     jsonOf(t, updatedContent),
		"publishedAt": "2026-12-09T02:00:00Z", "editedAt": "2026-12-09T04:00:00Z",
		"likeCount": float64(3), "commentCount": float64(2),
		"viewer": map[string]any{"likedByMe": false, "canEdit": true, "canWithdraw": true},
	}
	if got := postOf(t, response); !reflect.DeepEqual(got, want) {
		t.Fatalf("body = %v\nwant   %v", got, want)
	}

	if got := s.feedOrder(); !reflect.DeepEqual(got, []string{minh, lan}) {
		t.Fatalf("feed = %v, want Minh's moment before Lan's: %v", got, []string{minh, lan})
	}
	state := s.stateOf(lan)
	if state.revision != 2 || state.revisions != 2 || state.state != "published" || state.visible != "2026-12-09 02:00:00+00" {
		t.Fatalf("state = %+v, want revision 2 of 2 revisions, published since 02:00", state)
	}
	if state.digest != digestBefore {
		t.Fatalf("creation digest = %s, want it unchanged: %s", state.digest, digestBefore)
	}
	var first string
	if err := s.db.QueryRowContext(t.Context(), `SELECT content::text FROM post_revisions WHERE post_id = $1 AND revision_no = 1`, lan).Scan(&first); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(jsonOf(t, first), jsonOf(t, breakfast)) {
		t.Fatalf("revision 1 = %s, want the original content kept", first)
	}
	if got := s.count(`SELECT count(*) FROM post_likes WHERE post_id = $1`, lan); got != 3 {
		t.Fatalf("likes = %d, want 3 kept", got)
	}
	if got := s.count(`SELECT count(*) FROM post_comments WHERE post_id = $1`, lan); got != 2 {
		t.Fatalf("comments = %d, want 2 kept", got)
	}
}

// TestAStaleRevisionIsRejectedWithTheCurrentPost covers the sequential half of
// FEAT-012-T01.6-AC-02.
func TestAStaleRevisionIsRejectedWithTheCurrentPost(t *testing.T) {
	s := newServer(t)
	id := s.lanMoment(breakfast)
	s.seedLikes(id, minhID, bitesID, anID)
	s.seedComment(id, minhID, "Looks delicious")
	s.seedComment(id, bitesID, "Come visit us")
	s.at(11, 0)
	s.documentedEdit(s.editAs(lanID, id, "1", updatedContent), "200")

	response := s.editAs(lanID, id, "1", paragraphOf("A second edit from an old tab"))
	s.documentedEdit(response, "409")
	if got := problemType(t, response); got != "post-revision-stale" {
		t.Fatalf("type = %q", got)
	}
	current, _ := postOf(t, response)["currentPost"].(map[string]any)
	if current["postId"] != id || current["revision"] != float64(2) || current["likeCount"] != float64(3) ||
		current["commentCount"] != float64(2) || !reflect.DeepEqual(current["content"], jsonOf(t, updatedContent)) ||
		!reflect.DeepEqual(current["viewer"], map[string]any{"likedByMe": false, "canEdit": true, "canWithdraw": true}) {
		t.Fatalf("currentPost = %v, want the moment at revision 2 as Lan reads it", current)
	}
	read := s.read(lanID, id)
	s.documentedRead(read, "200")
	if got := postOf(t, read)["revision"]; got != float64(2) {
		t.Fatalf("the moment is at revision %v, want 2", got)
	}
	if got := s.count(`SELECT count(*) FROM post_revisions WHERE post_id = $1`, id); got != 2 {
		t.Fatalf("revisions = %d, want 2", got)
	}
}

// TestConcurrentEditsOnOneRevisionAcceptExactlyOne covers the concurrent half
// of FEAT-012-T01.6-AC-02.
func TestConcurrentEditsOnOneRevisionAcceptExactlyOne(t *testing.T) {
	s := newServer(t)
	id := s.lanMoment(breakfast)
	s.documentedEdit(s.editAs(lanID, id, "1", updatedContent), "200")

	// Round after round, two edits name the revision the moment is at.
	for round, current := range []int{2, 3, 4} {
		revision := string(rune('0' + current))
		documents := []string{paragraphOf("Edit A of round " + revision), paragraphOf("Edit B of round " + revision)}
		responses := make([]*httptest.ResponseRecorder, 2)
		var ready, done sync.WaitGroup
		start := make(chan struct{})
		ready.Add(2)
		done.Add(2)
		for i := range 2 {
			go func() {
				defer done.Done()
				ready.Done()
				<-start
				responses[i] = s.editAs(lanID, id, revision, documents[i])
			}()
		}
		ready.Wait()
		close(start)
		done.Wait()

		winner := -1
		for i, response := range responses {
			switch response.Code {
			case http.StatusOK:
				if winner != -1 {
					t.Fatalf("round %d: both edits were accepted", round)
				}
				winner = i
				s.documentedEdit(response, "200")
			case http.StatusConflict:
				s.documentedEdit(response, "409")
			default:
				t.Fatalf("round %d: edit %d: status = %d: %s", round, i, response.Code, response.Body.String())
			}
		}
		if winner == -1 {
			t.Fatalf("round %d: no edit was accepted", round)
		}
		next := current + 1
		state := s.stateOf(id)
		if state.revision != next || state.revisions != next {
			t.Fatalf("round %d: state = %+v, want revision %d with %d revisions", round, state, next, next)
		}
		if !reflect.DeepEqual(jsonOf(t, state.content), jsonOf(t, documents[winner])) {
			t.Fatalf("round %d: content = %s, want the winner's %s", round, state.content, documents[winner])
		}
		loser := responses[1-winner]
		stale, _ := postOf(t, loser)["currentPost"].(map[string]any)
		if stale["revision"] != float64(next) || !reflect.DeepEqual(stale["content"], jsonOf(t, documents[winner])) {
			t.Fatalf("round %d: the loser's currentPost = %v, want the winner's revision %d", round, stale, next)
		}
	}
}

// TestRejectedEditsLeaveTheMomentUnchanged covers FEAT-012-T01.6-AC-03.
func TestRejectedEditsLeaveTheMomentUnchanged(t *testing.T) {
	s := newServer(t)
	id := s.lanMoment(breakfast)
	before := s.stateOf(id)
	valid := `{"revision":1,"content":` + updatedContent + `}`

	t.Run("another member is not the author, even when the body names Lan", func(t *testing.T) {
		for name, body := range map[string]string{
			"plain":          valid,
			"names an owner": `{"authorId":"` + lanID + `","revision":1,"content":` + updatedContent + `}`,
		} {
			response := s.editCall(id, call{authorization: s.bearer(minhID), contentType: "application/json", body: body})
			s.documentedEdit(response, "403")
			if got := problemType(t, response); got != "not-author" {
				t.Errorf("%s: type = %q, want not-author", name, got)
			}
		}
	})

	t.Run("a body field other than revision and content is invalid", func(t *testing.T) {
		response := s.editCall(id, call{authorization: s.bearer(lanID), contentType: "application/json",
			body: `{"authorId":"` + minhID + `","revision":1,"content":` + updatedContent + `}`})
		s.documentedEdit(response, "422")
		errs, _ := postOf(t, response)["errors"].([]any)
		first, _ := errs[0].(map[string]any)
		if len(errs) != 1 || first["pointer"] != "/authorId" || first["code"] != "invalid" {
			t.Fatalf("errors = %v, want one invalid /authorId", errs)
		}
	})

	t.Run("accounts that are not active members", func(t *testing.T) {
		for name, account := range map[string]string{"business": bitesID, "administrator": anID, "pending": pendingID, "suspended": suspendedID} {
			response := s.editCall(id, call{authorization: s.bearer(account), contentType: "application/json", body: valid})
			s.documentedEdit(response, "403")
			if got := problemType(t, response); got != "access-denied" {
				t.Errorf("%s: type = %q, want access-denied", name, got)
			}
		}
	})

	t.Run("no valid token", func(t *testing.T) {
		expired, err := s.tokens.Issue(lanID, 1, time.Now().Add(-time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		for name, authorization := range map[string]string{
			"signed out": "", "garbage": "Bearer not-a-token", "expired": "Bearer " + expired,
		} {
			response := s.editCall(id, call{authorization: authorization, contentType: "application/json", body: valid})
			s.documentedEdit(response, "401")
			if got := problemType(t, response); got != "invalid-access-token" {
				t.Errorf("%s: type = %q, want invalid-access-token", name, got)
			}
		}
	})

	s.requireUnchanged(id, before)
	response := s.read("", id)
	s.documentedRead(response, "200")
}

// TestEditsThatNameNoVisibleMomentOrBreakTheContentRuleChangeNothing covers
// FEAT-012-T01.6-AC-04.
func TestEditsThatNameNoVisibleMomentOrBreakTheContentRuleChangeNothing(t *testing.T) {
	s := newServer(t)
	id := s.lanMoment(breakfast)
	before := s.stateOf(id)

	t.Run("unknown or malformed identifiers", func(t *testing.T) {
		for _, target := range []string{unknownPostID, "not-a-uuid", "5b7d9f1a3c5e4a7b9d1f2e4a6c8e0a24"} {
			response := s.editAs(lanID, target, "1", updatedContent)
			s.documentedEdit(response, "404")
			if got := problemType(t, response); got != "post-not-found" {
				t.Errorf("%s: type = %q, want post-not-found", target, got)
			}
		}
	})

	t.Run("a withdrawn moment and a promotion are not moments to edit", func(t *testing.T) {
		withdrawn := s.publishAs(lanID, keyThree, paragraphOf("Soon withdrawn"))
		s.documented(withdrawn, "201")
		withdrawnID, _ := postOf(t, withdrawn)["postId"].(string)
		s.withdraw(withdrawnID)
		s.documentedEdit(s.editAs(lanID, withdrawnID, "1", updatedContent), "404")

		// A post and its first revision commit together.
		mustExecTx(t, t.Context(), s.db,
			`INSERT INTO posts (id, author_id, kind, current_revision_no, state, created_at, visible_since, create_key, create_digest)
				VALUES ('`+postOne+`', '`+bitesID+`', 'promotion', 1, 'published', now(), now(), 'promo-edit-key-0001', sha256('p'::bytea))`,
			`INSERT INTO post_revisions (post_id, revision_no, content, submitted_at)
				VALUES ('`+postOne+`', 1, '{"type":"doc","content":[]}', now())`)
		response := s.editAs(bitesID, postOne, "1", updatedContent)
		s.documentedEdit(response, "403") // a business account never edits moments
		s.documentedEdit(s.editAs(lanID, postOne, "1", updatedContent), "404")
	})

	t.Run("content that breaks the rule at the current revision", func(t *testing.T) {
		for name, test := range map[string]struct {
			document string
			pointer  string
			code     string
		}{
			"empty":       {`{"type":"doc","content":[]}`, "/content", "required"},
			"whitespace":  {paragraphOf("  \n\t "), "/content", "required"},
			"too long":    {paragraphOf(strings.Repeat("a", 5001)), "/content", "tooLong"},
			"unsupported": {`{"type":"doc","content":[{"type":"image"}]}`, "/content/content/0", "invalid"},
		} {
			response := s.editAs(lanID, id, "1", test.document)
			s.documentedEdit(response, "422")
			if got := problemType(t, response); got != "invalid-input" {
				t.Errorf("%s: type = %q, want invalid-input", name, got)
			}
			errs, _ := postOf(t, response)["errors"].([]any)
			first, _ := errs[0].(map[string]any)
			if len(errs) == 0 || first["pointer"] != test.pointer || first["code"] != test.code {
				t.Errorf("%s: errors = %v, want %s %s", name, errs, test.pointer, test.code)
			}
		}
	})

	t.Run("a missing or invalid revision", func(t *testing.T) {
		for name, body := range map[string]string{
			"missing":   `{"content":` + updatedContent + `}`,
			"zero":      `{"revision":0,"content":` + updatedContent + `}`,
			"as string": `{"revision":"1","content":` + updatedContent + `}`,
		} {
			response := s.editCall(id, call{authorization: s.bearer(lanID), contentType: "application/json", body: body})
			s.documentedEdit(response, "422")
			errs, _ := postOf(t, response)["errors"].([]any)
			first, _ := errs[0].(map[string]any)
			if len(errs) != 1 || first["pointer"] != "/revision" {
				t.Errorf("%s: errors = %v, want one /revision", name, errs)
			}
		}
	})

	s.requireUnchanged(id, before)
	s.documentedRead(s.read("", id), "200")

	// A stale revision is a conflict even with invalid content.
	s.documentedEdit(s.editAs(lanID, id, "1", updatedContent), "200")
	stale := s.editAs(lanID, id, "1", `{"type":"doc","content":[]}`)
	s.documentedEdit(stale, "409")
	if got := s.stateOf(id).revision; got != 2 {
		t.Fatalf("revision = %d, want 2 after the rejected stale edit", got)
	}

	// Lan is suspended last: reactivation ends her earlier sessions.
	suspended := s.stateOf(id)
	t.Run("another member's edit after the author is suspended", func(t *testing.T) {
		s.suspend(lanID)
		response := s.editAs(minhID, id, "2", updatedContent)
		s.documentedEdit(response, "404")
		if got := problemType(t, response); got != "post-not-found" {
			t.Fatalf("type = %q, want post-not-found", got)
		}
	})

	s.requireUnchanged(id, suspended)
	s.reactivate(lanID)
	s.documentedRead(s.read("", id), "200")
}

// TestARetryOfThePublishRequestAfterAnEditShowsTheCurrentMoment covers
// FEAT-012-T01.6-AC-05.
func TestARetryOfThePublishRequestAfterAnEditShowsTheCurrentMoment(t *testing.T) {
	s := newServer(t)
	id := s.lanMoment(breakfast)
	s.documentedEdit(s.editAs(lanID, id, "1", updatedContent), "200")

	retry := s.publishAs(lanID, keyOne, breakfast)
	s.documented(retry, "200")
	got := postOf(t, retry)
	if got["postId"] != id || got["revision"] != float64(2) || !reflect.DeepEqual(got["content"], jsonOf(t, updatedContent)) {
		t.Fatalf("retry = %v, want the moment at revision 2 with the edited content", got)
	}
	if !reflect.DeepEqual(got["viewer"], map[string]any{"likedByMe": false, "canEdit": true, "canWithdraw": true}) {
		t.Fatalf("viewer = %v, want Lan to keep canEdit", got["viewer"])
	}
	if got := s.count(`SELECT count(*) FROM posts`); got != 1 {
		t.Fatalf("posts = %d, want 1", got)
	}
}
