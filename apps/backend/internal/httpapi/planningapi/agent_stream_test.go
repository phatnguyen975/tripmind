package planningapi

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const (
	streamRunID = "125c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13"
	otherRunID  = "225c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13"
	otherID     = "5f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81"
	runPath     = sessionsPath + "/" + sessionID + "/agent-runs/" + streamRunID
	streamPath  = runPath + "/events"
	heartbeat   = ": heartbeat\n\n"
)

// streamRecorder is a response whose client sees only what has been flushed.
type streamRecorder struct {
	mu               sync.Mutex
	header           http.Header
	status           int
	pending, flushed bytes.Buffer
}

func (r *streamRecorder) Header() http.Header { return r.header }

func (r *streamRecorder) WriteHeader(status int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.status == 0 {
		r.status = status
	}
}

func (r *streamRecorder) Write(data []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pending.Write(data)
}

func (r *streamRecorder) Flush() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.flushed.Write(r.pending.Bytes())
	r.pending.Reset()
}

// SetWriteDeadline is accepted and has no effect: this client never stalls.
func (r *streamRecorder) SetWriteDeadline(time.Time) error { return nil }

// received is what the client has of a response that is still open.
func (r *streamRecorder) received() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.flushed.String()
}

// body is the whole response of a finished request.
func (r *streamRecorder) body() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.flushed.String() + r.pending.String()
}

// streamState is one member's Agent run and the accounts that may ask for it.
type streamState struct {
	planning.SessionStore

	mu       sync.Mutex
	run      planning.AgentAdmissionResult
	runErr   error
	accounts map[string]accounts.Authority
	// afterAdmission, when set, replaces the signed-in member's authority once
	// the middleware has read it.
	afterAdmission *accounts.Authority
	confirmations  int
	// duringRead, when set, holds the next run read until its context ends.
	duringRead func()
}

func (s *streamState) change(change func(*streamState)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(s)
}

func (s *streamState) FindSession(_ context.Context, creatorID, id string) (planning.SessionRecord, error) {
	if creatorID != linhID || id != sessionID {
		return planning.SessionRecord{}, planning.ErrSessionNotFound
	}
	return planning.SessionRecord{ID: id, CreatorID: creatorID, Mode: planning.AgentMode}, nil
}

func (s *streamState) FindAgentRun(ctx context.Context, _, _, runID string) (planning.AgentAdmissionResult, error) {
	s.mu.Lock()
	during := s.duringRead
	s.duringRead = nil
	s.mu.Unlock()
	if during != nil {
		during()
		<-ctx.Done()
		return planning.AgentAdmissionResult{}, ctx.Err()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if runID != streamRunID {
		return planning.AgentAdmissionResult{}, planning.ErrAgentRunNotFound
	}
	return s.run, s.runErr
}

func (s *streamState) FindCurrentAuthority(_ context.Context, id string) (accounts.Authority, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	authority := s.accounts[id]
	if id == linhID && s.afterAdmission != nil {
		s.accounts[id], s.afterAdmission = *s.afterAdmission, nil
	}
	return authority, nil
}

func (s *streamState) ConfirmAgentSelection(context.Context, planning.AgentConfirmationCommand) (planning.AgentAdmissionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.confirmations++
	return s.run, nil
}

// streamRig is the run, stream and confirmation routes over one streamState.
// It must be built inside a synctest bubble.
type streamRig struct {
	router  *gin.Engine
	tokens  accounts.AccessTokens
	state   *streamState
	signals *countingSignals
}

func newStreamRig() *streamRig { return newBoundedStreamRig(AgentStreamBounds{}) }

func newBoundedStreamRig(bounds AgentStreamBounds) *streamRig {
	return newMeteredStreamRig(bounds, AgentReadMetrics{})
}

func newMeteredStreamRig(bounds AgentStreamBounds, metrics AgentReadMetrics) *streamRig {
	gin.SetMode(gin.TestMode)
	state := &streamState{
		run: planning.AgentAdmissionResult{
			RunID: streamRunID, State: "processing", Stage: "proposal", InputRevision: 1, ProgressRevision: 1,
		},
		accounts: map[string]accounts.Authority{
			linhID:  member("active", "member"),
			otherID: {AccountID: otherID, Role: "member", Status: "active", AuthVersion: 1},
		},
	}
	r := &streamRig{
		router: httpapi.NewRouter(""), state: state, signals: &countingSignals{AgentProgressSignals: &planning.AgentProgressSignals{}},
		tokens: accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32)),
	}
	snapshots := planning.AgentSnapshots{Sessions: state, Runs: state}
	RegisterRoutes(r.router, Services{
		Authorization:      accounts.Authorization{Tokens: r.tokens, Store: state},
		AgentSnapshots:     &snapshots,
		AgentConfirmations: &planning.AgentConfirmations{Runs: snapshots, Store: state, Now: time.Now},
		AgentProgress:      &planning.AgentProgressFollower{Snapshots: snapshots, Signals: r.signals, Now: time.Now},
		AgentStreams:       bounds,
		AgentReadMetrics:   metrics,
	})
	return r
}

