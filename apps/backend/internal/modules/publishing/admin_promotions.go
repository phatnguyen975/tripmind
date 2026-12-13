package publishing

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	roleAdmin = "admin"

	AdminStateAll = "all"
)

var (
	ErrPromotionOwnerSuspended = errors.New("promotion owner suspended")
	ErrInvalidModerationReason = errors.New("invalid moderation reason")
)

// AdminPromotionStaleError reports a moderation decision whose expected revision no longer matches.
type AdminPromotionStaleError struct {
	Current AdminPromotionDetail
}

func (e *AdminPromotionStaleError) Error() string { return "promotion revision is stale" }

// EligibleAdmin reports whether the actor is an active administrator account.
func EligibleAdmin(actor Actor) bool {
	return actor.AccountID != "" && actor.Role == roleAdmin && actor.Status == statusActive
}

type AdminActor struct {
	AccountID   string
	DisplayName string
	Email       string
}

type AdminModerationDecision struct {
	ID         string
	Revision   int64
	Decision   string
	RecordedAt time.Time
	Reason     *string
	ActedBy    AdminActor
}

type PromotionAuthor struct {
	AccountID   string
	DisplayName string
	AvatarURL   *string
	Status      string
}

type AdminPromotionSummary struct {
	PostID         string
	Revision       int64
	State          string
	Author         PromotionAuthor
	Content        []byte
	Images         []PromotionImage
	CreatedAt      time.Time
	SubmittedAt    time.Time
	PublishedAt    *time.Time
	LatestDecision *AdminModerationDecision
}

type PromotionRevisionItem struct {
	Revision    int64
	Content     []byte
	Images      []PromotionImage
	SubmittedAt time.Time
}

type AdminPromotionDetail struct {
	PostID            string
	Revision          int64
	State             string
	Author            PromotionAuthor
	CreatedAt         time.Time
	SubmittedAt       time.Time
	PublishedAt       *time.Time
	Revisions         []PromotionRevisionItem
	ModerationHistory []AdminModerationDecision
}

type AdminPromotionListQuery struct {
	State  *string
	Limit  int
	Cursor string
}

type AdminPromotionFilter struct {
	State       *string
	OldestFirst bool
	Limit       int
	CursorTime  *time.Time
	CursorID    *string
}

type AdminPromotionListPage struct {
	Items      []AdminPromotionSummary
	NextCursor *string
}

type AdminDecisionRequest struct {
	PostID   string
	Revision int64
	Reason   *string
}

type AdminModerationInput struct {
	EventID          string
	PostID           string
	AdminID          string
	ExpectedRevision int64
	Reason           *string
	Now              time.Time
}

type AdminPromotionStore interface {
	ListAdminPromotions(ctx context.Context, filter AdminPromotionFilter) ([]AdminPromotionSummary, error)
	GetAdminPromotion(ctx context.Context, postID string) (AdminPromotionDetail, error)
	ApprovePromotion(ctx context.Context, in AdminModerationInput) (AdminPromotionDetail, error)
	RejectPromotion(ctx context.Context, in AdminModerationInput) (AdminPromotionDetail, error)
	RemovePromotion(ctx context.Context, in AdminModerationInput) (AdminPromotionDetail, error)
}

type AdminPromotionService struct {
	store AdminPromotionStore
}

func NewAdminPromotionService(store AdminPromotionStore) *AdminPromotionService {
	return &AdminPromotionService{store: store}
}

type adminPromotionCursor struct {
	Time        time.Time `json:"t"`
	ID          string    `json:"id"`
	State       string    `json:"s"`
	OldestFirst bool      `json:"o"`
}

