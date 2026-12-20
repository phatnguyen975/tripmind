package matchingapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	matchingapi "github.com/phatnguyen975/tripmind/backend/internal/httpapi/matching"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

type stubCandidates struct {
	page    matching.CandidatePage
	err     error
	queries []matching.ListCandidatesQuery
}

func (s *stubCandidates) List(_ context.Context, _ matching.Actor, query matching.ListCandidatesQuery) (matching.CandidatePage, error) {
	s.queries = append(s.queries, query)
	return s.page, s.err
}

func requestCandidates(t *testing.T, svc *stubCandidates, role, status, target string) *httptest.ResponseRecorder {
	t.Helper()
	const accountID = "00000000-0000-0000-0000-0000000000a1"
	router, tokens := newTestRouter(t, matchingapi.Services{
		Authorization: accounts.Authorization{Store: stubAuthorityStore{accounts: map[string]accounts.Authority{
			accountID: {AccountID: accountID, Role: role, Status: status, AuthVersion: 1},
		}}},
		Candidates: svc,
	})
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if role != "" {
		req.Header.Set("Authorization", "Bearer "+issueTestToken(t, tokens, accountID))
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

type candidateProblem struct {
	Type              string
	InvalidParameters []struct{ Name, Code, Message string }
}

func checkProblem(t *testing.T, rec *httptest.ResponseRecorder, status int, kind string) candidateProblem {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d: %s", rec.Code, status, rec.Body.String())
	}
	var problem candidateProblem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	if problem.Type != "urn:tripmind:problem:"+kind {
		t.Fatalf("type = %q, want %q", problem.Type, kind)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	return problem
}

// TestListCandidatesResponse covers FEAT-015-T02.1-AC-3 and AC-5: the exact
// item projection and the no-store header.
func TestListCandidatesResponse(t *testing.T) {
	cursor := "next"
	svc := &stubCandidates{page: matching.CandidatePage{
		Items: []matching.ScoredCandidate{{
			Candidate: matching.Candidate{
				MemberID: "00000000-0000-0000-0000-0000000000a2", DisplayName: "Minh",
				Email: "minh@example.test", InterestTags: []string{"museums"},
				OptedInAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
			},
			MatchScore: 0,
		}},
		NextCursor: &cursor,
	}}
	rec := requestCandidates(t, svc, "member", "active", "/matching/candidates?limit=1&cursor=abc")

	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status = %d, Cache-Control = %q: %s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
	}
	want := `{"items":[{"memberId":"00000000-0000-0000-0000-0000000000a2","displayName":"Minh","avatarUrl":null,` +
		`"email":"minh@example.test","interestTags":["museums"],"matchScore":0}],"nextCursor":"next"}`
	if rec.Body.String() != want {
		t.Fatalf("body = %s\nwant %s", rec.Body.String(), want)
	}
	if len(svc.queries) != 1 || svc.queries[0].Limit == nil || *svc.queries[0].Limit != 1 ||
		svc.queries[0].Cursor == nil || *svc.queries[0].Cursor != "abc" {
		t.Fatalf("queries = %+v; want limit 1 and cursor abc", svc.queries)
	}

	empty := requestCandidates(t, &stubCandidates{}, "member", "active", "/matching/candidates")
	if empty.Body.String() != `{"items":[],"nextCursor":null}` {
		t.Fatalf("empty body = %s", empty.Body.String())
	}
}

// TestListCandidatesRejectsQuery covers FEAT-015-T02.1-AC-3: each rejected
// parameter is named and the service is not reached.
func TestListCandidatesRejectsQuery(t *testing.T) {
	tests := []struct {
		query string
		want  []string
	}{
		{"sort=score", []string{"sort:unknownParameter"}},
		{"limit=1&limit=2", []string{"limit:repeated"}},
		{"limit=abc", []string{"limit:invalidFormat"}},
		{"limit=0", []string{"limit:outOfRange"}},
		{"limit=11", []string{"limit:outOfRange"}},
		{"cursor=", []string{"cursor:invalidFormat"}},
		{"sort=score&limit=11", []string{"limit:outOfRange", "sort:unknownParameter"}},
		// An unreadable pair is refused, never dropped.
		{"cursor=%zz", []string{"cursor:invalidFormat"}},
		{"cursor=abc;", []string{"cursor:invalidFormat"}},
		{"limit=%", []string{"limit:invalidFormat"}},
		{"limit=11;x=1", []string{"limit:invalidFormat"}},
		{"sort=%zz", []string{"sort:invalidFormat"}},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			svc := &stubCandidates{}
			rec := requestCandidates(t, svc, "member", "active", "/matching/candidates?"+tt.query)
			problem := checkProblem(t, rec, http.StatusBadRequest, "invalid-matching-query")
			var got []string
			for _, p := range problem.InvalidParameters {
				got = append(got, p.Name+":"+p.Code)
				if p.Message == "" {
					t.Errorf("parameter %s has no message", p.Name)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("invalidParameters = %v, want %v", got, tt.want)
			}
			if len(svc.queries) != 0 {
				t.Fatalf("service was called %d times; want 0", len(svc.queries))
			}
		})
	}
}

// TestListCandidatesProblems covers FEAT-015-T02.1-AC-3, AC-4 and AC-7: every
// refusal has its problem type and the no-store header.
func TestListCandidatesProblems(t *testing.T) {
	tests := []struct {
		name, role, status string
		err                error
		code               int
		kind               string
	}{
		{"signed out", "", "", nil, http.StatusUnauthorized, "invalid-access-token"},
		{"business", "business", "active", nil, http.StatusForbidden, "access-denied"},
		{"admin", "admin", "active", nil, http.StatusForbidden, "access-denied"},
		{"pending", "member", "pending_activation", nil, http.StatusForbidden, "access-denied"},
		{"suspended", "member", "suspended", nil, http.StatusForbidden, "access-denied"},
		{"opted out", "member", "active", matching.ErrConsentRequired, http.StatusConflict, "matching-consent-required"},
		{"no interests", "member", "active", matching.ErrInterestsRequired, http.StatusConflict, "matching-interests-required"},
		{"scoring unavailable", "member", "active", matching.ErrScoringUnavailable, http.StatusServiceUnavailable, "matching-unavailable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &stubCandidates{err: tt.err}
			checkProblem(t, requestCandidates(t, svc, tt.role, tt.status, "/matching/candidates"), tt.code, tt.kind)
			if tt.err == nil && len(svc.queries) != 0 {
				t.Fatalf("service was called for a refused caller")
			}
		})
	}

	t.Run("refused cursor", func(t *testing.T) {
		svc := &stubCandidates{err: matching.ErrInvalidQuery}
		rec := requestCandidates(t, svc, "member", "active", "/matching/candidates?cursor=abc")
		problem := checkProblem(t, rec, http.StatusBadRequest, "invalid-matching-query")
		if len(problem.InvalidParameters) != 1 || problem.InvalidParameters[0].Name != "cursor" {
			t.Fatalf("invalidParameters = %+v; want cursor", problem.InvalidParameters)
		}
	})
}
