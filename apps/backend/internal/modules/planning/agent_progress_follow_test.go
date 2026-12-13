package planning

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

const (
	followSessionID = "3f0c8a52-6d1e-4b7a-9c31-2a5e7d90b4f1"
	followRunID     = "125c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13"
	followGroupID   = "7b0d6a5e-3f4a-4a31-9d3a-0c3b6d2f9e11"
)

var (
	errFollowExpired   = errors.New("the token has expired")
	errFollowSuspended = errors.New("the account is suspended")
	errFollowStale     = errors.New("the auth version changed")
)

// followedRun is one creator's session and run under controlled saved state and
// authority. The embedded session store is nil, so every other session
// operation, which includes every write, panics.
type followedRun struct {
	SessionStore
	signals AgentProgressSignals
	// mu guards run, which a test may change while only a timer wakes the
	// follower.
	mu sync.Mutex

	run                           AgentAdmissionResult
	actor                         Actor
	accessErr, sessionErr, runErr error
	// groupID, when set, makes the session a group session, whose group is
	// readable until groupErr is set.
	groupID                string
	groupErr               error
	emitErr                error
	expiresAfter, interval time.Duration
	duringNextRead         func()

	start  time.Time
	calls  []string
	events []string
	cancel context.CancelFunc
	done   chan error
}

func newFollowedRun() *followedRun {
	return &followedRun{
		run:   AgentAdmissionResult{RunID: followRunID, State: "processing", ProgressRevision: 1},
		actor: Actor{AccountID: "linh", Role: "member", Status: "active"},
	}
}

func (f *followedRun) FindSession(_ context.Context, creatorID, sessionID string) (SessionRecord, error) {
	session := SessionRecord{ID: sessionID, CreatorID: creatorID, Mode: AgentMode}
	if f.groupID != "" {
		session.GroupID = &f.groupID
	}
	return session, f.sessionErr
}

// Read is the group source of a group session.
func (f *followedRun) Read(context.Context, Actor, string) (GroupInputs, error) {
	return GroupInputs{}, f.groupErr
}

func (f *followedRun) FindAgentRun(context.Context, string, string, string) (AgentAdmissionResult, error) {
	f.calls = append(f.calls, "read")
	f.mu.Lock()
	run := f.run
	f.mu.Unlock()
	if during := f.duringNextRead; during != nil {
		f.duringNextRead = nil
		during()
	}
	return run, f.runErr
}

func (f *followedRun) Subscribe(runID string) (<-chan struct{}, func()) {
	f.calls = append(f.calls, "subscribe "+runID)
	wake, release := f.signals.Subscribe(runID)
	return wake, func() {
		f.calls = append(f.calls, "release")
		release()
	}
}

func (f *followedRun) access(_ context.Context, now time.Time) (Actor, error) {
	after := now.Sub(f.start)
	f.calls = append(f.calls, fmt.Sprintf("access @%s", after))
	if f.expiresAfter > 0 && after >= f.expiresAfter {
		return Actor{}, errFollowExpired
	}
	return f.actor, f.accessErr
}

func (f *followedRun) emit(event AgentFollowEvent) error {
	line := "heartbeat"
	if event.Snapshot != nil {
		line = fmt.Sprintf("revision %d", event.Snapshot.ProgressRevision)
	}
	f.events = append(f.events, fmt.Sprintf("%s @%s", line, time.Since(f.start)))
	return f.emitErr
}

func (f *followedRun) follower() AgentProgressFollower {
	return AgentProgressFollower{
		Snapshots: AgentSnapshots{Sessions: f, Groups: f, Runs: f}, Signals: f,
		Access: f.access, Now: time.Now, Interval: f.interval,
	}
}

// follow starts following in the test's bubble and waits for it to settle.
func (f *followedRun) follow(t *testing.T, runID string) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	f.start, f.cancel, f.done = time.Now(), cancel, make(chan error, 1)
	follower := f.follower()
	go func() { f.done <- follower.Follow(ctx, followSessionID, runID, f.emit) }()
	synctest.Wait()
}

