package matching_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

const requesterID = "00000000-0000-0000-0000-0000000000a1"

type fakeCandidateStore struct {
	requester  matching.Requester
	candidates []matching.Candidate
	filters    []matching.CandidateFilter
	ineligible []string
}

func (s *fakeCandidateStore) RecheckEligibleCandidates(_ context.Context, _ string, ids []string) ([]string, error) {
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return slices.Contains(s.ineligible, id) }), nil
}

func (s *fakeCandidateStore) ReadRequester(context.Context, string) (matching.Requester, error) {
	return s.requester, nil
}

func (s *fakeCandidateStore) ListEligibleCandidates(_ context.Context, _ string, filter matching.CandidateFilter) ([]matching.Candidate, error) {
	s.filters = append(s.filters, filter)
	return s.candidates[:min(filter.Limit, len(s.candidates))], nil
}

// fakeScorer scores every label with the current value and records each request.
type fakeScorer struct {
	score    int
	err      error
	omit     string
	requests []matching.ScoringRequest
}

func (s *fakeScorer) Score(_ context.Context, request matching.ScoringRequest) (map[string]int, error) {
	s.requests = append(s.requests, request)
	if s.err != nil {
		return nil, s.err
	}
	scores := map[string]int{}
	for _, c := range request.Candidates {
		if c.Label != s.omit {
			scores[c.Label] = s.score
		}
	}
	return scores, nil
}

func optedInStore(candidates int) *fakeCandidateStore {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	store := &fakeCandidateStore{requester: matching.Requester{
		Role: "member", Status: "active", OptedInAt: &at, InterestTags: []string{"museums"},
	}}
	for i := range candidates {
		store.candidates = append(store.candidates, matching.Candidate{
			MemberID:     fmt.Sprintf("00000000-0000-0000-0000-%012d", i+1),
			DisplayName:  fmt.Sprintf("Member %d", i+1),
			Email:        fmt.Sprintf("member%d@example.test", i+1),
			InterestTags: []string{fmt.Sprintf("tag %d", i+1)},
			OptedInAt:    at.Add(-time.Duration(i) * time.Minute),
		})
	}
	return store
}

var activeMember = matching.Actor{AccountID: requesterID, Role: "member", Status: "active"}

// TestCandidateServiceListsScoredPage covers FEAT-015-T02.1-AC-3, AC-5 and
// AC-6: page bounds, continuation, label-only scorer input and fresh scores.
func TestCandidateServiceListsScoredPage(t *testing.T) {
	t.Run("default limit is 10 and the next cursor points at the last item", func(t *testing.T) {
		store, scorer := optedInStore(12), &fakeScorer{score: 72}
		service := matching.CandidateService{Store: store, Scorer: scorer}

		page, err := service.List(t.Context(), activeMember, matching.ListCandidatesQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Items) != 10 || page.NextCursor == nil {
			t.Fatalf("items = %d, nextCursor = %v; want 10 items and a cursor", len(page.Items), page.NextCursor)
		}
		if page.Items[0].MemberID != store.candidates[0].MemberID || page.Items[0].MatchScore != 72 {
			t.Fatalf("first item = %+v; want the newest candidate with score 72", page.Items[0])
		}
		if _, err := service.List(t.Context(), activeMember, matching.ListCandidatesQuery{Cursor: page.NextCursor}); err != nil {
			t.Fatal(err)
		}
		after := store.filters[1].After
		last := store.candidates[9]
		if after == nil || after.ID != last.MemberID || !after.Timestamp.Equal(last.OptedInAt) {
			t.Fatalf("second page starts after %+v; want %s at %s", after, last.MemberID, last.OptedInAt)
		}
	})

	t.Run("the last page has no cursor", func(t *testing.T) {
		limit := 2
		page, err := matching.CandidateService{Store: optedInStore(2), Scorer: &fakeScorer{}}.
			List(t.Context(), activeMember, matching.ListCandidatesQuery{Limit: &limit})
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Items) != 2 || page.NextCursor != nil {
			t.Fatalf("items = %d, nextCursor = %v; want 2 items and no cursor", len(page.Items), page.NextCursor)
		}
	})

	t.Run("the scorer receives only labelled interest tags of the page", func(t *testing.T) {
		limit := 2
		scorer := &fakeScorer{}
		_, err := matching.CandidateService{Store: optedInStore(3), Scorer: scorer}.
			List(t.Context(), activeMember, matching.ListCandidatesQuery{Limit: &limit})
		if err != nil {
			t.Fatal(err)
		}
		want := []matching.ScoringRequest{{
			RequesterTags: []string{"museums"},
			Candidates: []matching.ScoringCandidate{
				{Label: "c1", InterestTags: []string{"tag 1"}},
				{Label: "c2", InterestTags: []string{"tag 2"}},
			},
		}}
		if !reflect.DeepEqual(scorer.requests, want) {
			t.Fatalf("scorer requests = %+v; want %+v", scorer.requests, want)
		}
	})

	t.Run("every request is scored afresh", func(t *testing.T) {
		scorer := &fakeScorer{}
		service := matching.CandidateService{Store: optedInStore(1), Scorer: scorer}
		for _, want := range []int{72, 65} {
			scorer.score = want
			page, err := service.List(t.Context(), activeMember, matching.ListCandidatesQuery{})
			if err != nil {
				t.Fatal(err)
			}
			if len(page.Items) != 1 || page.Items[0].MatchScore != want {
				t.Fatalf("items = %+v; want one item with score %d", page.Items, want)
			}
		}
	})
}

