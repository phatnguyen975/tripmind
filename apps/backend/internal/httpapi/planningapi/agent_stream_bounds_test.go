package planningapi

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// countingSignals counts the subscriptions that have not been released.
type countingSignals struct {
	*planning.AgentProgressSignals
	open atomic.Int32
}

func (s *countingSignals) Subscribe(runID string) (<-chan struct{}, func()) {
	wake, release := s.AgentProgressSignals.Subscribe(runID)
	s.open.Add(1)
	return wake, func() {
		release()
		s.open.Add(-1)
	}
}

func (r *streamRig) requireSubscriptions(t *testing.T, want int32) {
	t.Helper()
	if got := r.signals.open.Load(); got != want {
		t.Errorf("open subscriptions = %d, want %d", got, want)
	}
}

func (r *streamRig) stream(t *testing.T, token string) openRequest {
	t.Helper()
	return r.open(t, http.MethodGet, streamPath, token, "")
}

func requireUnavailable(t *testing.T, refused openRequest) {
	t.Helper()
	if !refused.finished() {
		t.Errorf("the stream was admitted: %q", refused.response.received())
		return
	}
	response, body := refused.response, refused.response.body()
	if response.status != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503; body %s", response.status, body)
	}
	for name, want := range map[string]string{
		"Content-Type": "application/problem+json", "Cache-Control": "no-store", "Retry-After": "5",
	} {
		if got := response.header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	for _, want := range []string{
		`"type":"urn:tripmind:problem:agent-stream-unavailable"`,
		`"title":"Progress stream unavailable"`,
		`"detail":"Read the latest run status and try streaming again later."`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body = %s, want %s", body, want)
		}
	}
}

// FEAT-006-T07.4-AC-01
func TestAgentProgressStreamRefusesOneBeyondItsCapacity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newBoundedStreamRig(AgentStreamBounds{Capacity: 2})
		token := r.token(t, linhID, time.Now())
		first, second := r.stream(t, token), r.stream(t, token)
		requireStream(t, first)
		requireStream(t, second)
		r.save(2, "processing")

		requireUnavailable(t, r.stream(t, token))

		read := r.open(t, http.MethodGet, runPath, token, "")
		if read.response.status != http.StatusOK || !strings.Contains(read.response.body(), `"progressRevision":2`) {
			t.Errorf("snapshot read = %d %s", read.response.status, read.response.body())
		}
		if first.finished() || second.finished() {
			t.Error("a refusal ended an open stream")
		}
		r.requireSubscriptions(t, 2)
	})
}

// FEAT-006-T07.4-AC-01: the approved limit of one process.
func TestAgentProgressStreamAllows64StreamsByDefault(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newStreamRig()
		token := r.token(t, linhID, time.Now())
		for range 64 {
			requireStream(t, r.stream(t, token))
		}

		requireUnavailable(t, r.stream(t, token))

		r.requireSubscriptions(t, 64)
	})
}

// FEAT-006-T07.4-AC-01 and AC-02
func TestAgentProgressStreamFreesItsSlotWhenItEnds(t *testing.T) {
	suspend := func(status string) func(*streamState) {
		return func(s *streamState) {
			s.accounts[linhID] = accounts.Authority{AccountID: linhID, Role: "member", Status: status, AuthVersion: 1}
		}
	}
	for name, end := range map[string]func(*streamRig, openRequest){
		"the run settles": func(r *streamRig, _ openRequest) { r.save(2, "completed") },
		"access is lost": func(r *streamRig, _ openRequest) {
			r.state.change(suspend("suspended"))
			r.save(2, "processing")
			r.state.change(suspend("active"))
		},
		"the request is cancelled": func(_ *streamRig, stream openRequest) {
			stream.cancel()
			synctest.Wait()
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := newBoundedStreamRig(AgentStreamBounds{Capacity: 1})
				token := r.token(t, linhID, time.Now())
				stream := r.stream(t, token)
				requireStream(t, stream)
				requireUnavailable(t, r.stream(t, token))

				end(r, stream)

				if !stream.finished() {
					t.Fatal("the stream stayed open")
				}
				r.requireSubscriptions(t, 0)
				requireStream(t, r.stream(t, token))
			})
		})
	}
}

