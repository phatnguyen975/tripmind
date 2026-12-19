package matching_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

type fakeBlockStore struct {
	consentOK bool
	blocks    map[string]matching.BlockedMember
	err       error
}

func (f *fakeBlockStore) BlockMember(_ context.Context, actor matching.Actor, targetID string, now time.Time) (matching.BlockResult, error) {
	if f.err != nil {
		return matching.BlockResult{}, f.err
	}
	if !f.consentOK {
		return matching.BlockResult{}, matching.ErrConsentRequired
	}
	if existing, ok := f.blocks[targetID]; ok {
		return matching.BlockResult{Member: existing, Created: false}, nil
	}
	entry := matching.BlockedMember{
		MemberID:    targetID,
		DisplayName: "Minh",
		BlockedAt:   now,
	}
	if f.blocks == nil {
		f.blocks = map[string]matching.BlockedMember{}
	}
	f.blocks[targetID] = entry
	return matching.BlockResult{Member: entry, Created: true}, nil
}

func (f *fakeBlockStore) UnblockMember(_ context.Context, _ matching.Actor, targetID string) error {
	if f.err != nil {
		return f.err
	}
	if !f.consentOK {
		return matching.ErrConsentRequired
	}
	delete(f.blocks, targetID)
	return nil
}

func (f *fakeBlockStore) ListBlocks(_ context.Context, _ matching.Actor, _ matching.ListBlocksFilter) (matching.BlockedMemberPage, error) {
	if f.err != nil {
		return matching.BlockedMemberPage{}, f.err
	}
	if !f.consentOK {
		return matching.BlockedMemberPage{}, matching.ErrConsentRequired
	}
	items := make([]matching.BlockedMember, 0, len(f.blocks))
	for _, b := range f.blocks {
		items = append(items, b)
	}
	return matching.BlockedMemberPage{Items: items}, nil
}

func TestBlockService(t *testing.T) {
	linh := matching.Actor{AccountID: "00000000-0000-0000-0000-0000000000a1", Role: "member", Status: "active"}
	minhID := "00000000-0000-0000-0000-0000000000a2"
	now := time.Date(2026, 12, 19, 2, 15, 0, 0, time.UTC)

	t.Run("rejects self-block and invalid UUID", func(t *testing.T) {
		svc := matching.BlockService{Store: &fakeBlockStore{consentOK: true}, Now: func() time.Time { return now }}
		if _, err := svc.Block(context.Background(), linh, linh.AccountID); !errors.Is(err, matching.ErrSelfTarget) {
			t.Fatalf("self-block err = %v; want ErrSelfTarget", err)
		}
		if _, err := svc.Block(context.Background(), linh, "not-a-uuid"); !errors.Is(err, matching.ErrInvalidInput) {
			t.Fatalf("invalid uuid block err = %v; want ErrInvalidInput", err)
		}
		if err := svc.Unblock(context.Background(), linh, "not-a-uuid"); !errors.Is(err, matching.ErrInvalidInput) {
			t.Fatalf("invalid uuid unblock err = %v; want ErrInvalidInput", err)
		}
	})

	t.Run("idempotent block and unblock", func(t *testing.T) {
		store := &fakeBlockStore{consentOK: true}
		svc := matching.BlockService{Store: store, Now: func() time.Time { return now }}

		res1, err := svc.Block(context.Background(), linh, minhID)
		if err != nil || !res1.Created {
			t.Fatalf("first block = (%+v, %v); want Created=true", res1, err)
		}
		res2, err := svc.Block(context.Background(), linh, minhID)
		if err != nil || res2.Created {
			t.Fatalf("second block = (%+v, %v); want Created=false", res2, err)
		}
		if err := svc.Unblock(context.Background(), linh, minhID); err != nil {
			t.Fatalf("first unblock failed: %v", err)
		}
		if err := svc.Unblock(context.Background(), linh, minhID); err != nil {
			t.Fatalf("second unblock failed: %v", err)
		}
	})

	t.Run("list validates limit bounds and malformed cursor", func(t *testing.T) {
		svc := matching.BlockService{Store: &fakeBlockStore{consentOK: true}}
		badLimit := 51
		if _, err := svc.List(context.Background(), linh, matching.ListBlocksQuery{Limit: &badLimit}); !errors.Is(err, matching.ErrInvalidQuery) {
			t.Fatalf("limit 51 err = %v; want ErrInvalidQuery", err)
		}
		badCursor := "not-valid-base64"
		if _, err := svc.List(context.Background(), linh, matching.ListBlocksQuery{Cursor: &badCursor}); !errors.Is(err, matching.ErrInvalidQuery) {
			t.Fatalf("bad cursor err = %v; want ErrInvalidQuery", err)
		}
	})
}