func (r *streamRig) token(t *testing.T, account string, issued time.Time) string {
	t.Helper()
	raw, err := r.tokens.Issue(account, 1, issued)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// openRequest is a request being served in the background.
type openRequest struct {
	response *streamRecorder
	done     chan struct{}
	cancel   context.CancelFunc
}

func (o openRequest) finished() bool {
	select {
	case <-o.done:
		return true
	default:
		return false
	}
}

// open sends the request and waits until the server is idle or has answered.
func (r *streamRig) open(t *testing.T, method, path, token, body string) openRequest {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	request := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
	request.Header.Set("Accept-Language", "en")
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	opened := openRequest{response: &streamRecorder{header: http.Header{}}, done: make(chan struct{}), cancel: cancel}
	go func() {
		defer close(opened.done)
		r.router.ServeHTTP(opened.response, request)
	}()
	synctest.Wait()
	return opened
}

// snapshotEvent is the event that must carry what the snapshot read returns now.
func (r *streamRig) snapshotEvent(t *testing.T, token, id string) string {
	t.Helper()
	read := r.open(t, http.MethodGet, runPath, token, "")
	if read.response.status != http.StatusOK {
		t.Fatalf("snapshot read status = %d; body %s", read.response.status, read.response.body())
	}
	return "id: " + id + "\nevent: progress\ndata: " + read.response.body() + "\n\n"
}

// save stores a change and signals it, then waits for the server.
func (r *streamRig) save(revision int64, state string) {
	r.state.change(func(s *streamState) { s.run.ProgressRevision, s.run.State = revision, state })
	r.signals.Publish(streamRunID)
	synctest.Wait()
}

func elapse(duration time.Duration) {
	time.Sleep(duration)
	synctest.Wait()
}

func requireStream(t *testing.T, stream openRequest) {
	t.Helper()
	response := stream.response
	if response.status != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", response.status, response.body())
	}
	if got := response.header.Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("Content-Type = %q, want text/event-stream", got)
	}
	if got := response.header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}

func requireReceived(t *testing.T, stream openRequest, want string) {
	t.Helper()
	if got := stream.response.received(); got != want {
		t.Errorf("received %q, want %q", got, want)
	}
}

// FEAT-006-T07.3-AC-01
func TestAgentProgressStreamSendsTheSnapshotThenLaterProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newStreamRig()
		token := r.token(t, linhID, time.Now())
		first := r.snapshotEvent(t, token, "1")

		stream := r.open(t, http.MethodGet, streamPath, token, "")

		requireStream(t, stream)
		requireReceived(t, stream, first)
		r.save(2, "processing")
		second := r.snapshotEvent(t, token, "2")
		requireReceived(t, stream, first+second)
		elapse(10 * time.Second)
		requireReceived(t, stream, first+second+heartbeat)
	})
}

// FEAT-006-T07.3-AC-01: the event data follows the requested language.
func TestAgentProgressStreamLocalizesTheEventData(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newStreamRig()
		outcome := "toolLimit"
		r.state.change(func(s *streamState) { s.run.State, s.run.OutcomeCode = "limited", &outcome })
		token := r.token(t, linhID, time.Now())
		want := r.snapshotEvent(t, token, "1")

		stream := r.open(t, http.MethodGet, streamPath, token, "")

		requireStream(t, stream)
		requireReceived(t, stream, want)
		if !strings.Contains(want, "reached a processing limit") {
			t.Fatalf("the fixture has no English outcome: %s", want)
		}
	})
}

