package planning

import (
	"strconv"
	"sync"
	"testing"
	"time"
)

// woken takes a pending wake without waiting. Publish delivers before it
// returns, so an absent wake here will not arrive later.
func woken(wake <-chan struct{}) bool {
	select {
	case <-wake:
		return true
	default:
		return false
	}
}

func TestAgentProgressSignalsWakeOnlyThePublishedRunsFollowers(t *testing.T) {
	var signals AgentProgressSignals
	first, releaseFirst := signals.Subscribe("run-a")
	defer releaseFirst()
	second, releaseSecond := signals.Subscribe("run-a")
	defer releaseSecond()
	other, releaseOther := signals.Subscribe("run-b")
	defer releaseOther()

	signals.Publish("run-b")
	if woken(first) || woken(second) {
		t.Error("a publication for another run woke a follower")
	}
	if !woken(other) {
		t.Error("the published run's follower was not woken")
	}

	signals.Publish("run-a")
	if !woken(first) || !woken(second) {
		t.Error("not every follower of the published run was woken")
	}
	if woken(other) {
		t.Error("a publication for another run woke a follower")
	}
}

func TestAgentProgressSignalsDoNotWakeForAnEarlierPublication(t *testing.T) {
	var signals AgentProgressSignals
	signals.Publish("run-a")
	wake, release := signals.Subscribe("run-a")
	defer release()

	if woken(wake) {
		t.Error("a publication made before subscribing woke the follower")
	}
	signals.Publish("run-a")
	if !woken(wake) {
		t.Error("a later publication did not wake the follower")
	}
}

func TestAgentProgressSignalsCoalesceForAFollowerThatIsNotReading(t *testing.T) {
	var signals AgentProgressSignals
	wake, release := signals.Subscribe("run-a")
	defer release()

	published := make(chan struct{})
	go func() {
		defer close(published)
		for range 100 {
			signals.Publish("run-a")
		}
	}()
	select {
	case <-published:
	case <-time.After(5 * time.Second):
		t.Fatal("publishing blocked on a follower that is not reading")
	}

	if !woken(wake) {
		t.Fatal("the follower has no pending wake")
	}
	if woken(wake) {
		t.Error("repeated publications left more than one pending wake")
	}
}

func TestAgentProgressSignalsReleaseAFollower(t *testing.T) {
	var signals AgentProgressSignals
	kept, releaseKept := signals.Subscribe("run-a")
	released, release := signals.Subscribe("run-a")
	release()
	release()

	signals.Publish("run-a")
	if !woken(kept) {
		t.Error("releasing one follower stopped another from being woken")
	}
	if woken(released) {
		t.Error("a publication reached a released follower")
	}

	releaseKept()
	if len(signals.followers) != 0 {
		t.Errorf("runs still held after every follower left = %d, want 0", len(signals.followers))
	}
}

func TestAgentProgressSignalsAllowConcurrentUse(t *testing.T) {
	var signals AgentProgressSignals
	var work sync.WaitGroup
	for i := range 50 {
		// Two followers share each run, so releases overlap on one entry.
		runID := "run-" + strconv.Itoa(i/2)
		work.Go(func() {
			wake, release := signals.Subscribe(runID)
			defer release()
			signals.Publish(runID)
			// Only this goroutine reads wake, so its own publication leaves
			// one pending whatever else is published meanwhile.
			if !woken(wake) {
				t.Errorf("the follower of %s was not woken", runID)
			}
		})
		work.Go(func() { signals.Publish(runID) })
	}
	work.Wait()

	if len(signals.followers) != 0 {
		t.Errorf("runs still held after every follower left = %d, want 0", len(signals.followers))
	}
}