// store saves a change without signalling it.
func (f *followedRun) store(revision int64, state string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.run.ProgressRevision, f.run.State = revision, state
}

// save stores a change, signals it and waits for the follower to settle.
func (f *followedRun) save(revision int64, state string) {
	f.store(revision, state)
	f.signals.Publish(followRunID)
	synctest.Wait()
}

func advance(duration time.Duration) {
	time.Sleep(duration)
	synctest.Wait()
}

func (f *followedRun) emitted(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(f.events, want) {
		t.Errorf("emissions = %q, want %q", f.events, want)
	}
}

// ended checks that following returned the error and released its subscription.
func (f *followedRun) ended(t *testing.T, want error) {
	t.Helper()
	select {
	case err := <-f.done:
		if !errors.Is(err, want) {
			t.Errorf("following ended with %v, want %v", err, want)
		}
	default:
		t.Error("following has not ended")
		return
	}
	if !slices.Contains(f.calls, "release") || len(f.signals.followers) != 0 {
		t.Errorf("the subscription was not released, calls = %q", f.calls)
	}
}

// onFakeClock runs a test on a fake clock.
func onFakeClock(t *testing.T, body func(*testing.T, *followedRun)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) { body(t, newFollowedRun()) })
}

func TestAgentFollowSubscribesBeforeItReadsTheLatestSnapshot(t *testing.T) {
	onFakeClock(t, func(t *testing.T, f *followedRun) {
		f.run.ProgressRevision = 7
		f.follow(t, strings.ToUpper(followRunID))

		f.emitted(t, "revision 7 @0s")
		want := []string{"subscribe " + followRunID, "access @0s", "read"}
		if !slices.Equal(f.calls, want) {
			t.Errorf("calls = %q, want %q", f.calls, want)
		}
	})
}

func TestAgentFollowKeepsAChangeSavedDuringItsFirstRead(t *testing.T) {
	onFakeClock(t, func(t *testing.T, f *followedRun) {
		f.duringNextRead = func() {
			f.run.ProgressRevision = 2
			f.signals.Publish(followRunID)
		}
		f.follow(t, followRunID)

		f.emitted(t, "revision 1 @0s", "revision 2 @0s")
	})
}

func TestAgentFollowEmitsOnlyNewerRevisions(t *testing.T) {
	onFakeClock(t, func(t *testing.T, f *followedRun) {
		f.follow(t, followRunID)
		f.save(2, "processing")
		f.save(2, "processing")
		f.store(3, "processing") // Not signalled, so 4 covers it.
		f.save(4, "processing")
		f.save(3, "processing")

		f.emitted(t, "revision 1 @0s", "revision 2 @0s", "heartbeat @0s", "revision 4 @0s", "heartbeat @0s")
	})
}

func TestAgentFollowNeverLeavesMoreThanTheIntervalBetweenEmissions(t *testing.T) {
	onFakeClock(t, func(t *testing.T, f *followedRun) {
		f.follow(t, followRunID)
		advance(25 * time.Second)
		f.save(1, "processing")
		advance(10 * time.Second)
		f.store(2, "processing") // Not signalled.
		advance(10 * time.Second)

		f.emitted(t, "revision 1 @0s", "heartbeat @10s", "heartbeat @20s",
			"heartbeat @25s", "heartbeat @35s", "revision 2 @45s")
	})
}

func TestAgentFollowUsesTheIntervalItIsGiven(t *testing.T) {
	onFakeClock(t, func(t *testing.T, f *followedRun) {
		f.interval = 3 * time.Second
		f.follow(t, followRunID)
		advance(6 * time.Second)

		f.emitted(t, "revision 1 @0s", "heartbeat @3s", "heartbeat @6s")
	})
}

func TestAgentFollowAuthenticatesBeforeEveryHeartbeatAndEndsOnExpiry(t *testing.T) {
	onFakeClock(t, func(t *testing.T, f *followedRun) {
		f.expiresAfter = 15 * time.Second
		f.follow(t, followRunID)
		advance(30 * time.Second)

		f.emitted(t, "revision 1 @0s", "heartbeat @10s")
		f.ended(t, errFollowExpired)
		want := []string{"subscribe " + followRunID, "access @0s", "read", "access @10s", "read", "access @20s", "release"}
		if !slices.Equal(f.calls, want) {
			t.Errorf("calls = %q, want %q", f.calls, want)
		}
	})
}

