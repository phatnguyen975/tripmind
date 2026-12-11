//go:build integration && livecontract

package publishingintegration

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/contractschema"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

var runPostman = flag.Bool("postman", false, "run the isolated Publishing Postman scenario")

const (
	liveWebOrigin = "http://127.0.0.1:5173"
	livePassword  = "contract-fixture"
)

// The path item files of the ten Publishing operations.
const (
	feedItem     = "paths/publishing/posts.yaml"
	postItem     = "paths/publishing/post.yaml"
	momentsItem  = "paths/publishing/moments.yaml"
	momentItem   = "paths/publishing/moment.yaml"
	likeItem     = "paths/publishing/my-like.yaml"
	commentsItem = "paths/publishing/comments.yaml"
	commentItem  = "paths/publishing/comment.yaml"
)

// liveAccounts are the synthetic accounts the suite and the Postman collection
// sign in as: two members, a business account and an administrator.
var liveAccounts = []struct{ id, email, name, role string }{
	{lanID, "lan@publishing.example.test", "Lan", "member"},
	{minhID, "minh@publishing.example.test", "Minh", "member"},
	{bitesID, "bites@publishing.example.test", "Saigon Bites", "business"},
	{anID, "an@publishing.example.test", "An", "admin"},
}

// liveEmail is the sign-in address of a synthetic account by its ID.
func liveEmail(t *testing.T, id string) string {
	t.Helper()
	for _, account := range liveAccounts {
		if account.id == id {
			return account.email
		}
	}
	t.Fatalf("no synthetic account %s", id)
	return ""
}

func seedLiveAccounts(t *testing.T, db *sql.DB) {
	t.Helper()
	salt := []byte("synthetic-salt12")
	encoding := base64.RawStdEncoding
	hash := "$argon2id$v=19$m=19456,t=2,p=1$" + encoding.EncodeToString(salt) + "$" +
		encoding.EncodeToString(argon2.IDKey([]byte(livePassword), salt, 2, 19456, 1, 32))
	for _, account := range liveAccounts {
		if _, err := db.Exec(`INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
			VALUES ($1, $2, $3, $4, 'active', $5, now())`, account.id, account.email, account.name, account.role, hash); err != nil {
			t.Fatalf("seed %s: %v", account.email, err)
		}
	}
}

func randomLiveBytes(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("generate synthetic key: %v", err)
	}
	return key
}

func randomLiveKey(t *testing.T) string {
	t.Helper()
	return base64.StdEncoding.EncodeToString(randomLiveBytes(t))
}

// liveServer is the production HTTP handler on loopback over a migrated
// disposable PostgreSQL 18 database with the synthetic accounts.
type liveServer struct {
	url       string
	db        *sql.DB
	tokens    accounts.AccessTokens
	contracts *contractschema.Contracts
}

func newLiveServer(t *testing.T) *liveServer {
	t.Helper()
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	seedLiveAccounts(t, db)
	signingKey := randomLiveBytes(t)
	values := map[string]string{
		"DATABASE_URL":                 dsn,
		"ACCESS_TOKEN_SIGNING_KEY":     base64.StdEncoding.EncodeToString(signingKey),
		"REGISTRATION_REF_SIGNING_KEY": randomLiveKey(t),
		"ACTIVATION_CODE_DIGEST_KEY":   randomLiveKey(t),
		"GOOGLE_CLIENT_ID":             "contract-client.apps.googleusercontent.com",
		"EMAIL_PROVIDER":               "mailpit",
		"EMAIL_FROM":                   "TripMind <noreply@example.test>",
		"MAILPIT_SMTP_ADDR":            "127.0.0.1:1",
	}
	handler, closeHandler, err := bootstrap.NewHandler(ctx, func(name string) string { return values[name] }, liveWebOrigin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeHandler)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return &liveServer{url: server.URL, db: db, tokens: accounts.NewAccessTokens(signingKey), contracts: contractschema.New(t)}
}

// liveResponse is a response read over HTTP.
type liveResponse struct {
	status int
	header http.Header
	body   []byte
}

func (r liveResponse) json(t *testing.T) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(r.body, &out); err != nil {
		t.Fatalf("body %q: %v", r.body, err)
	}
	return out
}

