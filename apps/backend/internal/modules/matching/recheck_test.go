package matching_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

// scriptedScorer answers with a fixed score set after running a hook, which
// stands for what happens while the model call is in progress.
type scriptedScorer struct {
	during func()
	scores map[string]int
	err    error
}

func (s scriptedScorer) Score(context.Context, matching.ScoringRequest) (map[string]int, error) {
	if s.during != nil {
		s.during()
	}
	return s.scores, s.err
}

// TestCandidateServiceRechecksAfterScoring covers FEAT-015-T02.3-AC-1 and AC-2:
// omitted candidates are not replaced, the cursor still advances and a
// requester who lost eligibility receives no scores.
func TestCandidateServiceRechecksAfterScoring(t *testing.T) {
	t.Run("an ineligible candidate is omitted without backfill", func(t *testing.T) {
		store, limit := optedInStore(3), 2
		scorer := scriptedScorer{scores: map[string]int{"c1": 10, "c2": 20}, during: func() {
			store.ineligible = []string{store.candidates[0].MemberID}
		}}
		page, err := matching.CandidateService{Store: store, Scorer: scorer}.
			List(t.Context(), activeMember, matching.ListCandidatesQuery{Limit: &limit})
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Items) != 1 || page.Items[0].MemberID != store.candidates[1].MemberID || page.Items[0].MatchScore != 20 {
			t.Fatalf("items = %+v; want only the second candidate with its own score", page.Items)
		}
		if page.NextCursor == nil {
			t.Fatal("the cursor did not advance past the selected page")
		}
	})

	t.Run("an all-omitted page keeps its cursor", func(t *testing.T) {
		store, limit := optedInStore(2), 1
		scorer := scriptedScorer{scores: map[string]int{"c1": 10}, during: func() {
			store.ineligible = []string{store.candidates[0].MemberID}
		}}
		page, err := matching.CandidateService{Store: store, Scorer: scorer}.
			List(t.Context(), activeMember, matching.ListCandidatesQuery{Limit: &limit})
		if err != nil || page.Items == nil || len(page.Items) != 0 || page.NextCursor == nil {
			t.Fatalf("page = %+v, %v; want empty items and a cursor", page, err)
		}
	})

	for name, tt := range map[string]struct {
		change func(*matching.Requester)
		want   error
	}{
		"requester opts out":     {func(r *matching.Requester) { r.OptedInAt = nil }, matching.ErrConsentRequired},
		"requester is suspended": {func(r *matching.Requester) { r.Status = "suspended" }, matching.ErrAccessDenied},
		"requester clears tags":  {func(r *matching.Requester) { r.InterestTags = nil }, matching.ErrInterestsRequired},
	} {
		t.Run(name, func(t *testing.T) {
			store := optedInStore(1)
			scorer := scriptedScorer{scores: map[string]int{"c1": 10}, during: func() { tt.change(&store.requester) }}
			page, err := matching.CandidateService{Store: store, Scorer: scorer}.
				List(t.Context(), activeMember, matching.ListCandidatesQuery{})
			if !errors.Is(err, tt.want) || len(page.Items) != 0 || page.NextCursor != nil {
				t.Fatalf("page = %+v, %v; want %v and no scores", page, err, tt.want)
			}
		})
	}
}

// TestCandidateServiceValidatesScores covers FEAT-015-T02.3-AC-3 whatever the
// scorer implementation accepts.
func TestCandidateServiceValidatesScores(t *testing.T) {
	for name, scores := range map[string]map[string]int{
		"an extra label": {"c1": 1, "c2": 2, "c3": 3},
		"a wrong label":  {"c1": 1, "c9": 2},
		"a missing one":  {"c1": 1},
		"101":            {"c1": 101, "c2": 2},
		"minus one":      {"c1": 1, "c2": -1},
	} {
		t.Run(name, func(t *testing.T) {
			page, err := matching.CandidateService{Store: optedInStore(2), Scorer: scriptedScorer{scores: scores}}.
				List(t.Context(), activeMember, matching.ListCandidatesQuery{})
			if !errors.Is(err, matching.ErrScoringUnavailable) || len(page.Items) != 0 {
				t.Fatalf("page = %+v, %v; want ErrScoringUnavailable", page, err)
			}
		})
	}
	page, err := matching.CandidateService{Store: optedInStore(2), Scorer: scriptedScorer{scores: map[string]int{"c1": 0, "c2": 100}}}.
		List(t.Context(), activeMember, matching.ListCandidatesQuery{})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("bounds 0 and 100: page = %+v, %v", page, err)
	}
}

// gateScorer holds its first calls open until released and answers later ones
// at once, so a missing limit fails an assertion instead of hanging.
type gateScorer struct {
	hold    int
	entered chan struct{}
	release chan struct{}

	mu    sync.Mutex
	calls int
	fail  error
}

func newGateScorer(hold int) *gateScorer {
	return &gateScorer{hold: hold, entered: make(chan struct{}, hold), release: make(chan struct{})}
}

func (s *gateScorer) Score(_ context.Context, request matching.ScoringRequest) (map[string]int, error) {
	s.mu.Lock()
	s.calls++
	call, fail := s.calls, s.fail
	s.mu.Unlock()
	if call <= s.hold {
		s.entered <- struct{}{}
		select {
		case <-s.release:
		case <-time.After(5 * time.Second):
		}
	}
	if fail != nil {
		return nil, fail
	}
	scores := map[string]int{}
	for _, c := range request.Candidates {
		scores[c.Label] = 50
	}
	return scores, nil
}

