package planning

import "sync"

// AgentProgressSignals tells the followers of a run, within this process, that
// its saved progress changed. A wake carries no state: the follower rereads the
// snapshot. The zero value is ready to use.
type AgentProgressSignals struct {
	mu        sync.Mutex
	followers map[string]map[chan struct{}]struct{}
}

// Subscribe follows one run. The channel receives a wake for publications made
// from now on, and publications it has not read yet leave one wake pending. The
// caller must call release when it stops following; the channel stays open.
func (s *AgentProgressSignals) Subscribe(runID string) (wake <-chan struct{}, release func()) {
	follower := make(chan struct{}, 1)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.followers == nil {
		s.followers = map[string]map[chan struct{}]struct{}{}
	}
	if s.followers[runID] == nil {
		s.followers[runID] = map[chan struct{}]struct{}{}
	}
	s.followers[runID][follower] = struct{}{}

	return follower, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.followers[runID], follower)
		if len(s.followers[runID]) == 0 {
			delete(s.followers, runID)
		}
	}
}

// Publish wakes every follower of the run without waiting for any of them, so
// it can serve as AgentStageRunner.Notify.
func (s *AgentProgressSignals) Publish(runID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for follower := range s.followers[runID] {
		select {
		case follower <- struct{}{}:
		default:
		}
	}
}