// TestCandidateServiceChecksBeforeScoring covers FEAT-015-T02.1-AC-3 and AC-4:
// every refusal and the empty page happen without a scorer call.
func TestCandidateServiceChecksBeforeScoring(t *testing.T) {
	zero, eleven := 0, 11
	malformed := "not-a-cursor"
	foreign := base64.RawURLEncoding.EncodeToString([]byte(`{"s":"blocks","t":1,"i":"` + requesterID + `"}`))

	tests := []struct {
		name  string
		actor matching.Actor
		query matching.ListCandidatesQuery
		edit  func(*matching.Requester)
		want  error
	}{
		{name: "business actor", actor: matching.Actor{AccountID: requesterID, Role: "business", Status: "active"}, want: matching.ErrAccessDenied},
		{name: "suspended actor", actor: matching.Actor{AccountID: requesterID, Role: "member", Status: "suspended"}, want: matching.ErrAccessDenied},
		{name: "account suspended in storage", edit: func(r *matching.Requester) { r.Status = "suspended" }, want: matching.ErrAccessDenied},
		{name: "opted out with no tags", edit: func(r *matching.Requester) { r.OptedInAt, r.InterestTags = nil, nil }, want: matching.ErrConsentRequired},
		{name: "opted in with no tags", edit: func(r *matching.Requester) { r.InterestTags = []string{} }, want: matching.ErrInterestsRequired},
		{name: "limit 0", query: matching.ListCandidatesQuery{Limit: &zero}, want: matching.ErrInvalidQuery},
		{name: "limit 11", query: matching.ListCandidatesQuery{Limit: &eleven}, want: matching.ErrInvalidQuery},
		{name: "malformed cursor", query: matching.ListCandidatesQuery{Cursor: &malformed}, want: matching.ErrInvalidQuery},
		{name: "cursor of another list", query: matching.ListCandidatesQuery{Cursor: &foreign}, want: matching.ErrInvalidQuery},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, scorer := optedInStore(1), &fakeScorer{}
			if tt.edit != nil {
				tt.edit(&store.requester)
			}
			actor := tt.actor
			if actor.AccountID == "" {
				actor = activeMember
			}
			_, err := matching.CandidateService{Store: store, Scorer: scorer}.List(t.Context(), actor, tt.query)
			if !errors.Is(err, tt.want) {
				t.Fatalf("error = %v; want %v", err, tt.want)
			}
			if len(scorer.requests) != 0 {
				t.Fatalf("scorer was called %d times; want 0", len(scorer.requests))
			}
		})
	}

	t.Run("empty page", func(t *testing.T) {
		scorer := &fakeScorer{}
		page, err := matching.CandidateService{Store: optedInStore(0), Scorer: scorer}.
			List(t.Context(), activeMember, matching.ListCandidatesQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if page.Items == nil || len(page.Items) != 0 || page.NextCursor != nil {
			t.Fatalf("page = %+v; want empty non-nil items and no cursor", page)
		}
		if len(scorer.requests) != 0 {
			t.Fatalf("scorer was called %d times; want 0", len(scorer.requests))
		}
	})
}

// TestCandidateServiceReportsUnavailableScoring covers FEAT-015-T02.1-AC-7:
// no score, partial score or candidate is returned when scoring fails.
func TestCandidateServiceReportsUnavailableScoring(t *testing.T) {
	scorers := map[string]matching.Scorer{
		"unconfigured":  matching.UnavailableScorer{},
		"scorer error":  &fakeScorer{err: errors.New("provider failed")},
		"missing label": &fakeScorer{omit: "c2"},
	}
	for name, scorer := range scorers {
		t.Run(name, func(t *testing.T) {
			page, err := matching.CandidateService{Store: optedInStore(2), Scorer: scorer}.
				List(t.Context(), activeMember, matching.ListCandidatesQuery{})
			if !errors.Is(err, matching.ErrScoringUnavailable) || len(page.Items) != 0 {
				t.Fatalf("page = %+v, error = %v; want no items and ErrScoringUnavailable", page, err)
			}
		})
	}
}

// TestModuleImportsStayBehindPorts covers FEAT-015-T02.1-AC-7: matching reads
// accounts and blocks only through its own ports.
func TestModuleImportsStayBehindPorts(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), entry.Name(), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range file.Imports {
			for _, forbidden := range []string{"/internal/modules/accounts", "/internal/adapters/"} {
				if strings.Contains(spec.Path.Value, forbidden) {
					t.Errorf("%s imports %s", entry.Name(), spec.Path.Value)
				}
			}
		}
	}
}
