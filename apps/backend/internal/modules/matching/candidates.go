package matching

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"
)

const (
	defaultCandidateLimit = 10
	maxCandidateLimit     = 10
	candidatesScope       = "candidates"
)

// ErrScoringUnavailable indicates companion match scores cannot be calculated right now.
var ErrScoringUnavailable = errors.New("matching scoring unavailable")

// ErrScoringBusy is the unavailability of a reached in-flight limit.
var ErrScoringBusy = fmt.Errorf("%w: in-flight limit reached", ErrScoringUnavailable)

// InFlightLimit bounds concurrent scoring calls. It never queues a call.
type InFlightLimit struct{ slots chan struct{} }

// NewInFlightLimit returns a limit of max concurrent scoring calls.
func NewInFlightLimit(max int) *InFlightLimit {
	return &InFlightLimit{slots: make(chan struct{}, max)}
}

// acquire takes a free slot, if there is one. A nil limit is unbounded.
func (l *InFlightLimit) acquire() (release func(), ok bool) {
	if l == nil {
		return func() {}, true
	}
	select {
	case l.slots <- struct{}{}:
		return func() { <-l.slots }, true
	default:
		return nil, false
	}
}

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
	RecheckEligibleCandidates(ctx context.Context, requesterID string, candidateIDs []string) ([]string, error)
}

// CandidateService lists Eligible Candidates with on-demand match scores.
type CandidateService struct {
	Store  CandidateStore
	Scorer Scorer
	// Limit bounds concurrent scoring calls; nil leaves them unbounded.
	Limit *InFlightLimit
	// Logger receives one record per request; nil selects the default logger.
	Logger *slog.Logger
}

// List returns one page of Eligible Candidates ordered by most recent opt-in,
// each scored for this request only. A page is returned with every score or
// not at all, and without anyone who lost eligibility during scoring.
func (s CandidateService) List(ctx context.Context, actor Actor, query ListCandidatesQuery) (CandidatePage, error) {
	started := time.Now()
	page, err := s.list(ctx, actor, query)
	s.log(ctx, err, time.Since(started), len(page.Items))
	return page, err
}

func (s CandidateService) list(ctx context.Context, actor Actor, query ListCandidatesQuery) (CandidatePage, error) {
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

	requester, err := s.eligibleRequester(ctx, actor.AccountID)
	if err != nil {
		return CandidatePage{}, err
	}

	// One extra row decides whether a next page exists. It is never scored.
	candidates, err := s.Store.ListEligibleCandidates(ctx, actor.AccountID, CandidateFilter{Limit: limit + 1, After: after})
	if err != nil {
		return CandidatePage{}, err
	}
	// The cursor follows the selected page, whoever is omitted from it later.
	var nextCursor *string
	if len(candidates) > limit {
		candidates = candidates[:limit]
		last := candidates[limit-1]
		token := encodeCursor(candidatesScope, last.OptedInAt, last.MemberID)
		nextCursor = &token
	}
	if len(candidates) == 0 {
		return CandidatePage{Items: []ScoredCandidate{}, NextCursor: nextCursor}, nil
	}

	items, err := s.score(ctx, requester.InterestTags, candidates)
	if err != nil {
		return CandidatePage{}, err
	}
	if items, err = s.recheck(ctx, actor.AccountID, items); err != nil {
		return CandidatePage{}, err
	}
	return CandidatePage{Items: items, NextCursor: nextCursor}, nil
}

// eligibleRequester reads the requester's current facts and refuses one who
// may not list candidates.
func (s CandidateService) eligibleRequester(ctx context.Context, accountID string) (Requester, error) {
	requester, err := s.Store.ReadRequester(ctx, accountID)
	switch {
	case err != nil:
		return Requester{}, err
	case requester.Role != "member" || requester.Status != "active":
		return Requester{}, ErrAccessDenied
	case requester.OptedInAt == nil:
		return Requester{}, ErrConsentRequired
	case len(requester.InterestTags) == 0:
		return Requester{}, ErrInterestsRequired
	}
	return requester, nil
}

// score holds a slot for the model call only.
func (s CandidateService) score(ctx context.Context, requesterTags []string, candidates []Candidate) ([]ScoredCandidate, error) {
	request := ScoringRequest{RequesterTags: requesterTags, Candidates: make([]ScoringCandidate, len(candidates))}
	for i, candidate := range candidates {
		request.Candidates[i] = ScoringCandidate{Label: fmt.Sprintf("c%d", i+1), InterestTags: candidate.InterestTags}
	}
	release, ok := s.Limit.acquire()
	if !ok {
		return nil, ErrScoringBusy
	}
	defer release()
	scores, err := s.Scorer.Score(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrScoringUnavailable, err)
	}
	// Exactly one score per label, whatever the scorer accepted.
	if len(scores) != len(candidates) {
		return nil, fmt.Errorf("%w: the scores do not match the candidates", ErrScoringUnavailable)
	}
	items := make([]ScoredCandidate, len(candidates))
	for i, candidate := range candidates {
		score, ok := scores[request.Candidates[i].Label]
		if !ok || score < 0 || score > 100 {
			return nil, fmt.Errorf("%w: a candidate has no usable score", ErrScoringUnavailable)
		}
		items[i] = ScoredCandidate{Candidate: candidate, MatchScore: score}
	}
	return items, nil
}

// recheck applies eligibility again after scoring, without replacing anyone.
func (s CandidateService) recheck(ctx context.Context, requesterID string, items []ScoredCandidate) ([]ScoredCandidate, error) {
	if _, err := s.eligibleRequester(ctx, requesterID); err != nil {
		return nil, err
	}
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.MemberID
	}
	eligible, err := s.Store.RecheckEligibleCandidates(ctx, requesterID, ids)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(items, func(item ScoredCandidate) bool {
		return !slices.Contains(eligible, item.MemberID)
	}), nil
}

// log records the outcome of one request. It never records the error text,
// which can quote stored or provider content.
func (s CandidateService) log(ctx context.Context, err error, took time.Duration, returned int) {
	level, outcome := slog.LevelInfo, "listed"
	switch {
	case err == nil:
	case errors.Is(err, ErrInvalidQuery):
		outcome = "invalid_query"
	case errors.Is(err, ErrAccessDenied):
		outcome = "access_denied"
	case errors.Is(err, ErrConsentRequired):
		outcome = "consent_required"
	case errors.Is(err, ErrInterestsRequired):
		outcome = "interests_required"
	case errors.Is(err, ErrScoringBusy):
		level, outcome = slog.LevelWarn, "limit_reached"
	case errors.Is(err, ErrScoringUnavailable):
		level, outcome = slog.LevelWarn, "scoring_unavailable"
	default:
		level, outcome = slog.LevelError, "failed"
	}
	logger := s.Logger
	if logger == nil {
		logger = slog.Default()
	}
	logger.LogAttrs(ctx, level, "matching candidates request finished",
		slog.String("outcome", outcome),
		slog.Int64("durationMs", took.Milliseconds()),
		slog.Int("candidates", returned))
}
