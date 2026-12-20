package matching

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const (
	defaultCandidateLimit = 10
	maxCandidateLimit     = 10
	candidatesScope       = "candidates"
)

// ErrScoringUnavailable indicates companion match scores cannot be calculated right now.
var ErrScoringUnavailable = errors.New("matching scoring unavailable")

// ScoringCandidate is one candidate as the scorer sees it: a request-local
// label and interest tags, never an account identifier or contact detail.
type ScoringCandidate struct {
	Label        string
	InterestTags []string
}

// ScoringRequest holds the only data a scorer may receive.
type ScoringRequest struct {
	RequesterTags []string
	Candidates    []ScoringCandidate
}

// Scorer returns one match score for each candidate label of a request.
type Scorer interface {
	Score(ctx context.Context, request ScoringRequest) (map[string]int, error)
}

// UnavailableScorer is used while no matching model is configured.
type UnavailableScorer struct{}

// Score always reports that scoring is unavailable.
func (UnavailableScorer) Score(context.Context, ScoringRequest) (map[string]int, error) {
	return nil, ErrScoringUnavailable
}

// Requester holds the current account attributes needed to list candidates.
type Requester struct {
	Role         string
	Status       string
	OptedInAt    *time.Time
	InterestTags []string
}

// Candidate is one Eligible Candidate before scoring.
type Candidate struct {
	MemberID     string
	DisplayName  string
	AvatarURL    *string
	Email        string
	InterestTags []string
	OptedInAt    time.Time
}

// ScoredCandidate is one Eligible Candidate with its on-demand match score.
type ScoredCandidate struct {
	Candidate
	MatchScore int
}

// CandidatePage is one page of scored candidates.
type CandidatePage struct {
	Items      []ScoredCandidate
	NextCursor *string
}

// ListCandidatesQuery holds unvalidated query parameters for listing candidates.
type ListCandidatesQuery struct {
	Limit  *int
	Cursor *string
}

// CandidateFilter holds validated pagination parameters for listing candidates.
type CandidateFilter struct {
	Limit int
	After *KeysetCursor
}

// CandidateStore reads the requester and the Eligible Candidates.
type CandidateStore interface {
	ReadRequester(ctx context.Context, accountID string) (Requester, error)
	ListEligibleCandidates(ctx context.Context, requesterID string, filter CandidateFilter) ([]Candidate, error)
}

// CandidateService lists Eligible Candidates with on-demand match scores.
type CandidateService struct {
	Store  CandidateStore
	Scorer Scorer
}

// List returns one page of Eligible Candidates ordered by most recent opt-in,
// each scored for this request only. A page is returned with every score or
// not at all.
func (s CandidateService) List(ctx context.Context, actor Actor, query ListCandidatesQuery) (CandidatePage, error) {
	if !actor.IsActiveMember() {
		return CandidatePage{}, ErrAccessDenied
	}
	limit := defaultCandidateLimit
	if query.Limit != nil {
		if *query.Limit < 1 || *query.Limit > maxCandidateLimit {
			return CandidatePage{}, ErrInvalidQuery
		}
		limit = *query.Limit
	}
	after, err := validateCursor(candidatesScope, query.Cursor)
	if err != nil {
		return CandidatePage{}, err
	}

	requester, err := s.Store.ReadRequester(ctx, actor.AccountID)
	if err != nil {
		return CandidatePage{}, err
	}
	switch {
	case requester.Role != "member" || requester.Status != "active":
		return CandidatePage{}, ErrAccessDenied
	case requester.OptedInAt == nil:
		return CandidatePage{}, ErrConsentRequired
	case len(requester.InterestTags) == 0:
		return CandidatePage{}, ErrInterestsRequired
	}

	// One extra row decides whether a next page exists. It is never scored.
	candidates, err := s.Store.ListEligibleCandidates(ctx, actor.AccountID, CandidateFilter{Limit: limit + 1, After: after})
	if err != nil {
		return CandidatePage{}, err
	}
	var nextCursor *string
	if len(candidates) > limit {
		candidates = candidates[:limit]
		last := candidates[limit-1]
		token := encodeCursor(candidatesScope, last.OptedInAt, last.MemberID)
		nextCursor = &token
	}
	items, err := s.score(ctx, requester.InterestTags, candidates)
	if err != nil {
		return CandidatePage{}, err
	}
	return CandidatePage{Items: items, NextCursor: nextCursor}, nil
}

func (s CandidateService) score(ctx context.Context, requesterTags []string, candidates []Candidate) ([]ScoredCandidate, error) {
	items := make([]ScoredCandidate, len(candidates))
	if len(candidates) == 0 {
		return items, nil
	}
	request := ScoringRequest{RequesterTags: requesterTags, Candidates: make([]ScoringCandidate, len(candidates))}
	for i, candidate := range candidates {
		request.Candidates[i] = ScoringCandidate{Label: fmt.Sprintf("c%d", i+1), InterestTags: candidate.InterestTags}
	}
	scores, err := s.Scorer.Score(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrScoringUnavailable, err)
	}
	for i, candidate := range candidates {
		score, ok := scores[request.Candidates[i].Label]
		if !ok {
			return nil, fmt.Errorf("%w: a candidate has no score", ErrScoringUnavailable)
		}
		items[i] = ScoredCandidate{Candidate: candidate, MatchScore: score}
	}
	return items, nil
}
