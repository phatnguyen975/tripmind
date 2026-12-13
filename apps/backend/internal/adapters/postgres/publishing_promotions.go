package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/publishingsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

func (p Publishing) FindPromotionByCreateKey(ctx context.Context, authorID, key string) (*publishing.BusinessPromotionDetail, []byte, error) {
	aid, err := uuid.Parse(authorID)
	if err != nil {
		return nil, nil, err
	}
	q := publishingsql.New(p.Pool)
	row, err := q.FindPromotionByCreateKey(ctx, publishingsql.FindPromotionByCreateKeyParams{
		AuthorID:  pgtype.UUID{Bytes: aid, Valid: true},
		CreateKey: &key,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	images, err := listRevisionImages(ctx, q, row.ID, row.CurrentRevisionNo)
	if err != nil {
		return nil, nil, err
	}
	history, err := listModerationHistory(ctx, q, row.ID)
	if err != nil {
		return nil, nil, err
	}
	detail := publishing.BusinessPromotionDetail{
		PostID:            uuid.UUID(row.ID.Bytes).String(),
		Revision:          row.CurrentRevisionNo,
		State:             row.State,
		Content:           row.Content,
		Images:            images,
		CreatedAt:         row.CreatedAt.Time.UTC(),
		SubmittedAt:       row.SubmittedAt.Time.UTC(),
		PublishedAt:       timestamptzPtr(row.VisibleSince),
		ModerationHistory: history,
	}
	return &detail, row.CreateDigest, nil
}

func (p Publishing) CreatePromotion(ctx context.Context, in publishing.CreatePromotionInput) (publishing.CreatePromotionOutcome, error) {
	pid, err := uuid.Parse(in.PostID)
	if err != nil {
		return publishing.CreatePromotionOutcome{}, err
	}
	aid, err := uuid.Parse(in.AuthorID)
	if err != nil {
		return publishing.CreatePromotionOutcome{}, err
	}
	tx, err := p.Pool.Begin(ctx)
	if err != nil {
		return publishing.CreatePromotionOutcome{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := publishingsql.New(tx)
	pgPID := pgtype.UUID{Bytes: pid, Valid: true}
	pgAID := pgtype.UUID{Bytes: aid, Valid: true}
	pgNow := pgtype.Timestamptz{Time: in.Now.UTC(), Valid: true}

	rows, err := q.InsertPromotionPost(ctx, publishingsql.InsertPromotionPostParams{
		ID:           pgPID,
		AuthorID:     pgAID,
		CreatedAt:    pgNow,
		CreateKey:    &in.CreateKey,
		CreateDigest: in.CreateDigest,
	})
	if err != nil {
		return publishing.CreatePromotionOutcome{}, err
	}
	if rows == 0 {
		return publishing.CreatePromotionOutcome{}, publishing.ErrIdempotencyKeyReused
	}

	if err := q.InsertPromotionRevision(ctx, publishingsql.InsertPromotionRevisionParams{
		PostID:      pgPID,
		RevisionNo:  1,
		Content:     in.Content,
		SubmittedAt: pgNow,
	}); err != nil {
		return publishing.CreatePromotionOutcome{}, err
	}

	outImages := make([]publishing.PromotionImage, len(in.Images))
	for i, img := range in.Images {
		imgID, err := uuid.Parse(img.ImageID)
		if err != nil {
			return publishing.CreatePromotionOutcome{}, err
		}
		if err := q.InsertPromotionRevisionImage(ctx, publishingsql.InsertPromotionRevisionImageParams{
			PostID:     pgPID,
			RevisionNo: 1,
			Position:   int16(i),
			ImageID:    pgtype.UUID{Bytes: imgID, Valid: true},
			Url:        img.URL,
		}); err != nil {
			return publishing.CreatePromotionOutcome{}, err
		}
		outImages[i] = publishing.PromotionImage{ImageID: img.ImageID, URL: img.URL}
	}

	if err := tx.Commit(ctx); err != nil {
		return publishing.CreatePromotionOutcome{}, err
	}

	return publishing.CreatePromotionOutcome{
		Promotion: publishing.BusinessPromotionDetail{
			PostID:            in.PostID,
			Revision:          1,
			State:             publishing.StatePendingReview,
			Content:           in.Content,
			Images:            outImages,
			CreatedAt:         in.Now.UTC(),
			SubmittedAt:       in.Now.UTC(),
			PublishedAt:       nil,
			ModerationHistory: []publishing.ModerationDecision{},
		},
		Created: true,
	}, nil
}

func (p Publishing) ListMyPromotions(ctx context.Context, authorID string, filter publishing.PromotionListFilter) (publishing.PromotionListPage, error) {
	aid, err := uuid.Parse(authorID)
	if err != nil {
		return publishing.PromotionListPage{}, err
	}
	var beforeTime pgtype.Timestamptz
	var beforeID pgtype.UUID
	if filter.BeforeTime != nil && filter.BeforeID != nil {
		bid, err := uuid.Parse(*filter.BeforeID)
		if err != nil {
			return publishing.PromotionListPage{}, err
		}
		beforeTime = pgtype.Timestamptz{Time: filter.BeforeTime.UTC(), Valid: true}
		beforeID = pgtype.UUID{Bytes: bid, Valid: true}
	}

	q := publishingsql.New(p.Pool)
	rows, err := q.ListMyPromotions(ctx, publishingsql.ListMyPromotionsParams{
		AuthorID:   pgtype.UUID{Bytes: aid, Valid: true},
		Limit:      int32(filter.Limit + 1),
		State:      filter.State,
		BeforeTime: beforeTime,
		BeforeID:   beforeID,
	})
	if err != nil {
		return publishing.PromotionListPage{}, err
	}

	var nextCursor *string
	if len(rows) > filter.Limit {
		rows = rows[:filter.Limit]
		last := rows[len(rows)-1]
		c := publishing.EncodePromotionCursor(last.CreatedAt.Time.UTC(), uuid.UUID(last.ID.Bytes).String())
		nextCursor = &c
	}

	items := make([]publishing.BusinessPromotionSummary, len(rows))
	for i, r := range rows {
		images, err := listRevisionImages(ctx, q, r.ID, r.CurrentRevisionNo)
		if err != nil {
			return publishing.PromotionListPage{}, err
		}
		var latest *publishing.ModerationDecision
		if r.LatestDecisionID.Valid {
			latest = &publishing.ModerationDecision{
				ID:         uuid.UUID(r.LatestDecisionID.Bytes).String(),
				Revision:   r.LatestDecisionRevision,
				Decision:   r.LatestDecision,
				RecordedAt: r.LatestDecisionRecordedAt.Time.UTC(),
				Reason:     r.LatestDecisionReason,
			}
		}
		items[i] = publishing.BusinessPromotionSummary{
			PostID:         uuid.UUID(r.ID.Bytes).String(),
			Revision:       r.CurrentRevisionNo,
			State:          r.State,
			Content:        r.Content,
			Images:         images,
			CreatedAt:      r.CreatedAt.Time.UTC(),
			SubmittedAt:    r.SubmittedAt.Time.UTC(),
			PublishedAt:    timestamptzPtr(r.VisibleSince),
			LatestDecision: latest,
		}
	}
	return publishing.PromotionListPage{Items: items, NextCursor: nextCursor}, nil
}

func (p Publishing) GetMyPromotion(ctx context.Context, authorID, postID string) (publishing.BusinessPromotionDetail, error) {
	pid, err := uuid.Parse(postID)
	if err != nil {
		return publishing.BusinessPromotionDetail{}, publishing.ErrPostNotFound
	}
	aid, err := uuid.Parse(authorID)
	if err != nil {
		return publishing.BusinessPromotionDetail{}, publishing.ErrPostNotFound
	}
	q := publishingsql.New(p.Pool)
	row, err := q.GetMyPromotion(ctx, publishingsql.GetMyPromotionParams{
		ID:       pgtype.UUID{Bytes: pid, Valid: true},
		AuthorID: pgtype.UUID{Bytes: aid, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return publishing.BusinessPromotionDetail{}, publishing.ErrPostNotFound
	}
	if err != nil {
		return publishing.BusinessPromotionDetail{}, err
	}
	images, err := listRevisionImages(ctx, q, row.ID, row.CurrentRevisionNo)
	if err != nil {
		return publishing.BusinessPromotionDetail{}, err
	}
	history, err := listModerationHistory(ctx, q, row.ID)
	if err != nil {
		return publishing.BusinessPromotionDetail{}, err
	}
	return publishing.BusinessPromotionDetail{
		PostID:            uuid.UUID(row.ID.Bytes).String(),
		Revision:          row.CurrentRevisionNo,
		State:             row.State,
		Content:           row.Content,
		Images:            images,
		CreatedAt:         row.CreatedAt.Time.UTC(),
		SubmittedAt:       row.SubmittedAt.Time.UTC(),
		PublishedAt:       timestamptzPtr(row.VisibleSince),
		ModerationHistory: history,
	}, nil
}

func listRevisionImages(ctx context.Context, q *publishingsql.Queries, postID pgtype.UUID, revisionNo int64) ([]publishing.PromotionImage, error) {
	rows, err := q.ListPromotionRevisionImages(ctx, publishingsql.ListPromotionRevisionImagesParams{
		PostID:     postID,
		RevisionNo: revisionNo,
	})
	if err != nil {
		return nil, err
	}
	out := make([]publishing.PromotionImage, len(rows))
	for i, r := range rows {
		out[i] = publishing.PromotionImage{
			ImageID: uuid.UUID(r.ImageID.Bytes).String(),
			URL:     r.Url,
		}
	}
	return out, nil
}

func listModerationHistory(ctx context.Context, q *publishingsql.Queries, postID pgtype.UUID) ([]publishing.ModerationDecision, error) {
	rows, err := q.ListPromotionModerationHistory(ctx, postID)
	if err != nil {
		return nil, err
	}
	out := make([]publishing.ModerationDecision, len(rows))
	for i, r := range rows {
		out[i] = publishing.ModerationDecision{
			ID:         uuid.UUID(r.ID.Bytes).String(),
			Revision:   r.RevisionNo,
			Decision:   r.Decision,
			RecordedAt: r.RecordedAt.Time.UTC(),
			Reason:     r.Reason,
		}
	}
	return out, nil
}

func timestamptzPtr(ts pgtype.Timestamptz) *time.Time {
	if !ts.Valid {
		return nil
	}
	t := ts.Time.UTC()
	return &t
}
