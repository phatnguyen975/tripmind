package publishingapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

const (
	lanID    = "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81"
	postID   = "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"
	validKey = "7f3c9a2e-5b1d-4e8f-a6c4-2d9b0e7f1a35"
)

const breakfast = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Bánh mì at dawn in District 1"}]}]}`

type authorityStub struct{ authority accounts.Authority }

func (s authorityStub) FindCurrentAuthority(context.Context, string) (accounts.Authority, error) {
	return s.authority, nil
}

func account(role, status string) accounts.Authority {
	return accounts.Authority{AccountID: lanID, Role: role, Status: status, AuthVersion: 1}
}

// publisherStub records each call and returns what the test sets.
type publisherStub struct {
	outcome publishing.PublishOutcome
	err     error

	calls []publishCall
}

type publishCall struct {
	actor        publishing.Actor
	key          string
	document     string
	bodyRejected bool
}

func (s *publisherStub) Publish(_ context.Context, actor publishing.Actor, request publishing.PublishRequest) (publishing.PublishOutcome, error) {
	s.calls = append(s.calls, publishCall{actor, request.Key, string(request.Document), request.BodyRejected})
	return s.outcome, s.err
}

// editorStub records each call and returns what the test sets.
type editorStub struct {
	post publishing.Post
	err  error

	calls []editCall
}

type editCall struct {
	actor   publishing.Actor
	request publishing.EditRequest
}

func (s *editorStub) Edit(_ context.Context, actor publishing.Actor, request publishing.EditRequest) (publishing.Post, error) {
	s.calls = append(s.calls, editCall{actor, request})
	return s.post, s.err
}

// withdrawerStub records each call and returns what the test sets.
type withdrawerStub struct {
	err error

	calls []withdrawCall
}

type withdrawCall struct {
	actor  publishing.Actor
	postID string
}

func (s *withdrawerStub) Withdraw(_ context.Context, actor publishing.Actor, postID string) error {
	s.calls = append(s.calls, withdrawCall{actor, postID})
	return s.err
}

// rig is a router over the publishing routes, with a real token verifier.
type rig struct {
	router *gin.Engine
	tokens accounts.AccessTokens
	stub   *publisherStub
	editor *editorStub
	// withdrawer is the operation behind DELETE /moments/{postId}.
	withdrawer *withdrawerStub
	liker      *likerStub
	addComment *commentAdderStub
}

func newRig(authority accounts.Authority) *rig {
	gin.SetMode(gin.TestMode)
	r := &rig{tokens: accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32)), stub: &publisherStub{}, editor: &editorStub{}, withdrawer: &withdrawerStub{}, liker: &likerStub{}, addComment: &commentAdderStub{}}
	r.router = httpapi.NewRouter("")
	RegisterRoutes(r.router, Services{
		Authorization: accounts.Authorization{Tokens: r.tokens, Store: authorityStub{authority}},
		Publish:       r.stub,
		Edit:          r.editor,
		Withdraw:      r.withdrawer,
		Like:          r.liker,
		AddComment:    r.addComment,
	})
	return r
}

func (r *rig) token(t *testing.T, issuedAt time.Time) string {
	t.Helper()
	raw, err := r.tokens.Issue(lanID, 1, issuedAt)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// request is one HTTP call. A zero field is sent as a well-formed default.
type request struct {
	authorization string
	contentType   string
	key           string
	body          string
}

func (r *rig) post(t *testing.T, req request) *httptest.ResponseRecorder {
	t.Helper()
	httpRequest := httptest.NewRequest(http.MethodPost, "/moments", strings.NewReader(req.body))
	if req.contentType != "" {
		httpRequest.Header.Set("Content-Type", req.contentType)
	}
	if req.authorization != "" {
		httpRequest.Header.Set("Authorization", req.authorization)
	}
	if req.key != "" {
		httpRequest.Header.Set("Idempotency-Key", req.key)
	}
	response := httptest.NewRecorder()
	r.router.ServeHTTP(response, httpRequest)
	return response
}

// valid is a request an active member's token can publish with.
func (r *rig) valid(t *testing.T) request {
	return request{
		authorization: "Bearer " + r.token(t, time.Now()), contentType: "application/json", key: validKey,
		body: `{"content":` + breakfast + `}`,
	}
}

type problem struct {
	Type   string `json:"type"`
	Status int    `json:"status"`
	Errors []struct {
		Pointer string `json:"pointer"`
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
}

func decodeProblem(t *testing.T, response *httptest.ResponseRecorder) problem {
	t.Helper()
	var p problem
	if err := json.Unmarshal(response.Body.Bytes(), &p); err != nil {
		t.Fatalf("problem body %q: %v", response.Body.String(), err)
	}
	return p
}
