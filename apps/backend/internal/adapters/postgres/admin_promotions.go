package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/publishingsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

func (p Publishing) ListAdminPromotions(ctx context.Context, filter publishing.AdminPromotionFilter) ([]publishing.AdminPromotionSummary, error) {
	q := publishingsql.New(p.Pool)
	if filter.OldestFirst {
		rows, err := q.ListAdminPromotionsAsc(ctx, publishingsql.ListAdminPromotionsAscParams{
			Limit:     int32(filter.Limit),
			AfterTime: toPgTimestamptz(filter.CursorTime),
			AfterID:   toPgUUID(filter.CursorID),
		})
		if err != nil {
			return nil, fmt.Errorf("list admin promotions asc: %w", err)
		}
		out := make([]publishing.AdminPromotionSummary, 0, len(rows))
		for _, r := range rows {
			imgs, err := listRevisionImages(ctx, q, r.ID, r.CurrentRevisionNo)
			if err != nil {
				return nil, err
			}
			out = append(out, publishing.AdminPromotionSummary{
				PostID:   uuid.UUID(r.ID.Bytes).String(),
				Revision: r.CurrentRevisionNo,
				State:    r.State,
				Author: publishing.PromotionAuthor{
					AccountID:   uuid.UUID(r.AuthorID.Bytes).String(),
					DisplayName: r.AuthorDisplayName,
					AvatarURL:   r.AuthorAvatarUrl,
					Status:      r.AuthorStatus,
				},
				Content:     r.Content,
				Images:      imgs,
				CreatedAt:   r.CreatedAt.Time.UTC(),
				SubmittedAt: r.SubmittedAt.Time.UTC(),
				PublishedAt: timestamptzPtr(r.VisibleSince),
				LatestDecision: mapAdminLatestDecision(
					r.LatestDecisionID,
					r.LatestDecisionRevision,
					r.LatestDecision,
					r.LatestDecisionRecordedAt,
					r.LatestDecisionReason,
					r.LatestDecisionAdminID,
					r.LatestDecisionAdminDisplayName,
					r.LatestDecisionAdminEmail,
				),
			})
		}
		return out, nil
	}

	rows, err := q.ListAdminPromotionsDesc(ctx, publishingsql.ListAdminPromotionsDescParams{
		Limit:      int32(filter.Limit),
		State:      filter.State,
		BeforeTime: toPgTimestamptz(filter.CursorTime),
		BeforeID:   toPgUUID(filter.CursorID),
	})
	if err != nil {
		return nil, fmt.Errorf("list admin promotions desc: %w", err)
	}
	out := make([]publishing.AdminPromotionSummary, 0, len(rows))
	for _, r := range rows {
		imgs, err := listRevisionImages(ctx, q, r.ID, r.CurrentRevisionNo)
		if err != nil {
			return nil, err
		}
		out = append(out, publishing.AdminPromotionSummary{
			PostID:   uuid.UUID(r.ID.Bytes).String(),
			Revision: r.CurrentRevisionNo,
			State:    r.State,
			Author: publishing.PromotionAuthor{
				AccountID:   uuid.UUID(r.AuthorID.Bytes).String(),
				DisplayName: r.AuthorDisplayName,
				AvatarURL:   r.AuthorAvatarUrl,
				Status:      r.AuthorStatus,
			},
			Content:     r.Content,
			Images:      imgs,
			CreatedAt:   r.CreatedAt.Time.UTC(),
			SubmittedAt: r.SubmittedAt.Time.UTC(),
			PublishedAt: timestamptzPtr(r.VisibleSince),
			LatestDecision: mapAdminLatestDecision(
				r.LatestDecisionID,
				r.LatestDecisionRevision,
				r.LatestDecision,
				r.LatestDecisionRecordedAt,
				r.LatestDecisionReason,
				r.LatestDecisionAdminID,
				r.LatestDecisionAdminDisplayName,
				r.LatestDecisionAdminEmail,
			),
		})
	}
	return out, nil
}

func (p Publishing) GetAdminPromotion(ctx context.Context, postID string) (publishing.AdminPromotionDetail, error) {
	pid, err := uuid.Parse(postID)
	if err != nil {
		return publishing.AdminPromotionDetail{}, publishing.ErrPostNotFound
	}
	return loadAdminPromotionDetail(ctx, publishingsql.New(p.Pool), pgtype.UUID{Bytes: pid, Valid: true})
}