// FEAT-006-T07.3-AC-02
func TestAgentProgressStreamDeniesBeforeTheFirstEvent(t *testing.T) {
	signedIn := func(account string) func(*testing.T, *streamRig) string {
		return func(t *testing.T, r *streamRig) string { return r.token(t, account, time.Now()) }
	}
	linh := signedIn(linhID)
	authority := func(status, role string, version int64) accounts.Authority {
		return accounts.Authority{AccountID: linhID, Role: role, Status: status, AuthVersion: version}
	}
	for name, tc := range map[string]struct {
		token  func(*testing.T, *streamRig) string
		change func(*streamState)
		path   string
		status int
		kind   string
	}{
		"no token":  {token: func(*testing.T, *streamRig) string { return "" }, status: 401, kind: "invalid-access-token"},
		"bad token": {token: func(*testing.T, *streamRig) string { return "not-a-token" }, status: 401, kind: "invalid-access-token"},
		"expired token": {token: func(t *testing.T, r *streamRig) string {
			return r.token(t, linhID, time.Now().Add(-accounts.AccessTokenLifetime-time.Second))
		}, status: 401, kind: "invalid-access-token"},
		"suspended account": {token: linh, status: 403, kind: "access-denied",
			change: func(s *streamState) { s.accounts[linhID] = authority("suspended", "member", 1) }},
		"business account": {token: linh, status: 403, kind: "access-denied",
			change: func(s *streamState) { s.accounts[linhID] = authority("active", "business", 1) }},
		"another member's session": {token: signedIn(otherID), status: 404, kind: "planning-session-not-found"},
		"run of a different session": {token: linh, status: 404, kind: "agent-run-not-found",
			path: sessionsPath + "/" + sessionID + "/agent-runs/" + otherRunID + "/events"},
		"suspended before the first read": {token: linh, status: 403, kind: "access-denied",
			change: func(s *streamState) { next := authority("suspended", "member", 1); s.afterAdmission = &next }},
		"ineligible before the first read": {token: linh, status: 403, kind: "access-denied",
			change: func(s *streamState) { next := authority("active", "business", 1); s.afterAdmission = &next }},
		"auth version changed before the first read": {token: linh, status: 401, kind: "invalid-access-token",
			change: func(s *streamState) { next := authority("active", "member", 2); s.afterAdmission = &next }},
		"run cannot be read": {token: linh, status: 500, kind: "internal-error",
			change: func(s *streamState) { s.runErr = errors.New("the database is down") }},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := newStreamRig()
				if tc.change != nil {
					r.state.change(tc.change)
				}
				path := tc.path
				if path == "" {
					path = streamPath
				}

				stream := r.open(t, http.MethodGet, path, tc.token(t, r), "")

				if !stream.finished() {
					t.Fatalf("the stream stayed open: %q", stream.response.received())
				}
				response, body := stream.response, stream.response.body()
				if response.status != tc.status {
					t.Errorf("status = %d, want %d; body %s", response.status, tc.status, body)
				}
				if got := response.header.Get("Content-Type"); got != "application/problem+json" {
					t.Errorf("Content-Type = %q, want application/problem+json", got)
				}
				if got := response.header.Get("Cache-Control"); got != "no-store" {
					t.Errorf("Cache-Control = %q, want no-store", got)
				}
				if want := `"type":"urn:tripmind:problem:` + tc.kind + `"`; !strings.Contains(body, want) {
					t.Errorf("body = %s, want %s", body, want)
				}
				for _, private := range []string{streamRunID, "progressRevision", "database", "event:"} {
					if strings.Contains(body, private) {
						t.Errorf("body reveals %q: %s", private, body)
					}
				}
				if got := response.header.Get("WWW-Authenticate"); tc.status == 401 && got != "Bearer" {
					t.Errorf("WWW-Authenticate = %q, want Bearer", got)
				}
			})
		})
	}
}