func TestAgentFollowEndsWithoutEmittingWhenAccessIsLost(t *testing.T) {
	for name, lose := range map[string]struct {
		change func(*followedRun)
		want   error
	}{
		"account suspended":    {func(f *followedRun) { f.accessErr = errFollowSuspended }, errFollowSuspended},
		"auth version changed": {func(f *followedRun) { f.accessErr = errFollowStale }, errFollowStale},
		"account ineligible":   {func(f *followedRun) { f.actor.Status = "suspended" }, ErrAccessDenied},
		"session not owned":    {func(f *followedRun) { f.sessionErr = ErrSessionNotFound }, ErrSessionNotFound},
		"run not owned":        {func(f *followedRun) { f.runErr = ErrAgentRunNotFound }, ErrAgentRunNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			onFakeClock(t, func(t *testing.T, f *followedRun) {
				f.follow(t, followRunID)
				lose.change(f)
				f.save(2, "processing")

				f.emitted(t, "revision 1 @0s")
				f.ended(t, lose.want)
			})
		})
	}
}

func TestAgentFollowEndsWhenTheCreatorLosesGroupAccess(t *testing.T) {
	onFakeClock(t, func(t *testing.T, f *followedRun) {
		f.groupID = followGroupID
		f.follow(t, followRunID)
		f.groupErr = ErrGroupNotFound
		f.save(2, "processing")

		f.emitted(t, "revision 1 @0s")
		f.ended(t, ErrSessionNotFound)
	})
}

func TestAgentFollowEmitsNothingWhenTheFirstCheckFails(t *testing.T) {
	onFakeClock(t, func(t *testing.T, f *followedRun) {
		f.accessErr = errFollowSuspended
		f.follow(t, followRunID)

		f.emitted(t)
		f.ended(t, errFollowSuspended)
	})
}

func TestAgentFollowEndsAfterAWaitingOrEndedSnapshot(t *testing.T) {
	for _, state := range []string{"awaiting_confirmation", "completed", "limited", "failed", "cancelled"} {
		t.Run(state+" reached while following", func(t *testing.T) {
			onFakeClock(t, func(t *testing.T, f *followedRun) {
				f.follow(t, followRunID)
				f.save(2, state)

				f.emitted(t, "revision 1 @0s", "revision 2 @0s")
				f.ended(t, nil)
			})
		})
		t.Run(state+" already saved", func(t *testing.T) {
			onFakeClock(t, func(t *testing.T, f *followedRun) {
				f.run.State = state
				f.follow(t, followRunID)

				f.emitted(t, "revision 1 @0s")
				f.ended(t, nil)
			})
		})
	}
}

func TestAgentFollowEndsWhenItsContextIsCancelled(t *testing.T) {
	onFakeClock(t, func(t *testing.T, f *followedRun) {
		f.follow(t, followRunID)
		f.cancel()
		synctest.Wait()

		f.emitted(t, "revision 1 @0s")
		f.ended(t, context.Canceled)
	})
}

func TestAgentFollowEndsWhenAnEmissionFails(t *testing.T) {
	onFakeClock(t, func(t *testing.T, f *followedRun) {
		f.emitErr = errors.New("the client is gone")
		f.follow(t, followRunID)

		f.emitted(t, "revision 1 @0s")
		f.ended(t, f.emitErr)
	})
}

func TestAgentFollowRefusesAMalformedRunAsTheSnapshotReadDoes(t *testing.T) {
	for name, check := range map[string]struct {
		sessionErr, want error
	}{
		"own session":       {nil, ErrAgentRunNotFound},
		"another's session": {ErrSessionNotFound, ErrSessionNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			onFakeClock(t, func(t *testing.T, f *followedRun) {
				f.sessionErr = check.sessionErr
				f.follow(t, "not-a-run")

				f.emitted(t)
				f.ended(t, check.want)
			})
		})
	}
}
