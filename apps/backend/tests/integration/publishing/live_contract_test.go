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

	"golang.org/x/crypto/argon2"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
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

func randomLiveKey(t *testing.T) string {
	t.Helper()
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatalf("generate synthetic key: %v", err)
	}
	return base64.StdEncoding.EncodeToString(key[:])
}

// liveServer is the production HTTP handler on loopback over a migrated
// disposable PostgreSQL 18 database with the synthetic accounts.
type liveServer struct {
	url       string
	contracts *contractschema.Contracts
}

func newLiveServer(t *testing.T) *liveServer {
	t.Helper()
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	seedLiveAccounts(t, db)
	values := map[string]string{
		"DATABASE_URL":                 dsn,
		"ACCESS_TOKEN_SIGNING_KEY":     randomLiveKey(t),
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
	return &liveServer{url: server.URL, contracts: contractschema.New(t)}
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
// OpenAPI contract, and, with -args -postman, runs the Postman scenario against
// a second isolated backend.
func TestLiveContracts(t *testing.T) {
	t.Run("conformance", testPublishingConformance)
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
