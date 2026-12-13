package planning

import (
	"cmp"
	"context"
	"errors"
	"time"
)

// agentFollowInterval is the longest a follower waits before it rereads a run,
// within the 15 seconds the stream contract allows between heartbeats.
const agentFollowInterval = 10 * time.Second

// AgentProgressSubscriber wakes a follower when a run's saved progress changes.
// AgentProgressSignals implements it.
type AgentProgressSubscriber interface {
	Subscribe(runID string) (wake <-chan struct{}, release func())
}

// AgentFollowEvent is one emission of a follower: a saved snapshot, or a
// heartbeat when Snapshot is nil.
type AgentFollowEvent struct {
	Snapshot *AgentAdmissionResult
}

// AgentProgressFollower follows one run's saved progress for its creator. It
// starts no run and writes nothing.
type AgentProgressFollower struct {
	Snapshots AgentSnapshots
	Signals   AgentProgressSubscriber
	// Access authenticates the follower's access token at a moment and returns
	// the account's current authority.
	Access func(ctx context.Context, now time.Time) (Actor, error)
	Now    func() time.Time
	// Interval is the longest gap between two emissions; zero means 10 seconds.
	Interval time.Duration
}

// Follow emits the run's latest saved snapshot, then each newer revision it
// finds, and a heartbeat when it finds none. A revision saved between two reads
// may be skipped for a later one. Access is checked before every emission.
//
// It returns nil after emitting a snapshot in which the run awaits confirmation
// or has ended. Otherwise it returns what stopped it: the error of Access, of
// the snapshot read, of emit or of ctx. An error before the first emission
// leaves the caller free to answer with it.
func (f AgentProgressFollower) Follow(ctx context.Context, sessionID, runID string, emit func(AgentFollowEvent) error) error {
	if f.Signals == nil || f.Access == nil || f.Now == nil {
		return errors.New("agent progress follower is not configured")
	}

	// Subscribing before the first read keeps a change saved between the two.
	// A malformed run ID wakes nothing and is refused by that read.
	key, _ := canonicalSessionID(runID)
	wake, release := f.Signals.Subscribe(key)
	defer release()

	interval := cmp.Or(f.Interval, agentFollowInterval)
	tick := time.NewTimer(interval)
	defer tick.Stop()

	var sent int64
	for first := true; ; first = false {
		actor, err := f.Access(ctx, f.Now())
		if err != nil {
			return err
		}
		run, err := f.Snapshots.Get(ctx, actor, sessionID, runID)
		if err != nil {
			return err
		}

		var event AgentFollowEvent
		if first || run.ProgressRevision > sent {
			event.Snapshot, sent = &run, run.ProgressRevision
		}
		if err := emit(event); err != nil {
			return err
		}
		if event.Snapshot != nil && agentRunAtRest(run.State) {
			return nil
		}

		tick.Reset(interval)
		select {
		case <-ctx.Done():
		case <-wake:
		case <-tick.C:
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}

// agentRunAtRest reports whether no more progress is coming on its own: the run
// awaits its creator's confirmation or has ended.
func agentRunAtRest(state string) bool {
	switch state {
	case "awaiting_confirmation", "completed", "limited", "failed", "cancelled":
		return true
	}
	return false
}