func (s *gateScorer) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func await(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting")
	}
}

// TestCandidateServiceBoundsScoringCalls covers FEAT-015-T02.3-AC-4: a reached
// limit is refused at once, and only a scoring call holds a slot.
func TestCandidateServiceBoundsScoringCalls(t *testing.T) {
	scorer := newGateScorer(2)
	service := matching.CandidateService{Store: optedInStore(1), Scorer: scorer, Limit: matching.NewInFlightLimit(2)}
	list := func(s matching.CandidateService) error {
		_, err := s.List(t.Context(), activeMember, matching.ListCandidatesQuery{})
		return err
	}
	held := make(chan error, 2)
	for range 2 {
		go func() { held <- list(service) }()
		await(t, scorer.entered)
	}

	if err := list(service); !errors.Is(err, matching.ErrScoringBusy) || !errors.Is(err, matching.ErrScoringUnavailable) {
		t.Errorf("third call = %v; want ErrScoringBusy", err)
	}
	if got := scorer.count(); got != 2 {
		t.Errorf("scorer calls = %d; want 2", got)
	}
	empty := service
	empty.Store = optedInStore(0)
	if err := list(empty); err != nil {
		t.Errorf("an empty page needed a slot: %v", err)
	}
	optedOut := optedInStore(1)
	optedOut.requester.OptedInAt = nil
	rejected := service
	rejected.Store = optedOut
	if err := list(rejected); !errors.Is(err, matching.ErrConsentRequired) {
		t.Errorf("a rejected request needed a slot: %v", err)
	}

	close(scorer.release)
	for range 2 {
		if err := <-held; err != nil {
			t.Errorf("held call: %v", err)
		}
	}
	if err := list(service); err != nil {
		t.Errorf("after the slots freed: %v", err)
	}

	t.Run("a failed call frees its slot", func(t *testing.T) {
		failing := newGateScorer(0)
		failing.fail = errors.New("provider failed")
		one := matching.CandidateService{Store: optedInStore(1), Scorer: failing, Limit: matching.NewInFlightLimit(1)}
		for range 2 {
			if err := list(one); !errors.Is(err, matching.ErrScoringUnavailable) || errors.Is(err, matching.ErrScoringBusy) {
				t.Errorf("failing call = %v; want the scorer's own unavailability", err)
			}
		}
		failing.fail = nil // the scorer recovers
		if err := list(one); err != nil {
			t.Errorf("after recovery = %v; want scored candidates", err)
		}
		if got := failing.count(); got != 3 {
			t.Errorf("scorer calls = %d; want 3", got)
		}
	})
}

// TestCandidateServiceLogsOutcomeOnly covers FEAT-015-T02.3-AC-5: one record
// per request with the outcome, duration and returned count, and no content.
func TestCandidateServiceLogsOutcomeOnly(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	sentinelStore := func() *fakeCandidateStore {
		store := optedInStore(2)
		store.requester.InterestTags = []string{"SENTINEL-requester-tag"}
		for i := range store.candidates {
			store.candidates[i].DisplayName = "SENTINEL-name"
			store.candidates[i].Email = "sentinel@example.test"
			store.candidates[i].InterestTags = []string{"SENTINEL-candidate-tag"}
		}
		return store
	}
	scored := scriptedScorer{scores: map[string]int{"c1": 1, "c2": 2}}
	leaky := scriptedScorer{err: errors.New("SENTINEL-provider-text")}
	optingOut := sentinelStore()
	full := matching.NewInFlightLimit(0)
	zero := 0

	requests := []struct {
		service matching.CandidateService
		query   matching.ListCandidatesQuery
		outcome string
		count   float64
	}{
		{matching.CandidateService{Store: sentinelStore(), Scorer: scored}, matching.ListCandidatesQuery{}, "listed", 2},
		{matching.CandidateService{Store: sentinelStore(), Scorer: leaky}, matching.ListCandidatesQuery{}, "scoring_unavailable", 0},
		{matching.CandidateService{Store: sentinelStore(), Scorer: scored, Limit: full}, matching.ListCandidatesQuery{}, "limit_reached", 0},
		{matching.CandidateService{Store: optingOut, Scorer: scriptedScorer{scores: scored.scores, during: func() {
			optingOut.requester.OptedInAt = nil
		}}}, matching.ListCandidatesQuery{}, "consent_required", 0},
		{matching.CandidateService{Store: sentinelStore(), Scorer: scored}, matching.ListCandidatesQuery{Limit: &zero}, "invalid_query", 0},
	}
	for _, request := range requests {
		request.service.Logger = logger
		_, _ = request.service.List(t.Context(), activeMember, request.query)
	}

	if strings.Contains(strings.ToLower(logs.String()), "sentinel") || strings.Contains(logs.String(), requesterID) {
		t.Errorf("logs contain request content: %s", logs.String())
	}
	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if len(lines) != len(requests) {
		t.Fatalf("log records = %d, want %d: %s", len(lines), len(requests), logs.String())
	}
	allowed := []string{"candidates", "durationMs", "level", "msg", "outcome", "time"}
	for i, line := range lines {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatal(err)
		}
		if record["outcome"] != requests[i].outcome || record["candidates"] != requests[i].count {
			t.Errorf("record %d = %v; want outcome %s, candidates %v", i, record, requests[i].outcome, requests[i].count)
		}
		if _, ok := record["durationMs"].(float64); !ok {
			t.Errorf("record %d has no duration", i)
		}
		for name := range record {
			if !slices.Contains(allowed, name) {
				t.Errorf("record %d has field %q", i, name)
			}
		}
	}
}
