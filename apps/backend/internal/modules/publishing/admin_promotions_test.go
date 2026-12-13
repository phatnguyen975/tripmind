package publishing

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeAdminPromotionStore struct {
	listFn    func(ctx context.Context, filter AdminPromotionFilter) ([]AdminPromotionSummary, error)
	getFn     func(ctx context.Context, postID string) (AdminPromotionDetail, error)
	approveFn func(ctx context.Context, in AdminModerationInput) (AdminPromotionDetail, error)
	rejectFn  func(ctx context.Context, in AdminModerationInput) (AdminPromotionDetail, error)
	removeFn  func(ctx context.Context, in AdminModerationInput) (AdminPromotionDetail, error)
}

func (f *fakeAdminPromotionStore) ListAdminPromotions(ctx context.Context, filter AdminPromotionFilter) ([]AdminPromotionSummary, error) {
	if f.listFn != nil {
		return f.listFn(ctx, filter)
	}
	return nil, nil
}

func (f *fakeAdminPromotionStore) GetAdminPromotion(ctx context.Context, postID string) (AdminPromotionDetail, error) {
	if f.getFn != nil {
		return f.getFn(ctx, postID)
	}
	return AdminPromotionDetail{}, ErrPostNotFound
}

func (f *fakeAdminPromotionStore) ApprovePromotion(ctx context.Context, in AdminModerationInput) (AdminPromotionDetail, error) {
	if f.approveFn != nil {
		return f.approveFn(ctx, in)
	}
	return AdminPromotionDetail{}, ErrPostNotFound
}

func (f *fakeAdminPromotionStore) RejectPromotion(ctx context.Context, in AdminModerationInput) (AdminPromotionDetail, error) {
	if f.rejectFn != nil {
		return f.rejectFn(ctx, in)
	}
	return AdminPromotionDetail{}, ErrPostNotFound
}

func (f *fakeAdminPromotionStore) RemovePromotion(ctx context.Context, in AdminModerationInput) (AdminPromotionDetail, error) {
	if f.removeFn != nil {
		return f.removeFn(ctx, in)
	}
	return AdminPromotionDetail{}, ErrPostNotFound
}

func TestAdminPromotionServiceList(t *testing.T) {
	admin := Actor{AccountID: "00000000-0000-0000-0000-000000000001", Role: "admin", Status: statusActive}
	member := Actor{AccountID: "00000000-0000-0000-0000-000000000002", Role: "member", Status: statusActive}
	suspendedAdmin := Actor{AccountID: "00000000-0000-0000-0000-000000000003", Role: "admin", Status: "suspended"}

	t.Run("denies non-admin and suspended admin", func(t *testing.T) {
		svc := NewAdminPromotionService(&fakeAdminPromotionStore{})
		for _, actor := range []Actor{member, suspendedAdmin, {}} {
			_, err := svc.List(context.Background(), actor, AdminPromotionListQuery{})
			if !errors.Is(err, ErrAccessDenied) {
				t.Fatalf("expected ErrAccessDenied for %+v, got %v", actor, err)
			}
		}
	})

	t.Run("defaults to pending_review ascending and paginates", func(t *testing.T) {
		now := time.Date(2026, 12, 13, 7, 0, 0, 0, time.UTC)
		var captured AdminPromotionFilter
		svc := NewAdminPromotionService(&fakeAdminPromotionStore{
			listFn: func(_ context.Context, filter AdminPromotionFilter) ([]AdminPromotionSummary, error) {
				captured = filter
				return []AdminPromotionSummary{
					{PostID: "00000000-0000-0000-0000-000000000010", Revision: 1, State: StatePendingReview, CreatedAt: now},
					{PostID: "00000000-0000-0000-0000-000000000011", Revision: 1, State: StatePendingReview, CreatedAt: now.Add(time.Minute)},
				}, nil
			},
		})
		page, err := svc.List(context.Background(), admin, AdminPromotionListQuery{Limit: 1})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if captured.State == nil || *captured.State != StatePendingReview || !captured.OldestFirst {
			t.Fatalf("expected pending_review oldest-first, got %+v", captured)
		}
		if len(page.Items) != 1 || page.NextCursor == nil {
			t.Fatalf("expected 1 item and nextCursor, got %+v", page)
		}
	})

	t.Run("rejects invalid state or mismatched cursor", func(t *testing.T) {
		svc := NewAdminPromotionService(&fakeAdminPromotionStore{})
		bad := "bogus"
		if _, err := svc.List(context.Background(), admin, AdminPromotionListQuery{State: &bad}); !errors.Is(err, ErrInvalidPromotionQuery) {
			t.Fatalf("expected ErrInvalidPromotionQuery, got %v", err)
		}
		if _, err := svc.List(context.Background(), admin, AdminPromotionListQuery{Cursor: "not-a-cursor"}); !errors.Is(err, ErrInvalidPromotionQuery) {
			t.Fatalf("expected ErrInvalidPromotionQuery for bad cursor, got %v", err)
		}
	})
}