// call sends a request over HTTP with the bearer token, or signed out when it
// is empty. Headers are given as "Name: value".
func (l *liveServer) call(t *testing.T, token, method, target, body string, headers ...string) liveResponse {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request, err := http.NewRequest(method, l.url+target, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	for _, header := range headers {
		name, value, _ := strings.Cut(header, ": ")
		request.Header.Set(name, value)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return liveResponse{status: response.StatusCode, header: response.Header, body: raw}
}

// signIn opens a real session of the synthetic account over HTTP and returns
// its access token.
func (l *liveServer) signIn(t *testing.T, id string) string {
	t.Helper()
	response := l.call(t, "", http.MethodPost, "/accounts/session",
		`{"email":`+strconv.Quote(liveEmail(t, id))+`,"password":`+strconv.Quote(livePassword)+`}`,
		"Origin: "+liveWebOrigin)
	if response.status != http.StatusOK {
		t.Fatalf("sign in %s = %d: %s", id, response.status, response.body)
	}
	token, _ := response.json(t)["accessToken"].(string)
	if token == "" {
		t.Fatalf("sign in %s returned no access token: %s", id, response.body)
	}
	return token
}

// conforms checks a response against the pinned contract of the operation:
// the documented status, media type, Cache-Control and schema. Every response
// of a Publishing live suite, whether a success, a replay or an RFC 9457
// problem, goes through it, so each also carries no-store.
func (l *liveServer) conforms(t *testing.T, r liveResponse, item, method string, status int) {
	t.Helper()
	want := l.contracts.ResponseOf(t, item, method, strconv.Itoa(status))
	if r.status != status {
		t.Fatalf("%s %s = %d, want %d; body %s", method, item, r.status, status, r.body)
	}
	if got := r.header.Get("Content-Type"); !strings.HasPrefix(got, want.MediaType) {
		t.Fatalf("%s %s %d: media type = %q, want %q", method, item, status, got, want.MediaType)
	}
	if got := r.header.Get("Cache-Control"); got != "no-store" || got != want.CacheControl {
		t.Fatalf("%s %s %d: Cache-Control = %q, want no-store (documented %q)", method, item, status, got, want.CacheControl)
	}
	if err := l.contracts.Validate(t, want, r.body); err != nil {
		t.Fatalf("%s %s %d does not match the contract: %v\n%s", method, item, status, err, r.body)
	}
}

// TestLiveContracts checks the ten Publishing operations over HTTP against the
// OpenAPI contract, then the denied writes, the rejected requests and the
// replays, each on its own isolated backend. With -args -postman it also runs the
// Postman scenario against another.
func TestLiveContracts(t *testing.T) {
	t.Run("conformance", testPublishingConformance)
	t.Run("denied writes", testPublishingDeniedWrites)
	t.Run("rejected requests", testPublishingRejectedRequests)
	t.Run("replays", testPublishingReplays)
	t.Run("postman", testPublishingPostman)
}

func testPublishingConformance(t *testing.T) {
	l := newLiveServer(t)
	lan, minh, bites := l.signIn(t, lanID), l.signIn(t, minhID), l.signIn(t, bitesID)
	const (
		publishKey = "6f1c2d3e-4a5b-4c6d-8e7f-0a1b2c3d4e5f"
		commentKey = "7a2d3e4f-5b6c-4d7e-9f80-1b2c3d4e5f60"
		unknown    = "00000000-0000-4000-8000-0000000000ff"
	)

	// An empty feed is a success for a signed-out reader.
	l.conforms(t, l.call(t, "", http.MethodGet, "/posts", ""), feedItem, "get", http.StatusOK)

	// Lan publishes a moment, and a replay of its key returns it again.
	published := l.call(t, lan, http.MethodPost, "/moments", `{"content":`+paragraphOf("Bánh mì at dawn")+`}`, "Idempotency-Key: "+publishKey)
	l.conforms(t, published, momentsItem, "post", http.StatusCreated)
	postID, _ := published.json(t)["postId"].(string)
	if got := published.header.Get("Location"); got != "/posts/"+postID {
		t.Errorf("publish Location = %q, want /posts/%s", got, postID)
	}
	replay := l.call(t, lan, http.MethodPost, "/moments", `{"content":`+paragraphOf("Bánh mì at dawn")+`}`, "Idempotency-Key: "+publishKey)
	l.conforms(t, replay, momentsItem, "post", http.StatusOK)
	if got := replay.json(t)["postId"]; got != postID {
		t.Errorf("replayed postId = %v, want %s", got, postID)
	}
	// Publishing documents refusals for a signed-out caller and a business account.
	body := `{"content":` + paragraphOf("Not allowed") + `}`
	l.conforms(t, l.call(t, "", http.MethodPost, "/moments", body, "Idempotency-Key: "+commentKey), momentsItem, "post", http.StatusUnauthorized)
	l.conforms(t, l.call(t, bites, http.MethodPost, "/moments", body, "Idempotency-Key: "+commentKey), momentsItem, "post", http.StatusForbidden)

	// The feed and the single post, signed out, signed in and unknown.
	signedOutFeed := l.call(t, "", http.MethodGet, "/posts", "")
	l.conforms(t, signedOutFeed, feedItem, "get", http.StatusOK)
	if !strings.Contains(string(signedOutFeed.body), postID) || strings.Contains(string(signedOutFeed.body), "likedByMe") {
		t.Errorf("signed-out feed = %s, want the moment and no viewer state", signedOutFeed.body)
	}
	signedInFeed := l.call(t, minh, http.MethodGet, "/posts", "")
	l.conforms(t, signedInFeed, feedItem, "get", http.StatusOK)
	if !strings.Contains(string(signedInFeed.body), "likedByMe") {
		t.Errorf("signed-in feed = %s, want viewer state", signedInFeed.body)
	}
	l.conforms(t, l.call(t, "", http.MethodGet, "/posts/"+postID, ""), postItem, "get", http.StatusOK)
	l.conforms(t, l.call(t, lan, http.MethodGet, "/posts/"+postID, ""), postItem, "get", http.StatusOK)
	l.conforms(t, l.call(t, "", http.MethodGet, "/posts/"+unknown, ""), postItem, "get", http.StatusNotFound)

	// Minh likes and unlikes the moment.
	l.conforms(t, l.call(t, "", http.MethodPut, "/posts/"+postID+"/my-like", ""), likeItem, "put", http.StatusUnauthorized)
	liked := l.call(t, minh, http.MethodPut, "/posts/"+postID+"/my-like", "")
	l.conforms(t, liked, likeItem, "put", http.StatusOK)
	if got := liked.json(t)["likeCount"]; got != float64(1) {
		t.Errorf("likeCount after like = %v, want 1", got)
	}
	unliked := l.call(t, minh, http.MethodDelete, "/posts/"+postID+"/my-like", "")
	l.conforms(t, unliked, likeItem, "delete", http.StatusOK)
	if got := unliked.json(t)["likeCount"]; got != float64(0) {
		t.Errorf("likeCount after unlike = %v, want 0", got)
	}

	// Minh comments, replays the key, reads the list and deletes the comment twice.
	comment := l.call(t, minh, http.MethodPost, "/posts/"+postID+"/comments", `{"text":"Looks great"}`, "Idempotency-Key: "+commentKey)
	l.conforms(t, comment, commentsItem, "post", http.StatusCreated)
	commentID, _ := comment.json(t)["commentId"].(string)
	commentReplay := l.call(t, minh, http.MethodPost, "/posts/"+postID+"/comments", `{"text":"Looks great"}`, "Idempotency-Key: "+commentKey)
	l.conforms(t, commentReplay, commentsItem, "post", http.StatusOK)
	if got := commentReplay.json(t)["commentId"]; got != commentID {
		t.Errorf("replayed commentId = %v, want %s", got, commentID)
	}
	list := l.call(t, "", http.MethodGet, "/posts/"+postID+"/comments", "")
	l.conforms(t, list, commentsItem, "get", http.StatusOK)
	if !strings.Contains(string(list.body), commentID) {
		t.Errorf("comment list does not hold %s: %s", commentID, list.body)
	}
	target := "/posts/" + postID + "/comments/" + commentID
	l.conforms(t, l.call(t, "", http.MethodDelete, target, ""), commentItem, "delete", http.StatusUnauthorized)
	l.conforms(t, l.call(t, minh, http.MethodDelete, target, ""), commentItem, "delete", http.StatusNoContent)
	l.conforms(t, l.call(t, minh, http.MethodDelete, target, ""), commentItem, "delete", http.StatusNoContent)

	// Lan edits the moment at its current revision, then again at the old one.
	edited := l.call(t, lan, http.MethodPut, "/moments/"+postID, `{"revision":1,"content":`+paragraphOf("Bánh mì at dusk")+`}`)
	l.conforms(t, edited, momentItem, "put", http.StatusOK)
	if got := edited.json(t)["revision"]; got != float64(2) {
		t.Errorf("revision after edit = %v, want 2", got)
	}
	l.conforms(t, l.call(t, lan, http.MethodPut, "/moments/"+postID, `{"revision":1,"content":`+paragraphOf("Stale")+`}`),
		momentItem, "put", http.StatusConflict)

	// Lan withdraws it, and it is no longer found.
	l.conforms(t, l.call(t, lan, http.MethodDelete, "/moments/"+postID, ""), momentItem, "delete", http.StatusNoContent)
	l.conforms(t, l.call(t, lan, http.MethodGet, "/posts/"+postID, ""), postItem, "get", http.StatusNotFound)
}

func testPublishingPostman(t *testing.T) {
	if !*runPostman {
		t.Skip("pass -args -postman to run the Publishing Postman scenario")
	}
	l := newLiveServer(t)
	npm := "npm"
	if runtime.GOOS == "windows" {
		npm = "npm.cmd"
	}
	collection := exec.CommandContext(t.Context(), npm, "exec", "--no", "--", "postman", "collection", "run",
		"tests/api/publishing/moments.postman_collection.json",
		"--env-var", "baseUrl="+l.url,
		"--env-var", "webOrigin="+liveWebOrigin,
		"--env-var", "password="+livePassword)
	collection.Dir = "../../../../../docs/contracts"
	output, err := collection.CombinedOutput()
	if err != nil {
		t.Fatalf("publishing collection: %v\n%s", err, output)
	}
	t.Log(strings.TrimSpace(string(output)))
}

// expectProblem checks a response against the documented problem of its
// operation, and that it names the problem type. A 401 also asks for Bearer.
func (l *liveServer) expectProblem(t *testing.T, r liveResponse, item, method string, status int, kind string) {
	t.Helper()
	l.conforms(t, r, item, method, status)
	if got, _ := r.json(t)["type"].(string); got != "urn:tripmind:problem:"+kind {
		t.Errorf("%s %s %d: problem type = %q, want %q", method, item, status, got, kind)
	}
	if status == http.StatusUnauthorized && r.header.Get("WWW-Authenticate") != "Bearer" {
		t.Errorf("%s %s 401: WWW-Authenticate = %q, want Bearer", method, item, r.header.Get("WWW-Authenticate"))
	}
}

// publish publishes a moment as the token's account and returns its ID.
func (l *liveServer) publish(t *testing.T, token, key, text string) string {
	t.Helper()
	r := l.call(t, token, http.MethodPost, "/moments", `{"content":`+paragraphOf(text)+`}`, "Idempotency-Key: "+key)
	l.conforms(t, r, momentsItem, "post", http.StatusCreated)
	return r.json(t)["postId"].(string)
}

// comment comments as the token's account and returns the comment's ID.
func (l *liveServer) comment(t *testing.T, token, postID, key, text string) string {
	t.Helper()
	r := l.call(t, token, http.MethodPost, "/posts/"+postID+"/comments", `{"text":`+strconv.Quote(text)+`}`, "Idempotency-Key: "+key)
	l.conforms(t, r, commentsItem, "post", http.StatusCreated)
	return r.json(t)["commentId"].(string)
}

// rows is the number of rows in each Publishing table, which a refused or
// replayed request must not change.
func (l *liveServer) rows(t *testing.T) string {
	t.Helper()
	var posts, revisions, likes, comments int
	if err := l.db.QueryRowContext(t.Context(), `SELECT
		(SELECT count(*) FROM posts), (SELECT count(*) FROM post_revisions),
		(SELECT count(*) FROM post_likes), (SELECT count(*) FROM post_comments)`).Scan(&posts, &revisions, &likes, &comments); err != nil {
		t.Fatal(err)
	}
	return strconv.Itoa(posts) + " posts, " + strconv.Itoa(revisions) + " revisions, " + strconv.Itoa(likes) + " likes, " + strconv.Itoa(comments) + " comments"
}

// unchanged fails when the Publishing rows or what the requester reads of the
// post and its comments differ from a snapshot taken earlier.
func (l *liveServer) snapshot(t *testing.T, token, postID string) func(string) {
	t.Helper()
	read := func() string {
		post := l.call(t, token, http.MethodGet, "/posts/"+postID, "")
		comments := l.call(t, "", http.MethodGet, "/posts/"+postID+"/comments", "")
		return l.rows(t) + "\n" + string(post.body) + "\n" + string(comments.body)
	}
	before := read()
	return func(after string) {
		t.Helper()
		if got := read(); got != before {
			t.Errorf("%s changed state:\nbefore %s\nafter  %s", after, before, got)
		}
	}
}

func (l *liveServer) expiredToken(t *testing.T, id string) string {
	t.Helper()
	token, err := l.tokens.Issue(id, 1, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// testPublishingDeniedWrites covers FEAT-012-T06.6-AC-01: writes without a
// valid session or by the wrong account are refused and change nothing.
func testPublishingDeniedWrites(t *testing.T) {
	l := newLiveServer(t)
	lan, minh, bites, an := l.signIn(t, lanID), l.signIn(t, minhID), l.signIn(t, bitesID), l.signIn(t, anID)
	const key = "8b3e4f50-6c7d-4e8f-a091-2c3d4e5f6071"
	postID := l.publish(t, lan, "9c4f5061-7d8e-4f90-b1a2-3d4e5f607182", "Lan's moment")
	commentID := l.comment(t, minh, postID, "ad506172-8e9f-4a01-82b3-4e5f60718293", "Minh's comment")
	unchanged := l.snapshot(t, lan, postID)
	moment := "/moments/" + postID
	comments := "/posts/" + postID + "/comments"
	edit := `{"revision":1,"content":` + paragraphOf("Not yours") + `}`
	// Naming Lan as the author does not make the request hers.
	spoofedEdit := `{"authorId":"` + lanID + `","revision":1,"content":` + paragraphOf("Not yours") + `}`
	publish := `{"content":` + paragraphOf("Not allowed") + `}`

	t.Run("publish needs an active member session", func(t *testing.T) {
		for name, token := range map[string]string{
			"signed out": "", "invalid token": "not-a-token", "expired token": l.expiredToken(t, lanID),
		} {
			l.expectProblem(t, l.call(t, token, http.MethodPost, "/moments", publish, "Idempotency-Key: "+key),
				momentsItem, "post", http.StatusUnauthorized, "invalid-access-token")
			unchanged(name + " publish")
		}
		for name, token := range map[string]string{"business account": bites, "administrator": an} {
			l.expectProblem(t, l.call(t, token, http.MethodPost, "/moments", publish, "Idempotency-Key: "+key),
				momentsItem, "post", http.StatusForbidden, "access-denied")
			unchanged(name + " publish")
		}
	})

	t.Run("edit and withdraw belong to the author", func(t *testing.T) {
		l.expectProblem(t, l.call(t, "", http.MethodPut, moment, edit), momentItem, "put", http.StatusUnauthorized, "invalid-access-token")
		l.expectProblem(t, l.call(t, "", http.MethodDelete, moment, ""), momentItem, "delete", http.StatusUnauthorized, "invalid-access-token")
		// Another member is not the author, whoever the request names.
		l.expectProblem(t, l.call(t, minh, http.MethodPut, moment, edit), momentItem, "put", http.StatusForbidden, "not-author")
		l.expectProblem(t, l.call(t, minh, http.MethodPut, moment, spoofedEdit), momentItem, "put", http.StatusForbidden, "not-author")
		l.expectProblem(t, l.call(t, minh, http.MethodDelete, moment, `{"authorId":"`+lanID+`"}`), momentItem, "delete", http.StatusForbidden, "not-author")
		// Accounts that are not members are refused before the author is looked at.
		for _, token := range []string{bites, an} {
			l.expectProblem(t, l.call(t, token, http.MethodPut, moment, edit), momentItem, "put", http.StatusForbidden, "access-denied")
			l.expectProblem(t, l.call(t, token, http.MethodDelete, moment, ""), momentItem, "delete", http.StatusForbidden, "access-denied")
		}
		unchanged("a refused edit or withdrawal")
	})

	t.Run("a comment is deleted by its author alone", func(t *testing.T) {
		target := comments + "/" + commentID
		l.expectProblem(t, l.call(t, "", http.MethodDelete, target, ""), commentItem, "delete", http.StatusUnauthorized, "invalid-access-token")
		// The post's author and an administrator are not the comment's author.
		for _, token := range []string{lan, an} {
			l.expectProblem(t, l.call(t, token, http.MethodDelete, target, ""), commentItem, "delete", http.StatusForbidden, "not-author")
		}
		unchanged("a refused comment deletion")
	})

	t.Run("a like and a comment need a session", func(t *testing.T) {
		for _, token := range []string{"", "not-a-token", l.expiredToken(t, minhID)} {
			l.expectProblem(t, l.call(t, token, http.MethodPut, "/posts/"+postID+"/my-like", ""), likeItem, "put", http.StatusUnauthorized, "invalid-access-token")
			l.expectProblem(t, l.call(t, token, http.MethodDelete, "/posts/"+postID+"/my-like", ""), likeItem, "delete", http.StatusUnauthorized, "invalid-access-token")
			l.expectProblem(t, l.call(t, token, http.MethodPost, comments, `{"text":"Hi"}`, "Idempotency-Key: "+key),
				commentsItem, "post", http.StatusUnauthorized, "invalid-access-token")
		}
		unchanged("a refused like or comment")
	})

	t.Run("fields that name another account are refused", func(t *testing.T) {
		l.expectProblem(t, l.call(t, lan, http.MethodPost, "/moments", `{"authorId":"`+minhID+`","content":`+paragraphOf("Spoofed")+`}`, "Idempotency-Key: "+key),
			momentsItem, "post", http.StatusUnprocessableEntity, "invalid-input")
		l.expectProblem(t, l.call(t, lan, http.MethodPut, moment, `{"authorId":"`+minhID+`","revision":1,"content":`+paragraphOf("Spoofed")+`}`),
			momentItem, "put", http.StatusUnprocessableEntity, "invalid-input")
		l.expectProblem(t, l.call(t, minh, http.MethodPost, comments, `{"authorId":"`+lanID+`","text":"Spoofed"}`, "Idempotency-Key: "+key),
			commentsItem, "post", http.StatusUnprocessableEntity, "invalid-input")
		unchanged("a request that named another account")
	})

	t.Run("a member suspended after signing in loses the session", func(t *testing.T) {
		suspended := l.call(t, an, http.MethodPost, "/admin/accounts/"+minhID+"/suspension", `{"reason":"Reported for abuse"}`)
		if suspended.status != http.StatusOK {
			t.Fatalf("suspend Minh = %d: %s", suspended.status, suspended.body)
		}
		// Suspending through FEAT-010 ends Minh's earlier sessions.
		l.expectProblem(t, l.call(t, minh, http.MethodPost, "/moments", publish, "Idempotency-Key: "+key),
			momentsItem, "post", http.StatusUnauthorized, "invalid-access-token")
		l.expectProblem(t, l.call(t, minh, http.MethodPut, "/posts/"+postID+"/my-like", ""),
			likeItem, "put", http.StatusUnauthorized, "invalid-access-token")
		l.expectProblem(t, l.call(t, minh, http.MethodPost, comments, `{"text":"Hi"}`, "Idempotency-Key: "+key),
			commentsItem, "post", http.StatusUnauthorized, "invalid-access-token")
		if got := l.rows(t); !strings.Contains(got, ", 0 likes,") {
			t.Errorf("a suspended member's like was stored: %s", got)
		}
	})
}

const liveUnknownPost = "00000000-0000-4000-8000-0000000000ff"

// testPublishingRejectedRequests covers FEAT-012-T06.6-AC-02: requests for a
// missing or withdrawn target, with a stale revision or a reused key, or with
// an invalid payload are rejected with the documented problem and change
// nothing.
func testPublishingRejectedRequests(t *testing.T) {
	l := newLiveServer(t)
	lan, minh := l.signIn(t, lanID), l.signIn(t, minhID)
	const (
		key         = "be617283-9fa0-4b12-93c4-5f6071829304"
		withdrawKey = "cf728394-a0b1-4c23-84d5-607182930415"
		otherKey    = "d083a4a5-b1c2-4d34-95e6-718293041526"
	)
	postID := l.publish(t, lan, key, "Lan's moment")
	commentID := l.comment(t, minh, postID, "e194b5b6-c2d3-4e45-a6f7-829304152637", "Minh's comment")
	withdrawn := l.publish(t, lan, withdrawKey, "Lan's withdrawn moment")
	l.conforms(t, l.call(t, lan, http.MethodDelete, "/moments/"+withdrawn, ""), momentItem, "delete", http.StatusNoContent)
	unchanged := l.snapshot(t, lan, postID)
	moment := "/moments/" + postID
	comments := "/posts/" + postID + "/comments"
	edit := func(revision int, text string) string {
		return `{"revision":` + strconv.Itoa(revision) + `,"content":` + paragraphOf(text) + `}`
	}

	t.Run("a missing, malformed or withdrawn post is not found", func(t *testing.T) {
		for _, id := range []string{liveUnknownPost, "not-a-uuid", withdrawn} {
			notFound := func(r liveResponse, item, method string) {
				t.Helper()
				l.expectProblem(t, r, item, method, http.StatusNotFound, "post-not-found")
			}
			notFound(l.call(t, lan, http.MethodGet, "/posts/"+id, ""), postItem, "get")
			notFound(l.call(t, lan, http.MethodPut, "/moments/"+id, edit(1, "Edit")), momentItem, "put")
			notFound(l.call(t, minh, http.MethodPut, "/posts/"+id+"/my-like", ""), likeItem, "put")
			notFound(l.call(t, minh, http.MethodDelete, "/posts/"+id+"/my-like", ""), likeItem, "delete")
			notFound(l.call(t, "", http.MethodGet, "/posts/"+id+"/comments", ""), commentsItem, "get")
			notFound(l.call(t, minh, http.MethodPost, "/posts/"+id+"/comments", `{"text":"Hi"}`, "Idempotency-Key: "+otherKey), commentsItem, "post")
			notFound(l.call(t, minh, http.MethodDelete, "/posts/"+id+"/comments/"+commentID, ""), commentItem, "delete")
		}
		l.expectProblem(t, l.call(t, lan, http.MethodDelete, "/moments/"+liveUnknownPost, ""), momentItem, "delete", http.StatusNotFound, "post-not-found")
		// A comment that does not exist on a visible post is its own problem, found before
		// the author is checked, so even the post's author learns nothing about others' comments.
		for _, token := range []string{minh, lan} {
			for _, id := range []string{liveUnknownPost, "not-a-uuid"} {
				l.expectProblem(t, l.call(t, token, http.MethodDelete, comments+"/"+id, ""), commentItem, "delete", http.StatusNotFound, "comment-not-found")
			}
		}
		// A retry of a publish whose moment was withdrawn finds nothing, and creates nothing.
		l.expectProblem(t, l.call(t, lan, http.MethodPost, "/moments", `{"content":`+paragraphOf("Lan's withdrawn moment")+`}`, "Idempotency-Key: "+withdrawKey),
			momentsItem, "post", http.StatusNotFound, "post-not-found")
		unchanged("a request for a missing or withdrawn post")
	})

	t.Run("an edit of a stale revision conflicts", func(t *testing.T) {
		l.conforms(t, l.call(t, lan, http.MethodPut, moment, edit(1, "Lan's edited moment")), momentItem, "put", http.StatusOK)
		current := l.snapshot(t, lan, postID)
		stale := l.call(t, lan, http.MethodPut, moment, edit(1, "A second tab"))
		l.expectProblem(t, stale, momentItem, "put", http.StatusConflict, "post-revision-stale")
		if got := stale.json(t)["currentPost"].(map[string]any)["revision"]; got != float64(2) {
			t.Errorf("currentPost.revision = %v, want 2", got)
		}
		current("a stale edit")
	})

	t.Run("a reused key with other content conflicts", func(t *testing.T) {
		l.expectProblem(t, l.call(t, lan, http.MethodPost, "/moments", `{"content":`+paragraphOf("Different content")+`}`, "Idempotency-Key: "+key),
			momentsItem, "post", http.StatusConflict, "idempotency-key-reused")
		commentKey := "f2a5c6c7-d3e4-4f56-b708-930415263748"
		l.comment(t, minh, postID, commentKey, "First text")
		other := l.publish(t, lan, "03b6d7d8-e4f5-4067-8819-041526374859", "Another moment")
		unchanged := l.snapshot(t, lan, postID)
		l.expectProblem(t, l.call(t, minh, http.MethodPost, comments, `{"text":"Other text"}`, "Idempotency-Key: "+commentKey),
			commentsItem, "post", http.StatusConflict, "idempotency-key-reused")
		l.expectProblem(t, l.call(t, minh, http.MethodPost, "/posts/"+other+"/comments", `{"text":"First text"}`, "Idempotency-Key: "+commentKey),
			commentsItem, "post", http.StatusConflict, "idempotency-key-reused")
		unchanged("a comment key reused with other text or on another post")
	})

	t.Run("an invalid payload is unprocessable", func(t *testing.T) {
		current := l.snapshot(t, lan, postID)
		invalid := func(content string) string { return `{"content":` + content + `}` }
		for name, body := range map[string]string{
			"empty text":       invalid(`{"type":"doc","content":[]}`),
			"unsupported node": invalid(`{"type":"doc","content":[{"type":"codeBlock"}]}`),
			"text too long":    invalid(paragraphOf(strings.Repeat("a", 5001))),
			"no content":       `{}`,
		} {
			l.expectProblem(t, l.call(t, lan, http.MethodPost, "/moments", body, "Idempotency-Key: "+otherKey),
				momentsItem, "post", http.StatusUnprocessableEntity, "invalid-input")
			current(name + " publish")
		}
		l.expectProblem(t, l.call(t, lan, http.MethodPut, moment, `{"content":`+paragraphOf("No revision")+`}`), momentItem, "put", http.StatusUnprocessableEntity, "invalid-input")
		l.expectProblem(t, l.call(t, lan, http.MethodPut, moment, edit(2, strings.Repeat("a", 5001))), momentItem, "put", http.StatusUnprocessableEntity, "invalid-input")
		for name, text := range map[string]string{"empty comment": "   ", "long comment": strings.Repeat("a", 1001)} {
			l.expectProblem(t, l.call(t, minh, http.MethodPost, comments, `{"text":`+strconv.Quote(text)+`}`, "Idempotency-Key: "+otherKey),
				commentsItem, "post", http.StatusUnprocessableEntity, "invalid-input")
			current(name)
		}
		// Requests that cannot be read at all.
		l.expectProblem(t, l.call(t, lan, http.MethodPost, "/moments", `{"content":`, "Idempotency-Key: "+otherKey), momentsItem, "post", http.StatusBadRequest, "invalid-json")
		l.expectProblem(t, l.call(t, lan, http.MethodPost, "/moments", `{"content":`+paragraphOf("No key")+`}`), momentsItem, "post", http.StatusBadRequest, "invalid-idempotency-key")
		l.expectProblem(t, l.call(t, minh, http.MethodPost, comments, `{"text":"No key"}`), commentsItem, "post", http.StatusBadRequest, "invalid-idempotency-key")
		l.conforms(t, l.call(t, lan, http.MethodPost, "/moments", `{"content":`+paragraphOf("Text")+`}`, "Idempotency-Key: "+otherKey, "Content-Type: text/plain"),
			momentsItem, "post", http.StatusUnsupportedMediaType)
		current("a request that could not be read")
	})
}

// likeCount and commentCount read the counts of a post as a signed-out reader.
func (l *liveServer) counts(t *testing.T, postID string) (likes, comments float64) {
	t.Helper()
	r := l.call(t, "", http.MethodGet, "/posts/"+postID, "")
	l.conforms(t, r, postItem, "get", http.StatusOK)
	body := r.json(t)
	return body["likeCount"].(float64), body["commentCount"].(float64)
}

// testPublishingReplays covers FEAT-012-T06.6-AC-03: a retried publish or
// comment returns the original, a repeated like, unlike or comment deletion
// succeeds, and none of them changes a count or a list a second time.
func testPublishingReplays(t *testing.T) {
	l := newLiveServer(t)
	lan, minh, bites := l.signIn(t, lanID), l.signIn(t, minhID), l.signIn(t, bitesID)
	const (
		publishKey = "14c7e8e9-f506-4178-9a2b-152637485960"
		commentKey = "25d8f9fa-0617-4289-8b3c-263748596071"
	)

	t.Run("a retried publish returns the original moment", func(t *testing.T) {
		body := `{"content":` + paragraphOf("Bánh mì at dawn") + `}`
		created := l.call(t, lan, http.MethodPost, "/moments", body, "Idempotency-Key: "+publishKey)
		l.conforms(t, created, momentsItem, "post", http.StatusCreated)
		postID := created.json(t)["postId"].(string)
		retry := l.call(t, lan, http.MethodPost, "/moments", body, "Idempotency-Key: "+publishKey)
		l.conforms(t, retry, momentsItem, "post", http.StatusOK)
		if got := retry.json(t)["postId"]; got != postID {
			t.Errorf("replayed postId = %v, want %s", got, postID)
		}
		feed := l.call(t, "", http.MethodGet, "/posts", "")
		l.conforms(t, feed, feedItem, "get", http.StatusOK)
		if got := strings.Count(string(feed.body), `"postId":"`+postID+`"`); got != 1 {
			t.Errorf("the feed lists the moment %d times, want 1", got)
		}
		if got := l.rows(t); !strings.HasPrefix(got, "1 posts, 1 revisions") {
			t.Errorf("rows after a retried publish = %s, want one post with one revision", got)
		}
		// The replay shows the moment as it is now.
		l.conforms(t, l.call(t, lan, http.MethodPut, "/moments/"+postID, `{"revision":1,"content":`+paragraphOf("Bánh mì at dusk")+`}`), momentItem, "put", http.StatusOK)
		now := l.call(t, lan, http.MethodPost, "/moments", body, "Idempotency-Key: "+publishKey)
		l.conforms(t, now, momentsItem, "post", http.StatusOK)
		if got := now.json(t)["revision"]; got != float64(2) {
			t.Errorf("replayed revision = %v, want 2", got)
		}
		l.expectProblem(t, l.call(t, lan, http.MethodPost, "/moments", `{"content":`+paragraphOf("Different content")+`}`, "Idempotency-Key: "+publishKey),
			momentsItem, "post", http.StatusConflict, "idempotency-key-reused")
	})

	postID := l.publish(t, lan, "36e90a0b-1728-439a-9c4d-374859607182", "Lan's moment")

	t.Run("a repeated like and unlike keep one like", func(t *testing.T) {
		likeURL := "/posts/" + postID + "/my-like"
		for range 2 {
			liked := l.call(t, minh, http.MethodPut, likeURL, "")
			l.conforms(t, liked, likeItem, "put", http.StatusOK)
			if got := liked.json(t)["likeCount"]; got != float64(1) {
				t.Errorf("likeCount after a like = %v, want 1", got)
			}
		}
		// An unlike without a like succeeds and changes nothing.
		stranger := l.call(t, bites, http.MethodDelete, likeURL, "")
		l.conforms(t, stranger, likeItem, "delete", http.StatusOK)
		if got := stranger.json(t)["likeCount"]; got != float64(1) {
			t.Errorf("likeCount after an unneeded unlike = %v, want 1", got)
		}
		for range 2 {
			unliked := l.call(t, minh, http.MethodDelete, likeURL, "")
			l.conforms(t, unliked, likeItem, "delete", http.StatusOK)
			if got := unliked.json(t)["likeCount"]; got != float64(0) {
				t.Errorf("likeCount after an unlike = %v, want 0", got)
			}
		}
		if likes, _ := l.counts(t, postID); likes != 0 {
			t.Errorf("likes = %v, want 0", likes)
		}
	})

	t.Run("a retried comment returns the original and a repeated deletion succeeds", func(t *testing.T) {
		comments := "/posts/" + postID + "/comments"
		body := `{"text":"Which stall was this?"}`
		created := l.call(t, minh, http.MethodPost, comments, body, "Idempotency-Key: "+commentKey)
		l.conforms(t, created, commentsItem, "post", http.StatusCreated)
		commentID := created.json(t)["commentId"].(string)
		retry := l.call(t, minh, http.MethodPost, comments, body, "Idempotency-Key: "+commentKey)
		l.conforms(t, retry, commentsItem, "post", http.StatusOK)
		if got := retry.json(t)["commentId"]; got != commentID {
			t.Errorf("replayed commentId = %v, want %s", got, commentID)
		}
		list := l.call(t, "", http.MethodGet, comments, "")
		l.conforms(t, list, commentsItem, "get", http.StatusOK)
		if got := strings.Count(string(list.body), `"commentId":"`+commentID+`"`); got != 1 {
			t.Errorf("the list holds the comment %d times, want 1", got)
		}
		if _, count := l.counts(t, postID); count != 1 {
			t.Errorf("commentCount = %v, want 1", count)
		}
		l.expectProblem(t, l.call(t, minh, http.MethodPost, comments, `{"text":"Another question"}`, "Idempotency-Key: "+commentKey),
			commentsItem, "post", http.StatusConflict, "idempotency-key-reused")
		if _, count := l.counts(t, postID); count != 1 {
			t.Errorf("commentCount after a reused key = %v, want 1", count)
		}

		for range 2 {
			l.conforms(t, l.call(t, minh, http.MethodDelete, comments+"/"+commentID, ""), commentItem, "delete", http.StatusNoContent)
		}
		after := l.call(t, "", http.MethodGet, comments, "")
		l.conforms(t, after, commentsItem, "get", http.StatusOK)
		if items := after.json(t)["items"].([]any); len(items) != 0 {
			t.Errorf("the list after deleting = %v, want none", items)
		}
		if _, count := l.counts(t, postID); count != 0 {
			t.Errorf("commentCount after deleting twice = %v, want 0", count)
		}
	})
}
