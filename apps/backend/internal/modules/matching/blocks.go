package matching

import (
	"context"
	"time"

	"github.com/google/uuid"
)

const (
	defaultPageLimit = 20
	maxPageLimit     = 50
	blocksScope      = "blocks"
)

// BlockedMember represents an outgoing block entry owned by the requesting member.
type BlockedMember struct {
	MemberID    string
	DisplayName string
	AvatarURL   *string
	BlockedAt   time.Time
}

// BlockResult reports the stored block entry and whether it was newly created.
type BlockResult struct {
	Member  BlockedMember
	Created bool
}

// ListBlocksQuery holds unvalidated query parameters for listing outgoing blocks.
type ListBlocksQuery struct {
	Limit  *int
	Cursor *string
}

// ListBlocksFilter holds validated pagination parameters for listing outgoing blocks.
type ListBlocksFilter struct {
	Limit int
	After *KeysetCursor
}

// BlockedMemberPage is one page of outgoing blocks.
type BlockedMemberPage struct {
	Items      []BlockedMember
	NextCursor *string
}

// BlockStore persists and queries outgoing member blocks.
type BlockStore interface {
	BlockMember(ctx context.Context, actor Actor, targetID string, now time.Time) (BlockResult, error)
	UnblockMember(ctx context.Context, actor Actor, targetID string) error
	ListBlocks(ctx context.Context, actor Actor, filter ListBlocksFilter) (BlockedMemberPage, error)
}

// BlockService manages outgoing member blocks.
type BlockService struct {
	Store BlockStore
	Now   func() time.Time
}

// Block records an idempotent directed block from the opted-in member to targetID.
func (s BlockService) Block(ctx context.Context, actor Actor, targetID string) (BlockResult, error) {
	if !actor.IsActiveMember() {
		return BlockResult{}, ErrAccessDenied
	}
	parsedTarget, err := uuid.Parse(targetID)
	if err != nil {
		return BlockResult{}, ErrInvalidInput
	}
	if parsedTarget.String() == actor.AccountID {
		return BlockResult{}, ErrSelfTarget
	}
	nowFn := s.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return s.Store.BlockMember(ctx, actor, parsedTarget.String(), nowFn().UTC())
}

// Unblock idempotently removes the caller's outgoing block on targetID.
func (s BlockService) Unblock(ctx context.Context, actor Actor, targetID string) error {
	if !actor.IsActiveMember() {
		return ErrAccessDenied
	}
	parsedTarget, err := uuid.Parse(targetID)
	if err != nil {
		return ErrInvalidInput
	}
	return s.Store.UnblockMember(ctx, actor, parsedTarget.String())
}

// List returns one page of the caller's outgoing blocks ordered newest first.
func (s BlockService) List(ctx context.Context, actor Actor, query ListBlocksQuery) (BlockedMemberPage, error) {
	if !actor.IsActiveMember() {
		return BlockedMemberPage{}, ErrAccessDenied
	}
	limit := defaultPageLimit
	if query.Limit != nil {
		if *query.Limit < 1 || *query.Limit > maxPageLimit {
			return BlockedMemberPage{}, ErrInvalidQuery
		}
		limit = *query.Limit
	}
	after, err := validateCursor(blocksScope, query.Cursor)
	if err != nil {
		return BlockedMemberPage{}, err
	}
	page, err := s.Store.ListBlocks(ctx, actor, ListBlocksFilter{
		Limit: limit + 1,
		After: after,
	})
	if err != nil {
		return BlockedMemberPage{}, err
	}
	if page.Items == nil {
		page.Items = []BlockedMember{}
	}
	if len(page.Items) > limit {
		last := page.Items[limit-1]
		token := encodeCursor(blocksScope, last.BlockedAt, last.MemberID)
		page.Items = page.Items[:limit]
		page.NextCursor = &token
	}
	return page, nil
}