func TestAdminPromotionServiceGet(t *testing.T) {
	admin := Actor{AccountID: "00000000-0000-0000-0000-000000000001", Role: "admin", Status: statusActive}
	business := Actor{AccountID: "00000000-0000-0000-0000-000000000002", Role: "business", Status: statusActive}

	t.Run("denies non-admin", func(t *testing.T) {
		svc := NewAdminPromotionService(&fakeAdminPromotionStore{})
		if _, err := svc.Get(context.Background(), business, "00000000-0000-0000-0000-000000000010"); !errors.Is(err, ErrAccessDenied) {
			t.Fatalf("expected ErrAccessDenied, got %v", err)
		}
	})

	t.Run("returns ErrPostNotFound on invalid uuid", func(t *testing.T) {
		svc := NewAdminPromotionService(&fakeAdminPromotionStore{})
		if _, err := svc.Get(context.Background(), admin, "bad-id"); !errors.Is(err, ErrPostNotFound) {
			t.Fatalf("expected ErrPostNotFound, got %v", err)
		}
	})
}

func TestAdminPromotionServiceApprove(t *testing.T) {
	admin := Actor{AccountID: "00000000-0000-0000-0000-000000000001", Role: "admin", Status: statusActive}
	svc := NewAdminPromotionService(&fakeAdminPromotionStore{})

	t.Run("rejects invalid revision or overlong reason", func(t *testing.T) {
		if _, err := svc.Approve(context.Background(), admin, AdminDecisionRequest{PostID: "00000000-0000-0000-0000-000000000010", Revision: 0}); !errors.Is(err, ErrInvalidRevision) {
			t.Fatalf("expected ErrInvalidRevision, got %v", err)
		}
		blank := "   "
		if _, err := svc.Approve(context.Background(), admin, AdminDecisionRequest{PostID: "00000000-0000-0000-0000-000000000010", Revision: 1, Reason: &blank}); !errors.Is(err, ErrInvalidModerationReason) {
			t.Fatalf("expected ErrInvalidModerationReason for blank reason, got %v", err)
		}
	})
}

func TestAdminPromotionServiceRejectAndRemove(t *testing.T) {
	admin := Actor{AccountID: "00000000-0000-0000-0000-000000000001", Role: "admin", Status: statusActive}
	svc := NewAdminPromotionService(&fakeAdminPromotionStore{})
	postID := "00000000-0000-0000-0000-000000000010"

	t.Run("reject requires nonblank reason", func(t *testing.T) {
		if _, err := svc.Reject(context.Background(), admin, AdminDecisionRequest{PostID: postID, Revision: 1}); !errors.Is(err, ErrInvalidModerationReason) {
			t.Fatalf("expected ErrInvalidModerationReason for nil reason, got %v", err)
		}
		blank := "   "
		if _, err := svc.Reject(context.Background(), admin, AdminDecisionRequest{PostID: postID, Revision: 1, Reason: &blank}); !errors.Is(err, ErrInvalidModerationReason) {
			t.Fatalf("expected ErrInvalidModerationReason for blank reason, got %v", err)
		}
	})

	t.Run("remove requires nonblank reason", func(t *testing.T) {
		if _, err := svc.Remove(context.Background(), admin, AdminDecisionRequest{PostID: postID, Revision: 1}); !errors.Is(err, ErrInvalidModerationReason) {
			t.Fatalf("expected ErrInvalidModerationReason for nil reason, got %v", err)
		}
	})
}