func (s *AdminPromotionService) List(ctx context.Context, actor Actor, q AdminPromotionListQuery) (AdminPromotionListPage, error) {
	if !EligibleAdmin(actor) {
		return AdminPromotionListPage{}, ErrAccessDenied
	}

	limit := q.Limit
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 50 {
		return AdminPromotionListPage{}, ErrInvalidPromotionQuery
	}

	stateFilter := StatePendingReview
	if q.State != nil && strings.TrimSpace(*q.State) != "" {
		stateFilter = strings.TrimSpace(*q.State)
	}
	switch stateFilter {
	case StatePendingReview, StatePublished, StateRejected, StateWithdrawn, StateRemoved, AdminStateAll:
	default:
		return AdminPromotionListPage{}, ErrInvalidPromotionQuery
	}

	oldestFirst := stateFilter == StatePendingReview
	var dbState *string
	if stateFilter != AdminStateAll {
		dbState = &stateFilter
	}

	var cursorTime *time.Time
	var cursorID *string
	if q.Cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(q.Cursor)
		if err != nil {
			return AdminPromotionListPage{}, ErrInvalidPromotionQuery
		}
		var c adminPromotionCursor
		if err := json.Unmarshal(raw, &c); err != nil || c.ID == "" || c.State != stateFilter || c.OldestFirst != oldestFirst {
			return AdminPromotionListPage{}, ErrInvalidPromotionQuery
		}
		if _, err := uuid.Parse(c.ID); err != nil {
			return AdminPromotionListPage{}, ErrInvalidPromotionQuery
		}
		t := c.Time.UTC()
		cursorTime = &t
		cursorID = &c.ID
	}

	rows, err := s.store.ListAdminPromotions(ctx, AdminPromotionFilter{
		State:       dbState,
		OldestFirst: oldestFirst,
		Limit:       limit + 1,
		CursorTime:  cursorTime,
		CursorID:    cursorID,
	})
	if err != nil {
		return AdminPromotionListPage{}, err
	}

	var nextCursor *string
	if len(rows) > limit {
		last := rows[limit-1]
		rows = rows[:limit]
		encoded, err := json.Marshal(adminPromotionCursor{
			Time:        last.CreatedAt.UTC(),
			ID:          last.PostID,
			State:       stateFilter,
			OldestFirst: oldestFirst,
		})
		if err != nil {
			return AdminPromotionListPage{}, err
		}
		s := base64.RawURLEncoding.EncodeToString(encoded)
		nextCursor = &s
	}
	if rows == nil {
		rows = []AdminPromotionSummary{}
	}
	return AdminPromotionListPage{Items: rows, NextCursor: nextCursor}, nil
}

func (s *AdminPromotionService) Get(ctx context.Context, actor Actor, postID string) (AdminPromotionDetail, error) {
	if !EligibleAdmin(actor) {
		return AdminPromotionDetail{}, ErrAccessDenied
	}
	if _, err := uuid.Parse(postID); err != nil {
		return AdminPromotionDetail{}, ErrPostNotFound
	}
	return s.store.GetAdminPromotion(ctx, postID)
}

func (s *AdminPromotionService) Approve(ctx context.Context, actor Actor, req AdminDecisionRequest) (AdminPromotionDetail, error) {
	if !EligibleAdmin(actor) {
		return AdminPromotionDetail{}, ErrAccessDenied
	}
	if _, err := uuid.Parse(req.PostID); err != nil {
		return AdminPromotionDetail{}, ErrPostNotFound
	}
	if req.Revision < 1 {
		return AdminPromotionDetail{}, ErrInvalidRevision
	}
	reason, err := normalizeOptionalReason(req.Reason)
	if err != nil {
		return AdminPromotionDetail{}, err
	}
	return s.store.ApprovePromotion(ctx, AdminModerationInput{
		EventID:          uuid.NewString(),
		PostID:           req.PostID,
		AdminID:          actor.AccountID,
		ExpectedRevision: req.Revision,
		Reason:           reason,
		Now:              time.Now().UTC(),
	})
}

func normalizeOptionalReason(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > 500 {
		return nil, ErrInvalidModerationReason
	}
	return &trimmed, nil
}

func (s *AdminPromotionService) Reject(ctx context.Context, actor Actor, req AdminDecisionRequest) (AdminPromotionDetail, error) {
	return s.moderateWithRequiredReason(ctx, actor, req, s.store.RejectPromotion)
}

func (s *AdminPromotionService) Remove(ctx context.Context, actor Actor, req AdminDecisionRequest) (AdminPromotionDetail, error) {
	return s.moderateWithRequiredReason(ctx, actor, req, s.store.RemovePromotion)
}

func (s *AdminPromotionService) moderateWithRequiredReason(
	ctx context.Context,
	actor Actor,
	req AdminDecisionRequest,
	fn func(context.Context, AdminModerationInput) (AdminPromotionDetail, error),
) (AdminPromotionDetail, error) {
	if !EligibleAdmin(actor) {
		return AdminPromotionDetail{}, ErrAccessDenied
	}
	if _, err := uuid.Parse(req.PostID); err != nil {
		return AdminPromotionDetail{}, ErrPostNotFound
	}
	if req.Revision < 1 {
		return AdminPromotionDetail{}, ErrInvalidRevision
	}
	reason, err := normalizeRequiredReason(req.Reason)
	if err != nil {
		return AdminPromotionDetail{}, err
	}
	return fn(ctx, AdminModerationInput{
		EventID:          uuid.NewString(),
		PostID:           req.PostID,
		AdminID:          actor.AccountID,
		ExpectedRevision: req.Revision,
		Reason:           reason,
		Now:              time.Now().UTC(),
	})
}

func normalizeRequiredReason(raw *string) (*string, error) {
	if raw == nil {
		return nil, ErrInvalidModerationReason
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > 500 {
		return nil, ErrInvalidModerationReason
	}
	return &trimmed, nil
}