func loadAdminPromotionDetail(ctx context.Context, q *publishingsql.Queries, pid pgtype.UUID) (publishing.AdminPromotionDetail, error) {
	row, err := q.GetAdminPromotion(ctx, pid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return publishing.AdminPromotionDetail{}, publishing.ErrPostNotFound
		}
		return publishing.AdminPromotionDetail{}, fmt.Errorf("get admin promotion: %w", err)
	}

	revRows, err := q.ListPromotionRevisions(ctx, pid)
	if err != nil {
		return publishing.AdminPromotionDetail{}, fmt.Errorf("list promotion revisions: %w", err)
	}
	revisions := make([]publishing.PromotionRevisionItem, 0, len(revRows))
	for _, rv := range revRows {
		imgs, err := listRevisionImages(ctx, q, pid, rv.RevisionNo)
		if err != nil {
			return publishing.AdminPromotionDetail{}, fmt.Errorf("list promotion revision images: %w", err)
		}
		revisions = append(revisions, publishing.PromotionRevisionItem{
			Revision:    rv.RevisionNo,
			Content:     rv.Content,
			Images:      imgs,
			SubmittedAt: rv.SubmittedAt.Time.UTC(),
		})
	}

	histRows, err := q.ListAdminPromotionModerationHistory(ctx, pid)
	if err != nil {
		return publishing.AdminPromotionDetail{}, fmt.Errorf("list admin moderation history: %w", err)
	}
	history := make([]publishing.AdminModerationDecision, 0, len(histRows))
	for _, h := range histRows {
		history = append(history, publishing.AdminModerationDecision{
			ID:         uuid.UUID(h.ID.Bytes).String(),
			Revision:   h.RevisionNo,
			Decision:   h.Decision,
			RecordedAt: h.RecordedAt.Time.UTC(),
			Reason:     h.Reason,
			ActedBy: publishing.AdminActor{
				AccountID:   uuid.UUID(h.AdminID.Bytes).String(),
				DisplayName: h.AdminDisplayName,
				Email:       h.AdminEmail,
			},
		})
	}

	return publishing.AdminPromotionDetail{
		PostID:   uuid.UUID(row.ID.Bytes).String(),
		Revision: row.CurrentRevisionNo,
		State:    row.State,
		Author: publishing.PromotionAuthor{
			AccountID:   uuid.UUID(row.AuthorID.Bytes).String(),
			DisplayName: row.AuthorDisplayName,
			AvatarURL:   row.AuthorAvatarUrl,
			Status:      row.AuthorStatus,
		},
		CreatedAt:         row.CreatedAt.Time.UTC(),
		SubmittedAt:       row.SubmittedAt.Time.UTC(),
		PublishedAt:       timestamptzPtr(row.VisibleSince),
		Revisions:         revisions,
		ModerationHistory: history,
	}, nil
}

func toPgTimestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}

func toPgUUID(s *string) pgtype.UUID {
	if s == nil {
		return pgtype.UUID{}
	}
	id, err := uuid.Parse(*s)
	if err != nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: id, Valid: true}
}

func mapAdminLatestDecision(
	id pgtype.UUID,
	rev int64,
	decision string,
	recordedAt pgtype.Timestamptz,
	reason *string,
	adminID pgtype.UUID,
	adminDisplayName string,
	adminEmail string,
) *publishing.AdminModerationDecision {
	if !id.Valid || decision == "" || !recordedAt.Valid || !adminID.Valid {
		return nil
	}
	return &publishing.AdminModerationDecision{
		ID:         uuid.UUID(id.Bytes).String(),
		Revision:   rev,
		Decision:   decision,
		RecordedAt: recordedAt.Time.UTC(),
		Reason:     reason,
		ActedBy: publishing.AdminActor{
			AccountID:   uuid.UUID(adminID.Bytes).String(),
			DisplayName: adminDisplayName,
			Email:       adminEmail,
		},
	}
}