// requireDenied checks that the authority of the token can no longer read the
// run or confirm a selection, and that nothing was confirmed or changed.
func (r *streamRig) requireDenied(t *testing.T, token string, status int, revision int64) {
	t.Helper()
	read := r.open(t, http.MethodGet, runPath, token, "")
	confirm := r.open(t, http.MethodPost, runPath+"/confirmation", token, `{"selectionRevision":1}`)
	if read.response.status != status || confirm.response.status != status {
		t.Errorf("read = %d, confirmation = %d, want %d", read.response.status, confirm.response.status, status)
	}
	r.state.change(func(s *streamState) {
		if s.confirmations != 0 || s.run.ProgressRevision != revision || s.run.State != "processing" {
			t.Errorf("confirmations = %d, run = %+v", s.confirmations, s.run)
		}
	})
}

// FEAT-006-T07.3-AC-03
func TestAgentProgressStreamClosesWhenTheAccountIsSuspended(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newStreamRig()
		token := r.token(t, linhID, time.Now())
		stream := r.open(t, http.MethodGet, streamPath, token, "")
		requireStream(t, stream)
		sent := stream.response.received()

		r.state.change(func(s *streamState) {
			s.accounts[linhID] = accounts.Authority{AccountID: linhID, Role: "member", Status: "suspended", AuthVersion: 1}
		})
		r.save(2, "processing")

		if !stream.finished() {
			t.Fatal("the stream stayed open after the suspension")
		}
		if got := stream.response.body(); got != sent {
			t.Errorf("body = %q, want nothing after %q", got, sent)
		}
		r.requireDenied(t, token, http.StatusForbidden, 2)
	})
}

// FEAT-006-T07.3-AC-03
func TestAgentProgressStreamClosesWhenTheTokenExpires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newStreamRig()
		token := r.token(t, linhID, time.Now())
		stream := r.open(t, http.MethodGet, streamPath, token, "")
		requireStream(t, stream)

		elapse(accounts.AccessTokenLifetime - time.Second)
		if stream.finished() {
			t.Fatal("the stream ended before the token expired")
		}
		sent := stream.response.received()
		elapse(2 * time.Second)

		if !stream.finished() {
			t.Fatal("the stream stayed open after the token expired")
		}
		if got := stream.response.body(); got != sent || !strings.HasSuffix(sent, heartbeat) {
			t.Errorf("body = %q, want nothing after %q", got, sent)
		}
		r.requireDenied(t, token, http.StatusUnauthorized, 1)
	})
}

// A failure after the first event reaches only the log, which names the stored
// run whatever the case of the identifier in the path.
func TestAgentProgressStreamLogsTheRunThatFailed(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	defer slog.SetDefault(previous)

	synctest.Test(t, func(t *testing.T) {
		r := newStreamRig()
		path := sessionsPath + "/" + sessionID + "/agent-runs/" + strings.ToUpper(streamRunID) + "/events"
		stream := r.open(t, http.MethodGet, path, r.token(t, linhID, time.Now()), "")
		requireStream(t, stream)

		r.state.change(func(s *streamState) { s.runErr = errors.New("the database is down") })
		r.save(2, "processing")

		if !stream.finished() {
			t.Fatal("the stream stayed open")
		}
		for _, want := range []string{
			`"msg":"agent progress stream failed"`, `"run_id":"` + streamRunID + `"`, `"error":"the database is down"`,
		} {
			if !strings.Contains(logs.String(), want) {
				t.Errorf("logs = %s, want %s", logs.String(), want)
			}
		}
	})
}

// FEAT-006-T07.3-AC-04
func TestAgentProgressStreamEndsAfterAWaitingOrEndedSnapshot(t *testing.T) {
	for state, wire := range map[string]string{
		"awaiting_confirmation": "awaitingConfirmation", "completed": "completed",
		"limited": "limited", "failed": "failed", "cancelled": "cancelled",
	} {
		t.Run(state, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := newStreamRig()
				token := r.token(t, linhID, time.Now())
				stream := r.open(t, http.MethodGet, streamPath, token, "")
				requireStream(t, stream)
				first := stream.response.received()

				r.save(2, state)

				if !stream.finished() {
					t.Fatal("the stream stayed open")
				}
				want := first + r.snapshotEvent(t, token, "2")
				if got := stream.response.body(); got != want || !strings.Contains(got, `"state":"`+wire+`"`) {
					t.Errorf("body = %q, want %q", got, want)
				}
			})
		})
	}
}
