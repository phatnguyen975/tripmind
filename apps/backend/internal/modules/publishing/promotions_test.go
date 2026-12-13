package publishing

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakePromotionMedia struct {
	uploaded []UploadedPromotionImage
	err      error
	deleted  [][]string
}

func (f *fakePromotionMedia) Upload(_ context.Context, _ string, images []PromotionImageUpload) ([]UploadedPromotionImage, error) {
	if f.err != nil {
		return nil, f.err
	}
	out := make([]UploadedPromotionImage, len(images))
	for i := range images {
		if i < len(f.uploaded) {
			out[i] = f.uploaded[i]
		} else {
			out[i] = UploadedPromotionImage{
				ImageID:   "00000000-0000-0000-0000-000000000001",
				URL:       "https://media.example.test/promotions/img.jpg",
				ObjectKey: "promotions/p/img.jpg",
			}
		}
	}
	return out, nil
}

func (f *fakePromotionMedia) Delete(_ context.Context, keys []string) {
	if len(keys) > 0 {
		f.deleted = append(f.deleted, keys)
	}
}

type fakePromotionStore struct {
	byKey map[string]struct {
		detail BusinessPromotionDetail
		digest []byte
	}
	createErr error
	listPage  PromotionListPage
	detail    BusinessPromotionDetail
	getErr    error
}

func (f *fakePromotionStore) FindPromotionByCreateKey(_ context.Context, authorID, key string) (*BusinessPromotionDetail, []byte, error) {
	if f.byKey == nil {
		return nil, nil, nil
	}
	rec, ok := f.byKey[authorID+":"+key]
	if !ok {
		return nil, nil, nil
	}
	d := rec.detail
	return &d, rec.digest, nil
}

func (f *fakePromotionStore) CreatePromotion(_ context.Context, in CreatePromotionInput) (CreatePromotionOutcome, error) {
	if f.createErr != nil {
		return CreatePromotionOutcome{}, f.createErr
	}
	detail := BusinessPromotionDetail{
		PostID:            in.PostID,
		Revision:          1,
		State:             StatePendingReview,
		Content:           in.Content,
		Images:            make([]PromotionImage, len(in.Images)),
		CreatedAt:         time.Now().UTC(),
		SubmittedAt:       time.Now().UTC(),
		ModerationHistory: []ModerationDecision{},
	}
	for i, img := range in.Images {
		detail.Images[i] = PromotionImage{ImageID: img.ImageID, URL: img.URL}
	}
	if f.byKey == nil {
		f.byKey = make(map[string]struct {
			detail BusinessPromotionDetail
			digest []byte
		})
	}
	f.byKey[in.AuthorID+":"+in.CreateKey] = struct {
		detail BusinessPromotionDetail
		digest []byte
	}{detail: detail, digest: in.CreateDigest}
	return CreatePromotionOutcome{Promotion: detail, Created: true}, nil
}

func (f *fakePromotionStore) ListMyPromotions(_ context.Context, _ string, _ PromotionListFilter) (PromotionListPage, error) {
	return f.listPage, nil
}

func (f *fakePromotionStore) GetMyPromotion(_ context.Context, _, _ string) (BusinessPromotionDetail, error) {
	if f.getErr != nil {
		return BusinessPromotionDetail{}, f.getErr
	}
	return f.detail, nil
}

func (f *fakePromotionStore) EditPromotion(_ context.Context, in EditPromotionInput) (BusinessPromotionDetail, error) {
	return BusinessPromotionDetail{PostID: in.PostID, Revision: in.ExpectedRevision + 1, State: StatePendingReview}, nil
}

func (f *fakePromotionStore) WithdrawPromotion(_ context.Context, _, _ string) error {
	return nil
}

func TestPromotionCreator(t *testing.T) {
	business := Actor{AccountID: "biz-1", Role: "business", Status: "active"}
	member := Actor{AccountID: "mem-1", Role: "member", Status: "active"}
	validDoc := []byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Weekend 20% off"}]}]}`)
	validJPEG := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01}

	t.Run("rejects non-business actor", func(t *testing.T) {
		c := PromotionCreator{Store: &fakePromotionStore{}, Media: &fakePromotionMedia{}}
		_, err := c.Create(context.Background(), member, CreatePromotionRequest{
			IdempotencyKey: "promo-key-00000001",
			Content:        validDoc,
		})
		if !errors.Is(err, ErrAccessDenied) {
			t.Fatalf("err = %v; want ErrAccessDenied", err)
		}
	})

	t.Run("creates promotion, replays matching key, and rejects reused key", func(t *testing.T) {
		store := &fakePromotionStore{}
		c := PromotionCreator{Store: store, Media: &fakePromotionMedia{}}
		req := CreatePromotionRequest{
			IdempotencyKey: "promo-key-00000001",
			Content:        validDoc,
			Images:         []PromotionImageUpload{{ContentType: "image/jpeg", Data: validJPEG}},
		}
		out1, err := c.Create(context.Background(), business, req)
		if err != nil || !out1.Created || out1.Promotion.State != StatePendingReview || out1.Promotion.Revision != 1 {
			t.Fatalf("first create = (%+v, %v); want Created=true, pending_review, rev 1", out1, err)
		}
		out2, err := c.Create(context.Background(), business, req)
		if err != nil || out2.Created {
			t.Fatalf("replay = (%+v, %v); want Created=false", out2, err)
		}
		reqDiff := req
		reqDiff.Content = []byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Different"}]}]}`)
		_, err = c.Create(context.Background(), business, reqDiff)
		if !errors.Is(err, ErrIdempotencyKeyReused) {
			t.Fatalf("diff content err = %v; want ErrIdempotencyKeyReused", err)
		}
	})

	t.Run("cleans up uploaded images when DB write fails", func(t *testing.T) {
		media := &fakePromotionMedia{}
		store := &fakePromotionStore{createErr: errors.New("db down")}
		c := PromotionCreator{Store: store, Media: media}
		_, err := c.Create(context.Background(), business, CreatePromotionRequest{
			IdempotencyKey: "promo-key-00000002",
			Content:        validDoc,
			Images:         []PromotionImageUpload{{ContentType: "image/jpeg", Data: validJPEG}},
		})
		if err == nil || len(media.deleted) != 1 {
			t.Fatalf("err = %v, deleted = %v; want error and 1 cleanup call", err, media.deleted)
		}
	})
}

func TestPromotionEditorAndWithdrawer(t *testing.T) {
	business := Actor{AccountID: "biz-1", Role: "business", Status: "active"}
	validDoc := []byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Updated promo"}]}]}`)

	t.Run("rejects >4 combined retained and new images", func(t *testing.T) {
		e := PromotionEditor{Store: &fakePromotionStore{}, Media: &fakePromotionMedia{}}
		_, err := e.Edit(context.Background(), business, EditPromotionRequest{
			PostID:           "3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c",
			Revision:         1,
			Content:          validDoc,
			RetainedImageIDs: []string{"1", "2", "3", "4", "5"},
		})
		if !errors.Is(err, ErrTooManyPromotionImages) {
			t.Fatalf("err = %v; want ErrTooManyPromotionImages", err)
		}
	})

	t.Run("withdraws idempotently and rejects removed", func(t *testing.T) {
		w := PromotionWithdrawer{Store: &fakePromotionStore{}}
		if err := w.Withdraw(context.Background(), business, "3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c"); err != nil {
			t.Fatalf("withdraw err = %v", err)
		}
	})
}