func (p Publishing) ApprovePromotion(ctx context.Context, in publishing.AdminModerationInput) (publishing.AdminPromotionDetail, error) {
	pid, err := uuid.Parse(in.PostID)
	if err != nil {
		return publishing.AdminPromotionDetail{}, publishing.ErrPostNotFound
	}
	aid, err := uuid.Parse(in.AdminID)
	if err != nil {
		return publishing.AdminPromotionDetail{}, publishing.ErrAccessDenied
	}
	eid, err := uuid.Parse(in.EventID)
	if err != nil {
		return publishing.AdminPromotionDetail{}, fmt.Errorf("parse event id: %w", err)
	}

	tx, err := p.Pool.Begin(ctx)
	if err != nil {
		return publishing.AdminPromotionDetail{}, fmt.Errorf("begin approve tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := publishingsql.New(tx)
	pgPID := pgtype.UUID{Bytes: pid, Valid: true}

	locked, err := q.LockPromotionForModeration(ctx, pgPID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return publishing.AdminPromotionDetail{}, publishing.ErrPostNotFound
		}
		return publishing.AdminPromotionDetail{}, fmt.Errorf("lock promotion: %w", err)
	}
	if locked.State != publishing.StatePendingReview {
		return publishing.AdminPromotionDetail{}, publishing.ErrPromotionStateConflict
	}

	ownerStatus, err := q.LockAccountStatusForShare(ctx, locked.AuthorID)
	if err != nil {
		return publishing.AdminPromotionDetail{}, fmt.Errorf("lock owner account: %w", err)
	}
	if ownerStatus != "active" {
		return publishing.AdminPromotionDetail{}, publishing.ErrPromotionOwnerSuspended
	}

	if locked.CurrentRevisionNo != in.ExpectedRevision {
		current, err := loadAdminPromotionDetail(ctx, q, pgPID)
		if err != nil {
			return publishing.AdminPromotionDetail{}, err
		}
		return publishing.AdminPromotionDetail{}, &publishing.AdminPromotionStaleError{Current: current}
	}

	now := pgtype.Timestamptz{Time: in.Now.UTC(), Valid: true}
	if err := q.ApprovePromotionPost(ctx, publishingsql.ApprovePromotionPostParams{
		ID:           pgPID,
		VisibleSince: now,
	}); err != nil {
		return publishing.AdminPromotionDetail{}, fmt.Errorf("approve promotion post: %w", err)
	}
	if err := q.InsertModerationEvent(ctx, publishingsql.InsertModerationEventParams{
		ID:         pgtype.UUID{Bytes: eid, Valid: true},
		PostID:     pgPID,
		RevisionNo: locked.CurrentRevisionNo,
		AdminID:    pgtype.UUID{Bytes: aid, Valid: true},
		Decision:   "approve",
		RecordedAt: now,
		Reason:     in.Reason,
	}); err != nil {
		return publishing.AdminPromotionDetail{}, fmt.Errorf("insert approve event: %w", err)
	}

	detail, err := loadAdminPromotionDetail(ctx, q, pgPID)
	if err != nil {
		return publishing.AdminPromotionDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return publishing.AdminPromotionDetail{}, fmt.Errorf("commit approve tx: %w", err)
	}
	return detail, nil
}

func (p Publishing) RejectPromotion(ctx context.Context, in publishing.AdminModerationInput) (publishing.AdminPromotionDetail, error) {
	return p.moderatePromotionState(ctx, in, publishing.StatePendingReview, "reject", func(q *publishingsql.Queries, pgPID pgtype.UUID) error {
		return q.RejectPromotionPost(ctx, pgPID)
	})
}

func (p Publishing) RemovePromotion(ctx context.Context, in publishing.AdminModerationInput) (publishing.AdminPromotionDetail, error) {
	return p.moderatePromotionState(ctx, in, publishing.StatePublished, "remove", func(q *publishingsql.Queries, pgPID pgtype.UUID) error {
		return q.RemovePromotionPost(ctx, pgPID)
	})
}

func (p Publishing) moderatePromotionState(
	ctx context.Context,
	in publishing.AdminModerationInput,
	requiredState string,
	decision string,
	updateFn func(q *publishingsql.Queries, pgPID pgtype.UUID) error,
) (publishing.AdminPromotionDetail, error) {
	pid, err := uuid.Parse(in.PostID)
	if err != nil {
		return publishing.AdminPromotionDetail{}, publishing.ErrPostNotFound
	}
	aid, err := uuid.Parse(in.AdminID)
	if err != nil {
		return publishing.AdminPromotionDetail{}, publishing.ErrAccessDenied
	}
	eid, err := uuid.Parse(in.EventID)
	if err != nil {
		return publishing.AdminPromotionDetail{}, fmt.Errorf("parse event id: %w", err)
	}

	tx, err := p.Pool.Begin(ctx)
	if err != nil {
		return publishing.AdminPromotionDetail{}, fmt.Errorf("begin %s tx: %w", decision, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := publishingsql.New(tx)
	pgPID := pgtype.UUID{Bytes: pid, Valid: true}

	locked, err := q.LockPromotionForModeration(ctx, pgPID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return publishing.AdminPromotionDetail{}, publishing.ErrPostNotFound
		}
		return publishing.AdminPromotionDetail{}, fmt.Errorf("lock promotion: %w", err)
	}
	if locked.State != requiredState {
		return publishing.AdminPromotionDetail{}, publishing.ErrPromotionStateConflict
	}
	if locked.CurrentRevisionNo != in.ExpectedRevision {
		current, err := loadAdminPromotionDetail(ctx, q, pgPID)
		if err != nil {
			return publishing.AdminPromotionDetail{}, err
		}
		return publishing.AdminPromotionDetail{}, &publishing.AdminPromotionStaleError{Current: current}
	}

	if err := updateFn(q, pgPID); err != nil {
		return publishing.AdminPromotionDetail{}, fmt.Errorf("%s promotion post: %w", decision, err)
	}
	if err := q.InsertModerationEvent(ctx, publishingsql.InsertModerationEventParams{
		ID:         pgtype.UUID{Bytes: eid, Valid: true},
		PostID:     pgPID,
		RevisionNo: locked.CurrentRevisionNo,
		AdminID:    pgtype.UUID{Bytes: aid, Valid: true},
		Decision:   decision,
		RecordedAt: pgtype.Timestamptz{Time: in.Now.UTC(), Valid: true},
		Reason:     in.Reason,
	}); err != nil {
		return publishing.AdminPromotionDetail{}, fmt.Errorf("insert %s event: %w", decision, err)
	}

	detail, err := loadAdminPromotionDetail(ctx, q, pgPID)
	if err != nil {
		return publishing.AdminPromotionDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return publishing.AdminPromotionDetail{}, fmt.Errorf("commit %s tx: %w", decision, err)
	}
	return detail, nil
}