// FEAT-006-T07.4-AC-01
func TestAgentProgressStreamFreesItsSlotWhenTheReadRefuses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newBoundedStreamRig(AgentStreamBounds{Capacity: 1})
		token := r.token(t, linhID, time.Now())
		missing := r.open(t, http.MethodGet, sessionsPath+"/"+sessionID+"/agent-runs/"+otherRunID+"/events", token, "")
		if missing.response.status != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", missing.response.status)
		}

		requireStream(t, r.stream(t, token))

		requireUnavailable(t, r.stream(t, token))
		r.requireSubscriptions(t, 1)
	})
}

// pipeListener hands net/http the server side of in-memory connections, whose
// writes block until the other side reads.
type pipeListener struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.conns:
		return conn, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *pipeListener) Addr() net.Addr { return &net.UnixAddr{Name: "pipe"} }

// liveStream is a stream served by net/http to a client that reads only when
// the test does.
type liveStream struct {
	client net.Conn
	body   *bufio.Reader
}

// connect opens a stream on a real server and reads its first event.
func (r *streamRig) connect(t *testing.T, token string) liveStream {
	t.Helper()
	listener := &pipeListener{conns: make(chan net.Conn), closed: make(chan struct{})}
	server := &http.Server{Handler: r.router}
	go func() { _ = server.Serve(listener) }()
	client, peer := net.Pipe()
	t.Cleanup(func() {
		_ = client.Close()
		_ = server.Close()
	})
	listener.conns <- peer

	if _, err := fmt.Fprintf(client, "GET %s HTTP/1.1\r\nHost: api.test\r\nAuthorization: Bearer %s\r\n\r\n", streamPath, token); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(client), nil)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	stream := liveStream{client: client, body: bufio.NewReader(response.Body)}
	for line := ""; line != "\n"; {
		if line, err = stream.body.ReadString('\n'); err != nil {
			t.Fatal(err)
		}
	}
	synctest.Wait()
	return stream
}

// FEAT-006-T07.4-AC-02
func TestAgentProgressStreamDisconnectsAReaderThatStopsReading(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newBoundedStreamRig(AgentStreamBounds{Capacity: 1})
		token := r.token(t, linhID, time.Now())
		r.connect(t, token)

		// The client reads no more. The heartbeat at 10s blocks, and its
		// write deadline passes 10s later.
		elapse(19 * time.Second)
		r.requireSubscriptions(t, 1)
		requireUnavailable(t, r.stream(t, token))
		elapse(2 * time.Second)

		r.requireSubscriptions(t, 0)
		requireStream(t, r.stream(t, token))
	})
}

// FEAT-006-T07.4-AC-02
func TestAgentProgressStreamEndsWhenTheClientDisconnects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newBoundedStreamRig(AgentStreamBounds{Capacity: 1})
		token := r.token(t, linhID, time.Now())
		stream := r.connect(t, token)
		requireUnavailable(t, r.stream(t, token))

		if err := stream.client.Close(); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()

		r.requireSubscriptions(t, 0)
		requireStream(t, r.stream(t, token))
	})
}

// FEAT-006-T07.4-AC-02
func TestAgentProgressStreamEndsWhenTheServerShutsDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shutdown, stop := context.WithCancel(context.Background())
		defer stop()
		r := newBoundedStreamRig(AgentStreamBounds{Shutdown: shutdown, WriteTimeout: time.Second})
		token := r.token(t, linhID, time.Now())
		stream := r.connect(t, token)
		// The deadline of the last write has passed by now, and the end of the
		// response still has to reach the client.
		elapse(5 * time.Second)

		stop()
		synctest.Wait()
		stopped := time.Now()
		rest, err := io.ReadAll(stream.body)

		if err != nil || len(rest) != 0 || time.Since(stopped) != 0 {
			t.Errorf("after shutdown: read %q, error %v, after %s; want a clean end at once", rest, err, time.Since(stopped))
		}
		r.requireSubscriptions(t, 0)
		requireUnavailable(t, r.stream(t, token))
	})
}

// FEAT-006-T07.4-AC-02: a stream that has sent nothing yet can still answer.
func TestAgentProgressStreamRefusesWhenShutdownInterruptsItsFirstRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shutdown, stop := context.WithCancel(context.Background())
		defer stop()
		r := newBoundedStreamRig(AgentStreamBounds{Shutdown: shutdown})
		r.state.change(func(s *streamState) { s.duringRead = stop })

		refused := r.stream(t, r.token(t, linhID, time.Now()))

		requireUnavailable(t, refused)
		r.requireSubscriptions(t, 0)
	})
}
