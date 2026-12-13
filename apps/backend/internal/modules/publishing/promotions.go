package publishing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	roleBusiness = "business"

	KindPromotion = "promotion"

	StatePendingReview = "pending_review"
	StatePublished     = "published"
	StateRejected      = "rejected"
	StateWithdrawn     = "withdrawn"
	StateRemoved       = "removed"

	MaxPromotionImages     = 4
	MaxPromotionImageBytes = 2 * 1024 * 1024
)

var (
	ErrMediaUploadUnavailable = errors.New("media upload unavailable")
	ErrInvalidPromotionQuery  = errors.New("invalid promotion query")
	ErrPromotionImageTooLarge = errors.New("promotion image too large")
	ErrTooManyPromotionImages = errors.New("too many promotion images")
	ErrInvalidPromotionImage  = errors.New("invalid promotion image")
	ErrPromotionStateConflict = errors.New("promotion state conflict")
	ErrInvalidRetainedImages  = errors.New("invalid retained image ids")
	ErrInvalidRevision        = errors.New("invalid revision")
)

type PromotionStaleError struct {
	Current BusinessPromotionDetail
}

func (e *PromotionStaleError) Error() string { return "promotion revision is stale" }

// EligibleBusiness reports whether the actor is an active business account.
func EligibleBusiness(actor Actor) bool {
	return actor.AccountID != "" && actor.Role == roleBusiness && actor.Status == statusActive
}

type PromotionImage struct {
	ImageID string
	URL     string
}

type PromotionImageUpload struct {
	ContentType string
	Data        []byte
}

type UploadedPromotionImage struct {
	ImageID   string
	URL       string
	ObjectKey string
}

type ModerationDecision struct {
	ID         string
	Revision   int64
	Decision   string
	RecordedAt time.Time
	Reason     *string
}

type BusinessPromotionSummary struct {
	PostID         string
	Revision       int64
	State          string
	Content        []byte
	Images         []PromotionImage
	CreatedAt      time.Time
	SubmittedAt    time.Time
	PublishedAt    *time.Time
	LatestDecision *ModerationDecision
}

type BusinessPromotionDetail struct {
	PostID            string
	Revision          int64
	State             string
	Content           []byte
	Images            []PromotionImage
	CreatedAt         time.Time
	SubmittedAt       time.Time
	PublishedAt       *time.Time
	ModerationHistory []ModerationDecision
}

type CreatePromotionRequest struct {
	IdempotencyKey string
	Content        []byte
	Images         []PromotionImageUpload
}

type CreatePromotionOutcome struct {
	Promotion BusinessPromotionDetail
	Created   bool
}

type CreatePromotionInput struct {
	PostID       string
	AuthorID     string
	CreateKey    string
	CreateDigest []byte
	Content      []byte
	Images       []UploadedPromotionImage
	Now          time.Time
}

type PromotionListQuery struct {
	State  string
	Limit  int
	Cursor string
}

type PromotionListFilter struct {
	State      *string
	Limit      int
	BeforeTime *time.Time
	BeforeID   *string
}

type PromotionListPage struct {
	Items      []BusinessPromotionSummary
	NextCursor *string
}

type PromotionMediaStore interface {
	Upload(ctx context.Context, postID string, images []PromotionImageUpload) ([]UploadedPromotionImage, error)
	Delete(ctx context.Context, objectKeys []string)
}

type PromotionStore interface {
	FindPromotionByCreateKey(ctx context.Context, authorID, key string) (*BusinessPromotionDetail, []byte, error)
	CreatePromotion(ctx context.Context, in CreatePromotionInput) (CreatePromotionOutcome, error)
	ListMyPromotions(ctx context.Context, authorID string, filter PromotionListFilter) (PromotionListPage, error)
	GetMyPromotion(ctx context.Context, authorID, postID string) (BusinessPromotionDetail, error)
	EditPromotion(ctx context.Context, in EditPromotionInput) (BusinessPromotionDetail, error)
	WithdrawPromotion(ctx context.Context, authorID, postID string) error
}

type EditPromotionRequest struct {
	PostID           string
	Revision         int64
	Content          []byte
	RetainedImageIDs []string
	Images           []PromotionImageUpload
}

type EditPromotionInput struct {
	PostID           string
	AuthorID         string
	ExpectedRevision int64
	Content          []byte
	RetainedImageIDs []string
	NewImages        []UploadedPromotionImage
	Now              time.Time
}

type PromotionEditor struct {
	Store PromotionStore
	Media PromotionMediaStore
}

func (e PromotionEditor) Edit(ctx context.Context, actor Actor, req EditPromotionRequest) (BusinessPromotionDetail, error) {
	if !EligibleBusiness(actor) {
		return BusinessPromotionDetail{}, ErrAccessDenied
	}
	if _, err := uuid.Parse(req.PostID); err != nil {
		return BusinessPromotionDetail{}, ErrPostNotFound
	}
	if req.Revision < 1 {
		return BusinessPromotionDetail{}, ErrInvalidRevision
	}
	if len(req.RetainedImageIDs)+len(req.Images) > MaxPromotionImages {
		return BusinessPromotionDetail{}, ErrTooManyPromotionImages
	}
	if err := validatePromotionImageInputs(req.Images); err != nil {
		return BusinessPromotionDetail{}, err
	}
	mc, fields := ValidateMomentContent(req.Content)
	if len(fields) > 0 {
		return BusinessPromotionDetail{}, &InvalidContentError{Fields: fields}
	}

	var uploaded []UploadedPromotionImage
	var uploadErr error
	if len(req.Images) > 0 {
		if e.Media == nil {
			return BusinessPromotionDetail{}, ErrMediaUploadUnavailable
		}
		uploaded, uploadErr = e.Media.Upload(ctx, req.PostID, req.Images)
		if uploadErr != nil {
			return BusinessPromotionDetail{}, ErrMediaUploadUnavailable
		}
	}

	out, err := e.Store.EditPromotion(ctx, EditPromotionInput{
		PostID:           req.PostID,
		AuthorID:         actor.AccountID,
		ExpectedRevision: req.Revision,
		Content:          mc.Document,
		RetainedImageIDs: req.RetainedImageIDs,
		NewImages:        uploaded,
		Now:              time.Now().UTC(),
	})
	if err != nil {
		if e.Media != nil && len(uploaded) > 0 {
			keys := make([]string, len(uploaded))
			for i, u := range uploaded {
				keys[i] = u.ObjectKey
			}
			e.Media.Delete(ctx, keys)
		}
		return BusinessPromotionDetail{}, err
	}
	return out, nil
}

type PromotionWithdrawer struct {
	Store PromotionStore
}

func (w PromotionWithdrawer) Withdraw(ctx context.Context, actor Actor, postID string) error {
	if !EligibleBusiness(actor) {
		return ErrAccessDenied
	}
	if _, err := uuid.Parse(postID); err != nil {
		return ErrPostNotFound
	}
	return w.Store.WithdrawPromotion(ctx, actor.AccountID, postID)
}

type PromotionCreator struct {
	Store PromotionStore
	Media PromotionMediaStore
}

func (c PromotionCreator) Create(ctx context.Context, actor Actor, req CreatePromotionRequest) (CreatePromotionOutcome, error) {
	if !EligibleBusiness(actor) {
		return CreatePromotionOutcome{}, ErrAccessDenied
	}
	if !ValidIdempotencyKey(req.IdempotencyKey) {
		return CreatePromotionOutcome{}, ErrInvalidIdempotencyKey
	}
	if err := validatePromotionImageInputs(req.Images); err != nil {
		return CreatePromotionOutcome{}, err
	}
	mc, fields := ValidateMomentContent(req.Content)
	if len(fields) > 0 {
		return CreatePromotionOutcome{}, &InvalidContentError{Fields: fields}
	}
	digest := promotionCreateDigest(mc.Digest, req.Images)

	if existing, existingDigest, err := c.Store.FindPromotionByCreateKey(ctx, actor.AccountID, req.IdempotencyKey); err != nil {
		return CreatePromotionOutcome{}, err
	} else if existing != nil {
		if !bytes.Equal(existingDigest, digest) {
			return CreatePromotionOutcome{}, ErrIdempotencyKeyReused
		}
		return CreatePromotionOutcome{Promotion: *existing, Created: false}, nil
	}

	postID := uuid.NewString()
	var uploaded []UploadedPromotionImage
	var uploadErr error
	if len(req.Images) > 0 {
		if c.Media == nil {
			return CreatePromotionOutcome{}, ErrMediaUploadUnavailable
		}
		uploaded, uploadErr = c.Media.Upload(ctx, postID, req.Images)
		if uploadErr != nil {
			return CreatePromotionOutcome{}, ErrMediaUploadUnavailable
		}
	}

	out, err := c.Store.CreatePromotion(ctx, CreatePromotionInput{
		PostID:       postID,
		AuthorID:     actor.AccountID,
		CreateKey:    req.IdempotencyKey,
		CreateDigest: digest,
		Content:      mc.Document,
		Images:       uploaded,
		Now:          time.Now().UTC(),
	})
	if err != nil {
		keys := make([]string, len(uploaded))
		for i, u := range uploaded {
			keys[i] = u.ObjectKey
		}
		if c.Media != nil && len(keys) > 0 {
			c.Media.Delete(ctx, keys)
		}
		if errors.Is(err, ErrIdempotencyKeyReused) {
			if existing, existingDigest, findErr := c.Store.FindPromotionByCreateKey(ctx, actor.AccountID, req.IdempotencyKey); findErr == nil && existing != nil {
				if bytes.Equal(existingDigest, digest) {
					return CreatePromotionOutcome{Promotion: *existing, Created: false}, nil
				}
				return CreatePromotionOutcome{}, ErrIdempotencyKeyReused
			}
		}
		return CreatePromotionOutcome{}, err
	}
	return out, nil
}

type PromotionLister struct {
	Store PromotionStore
}

func (l PromotionLister) List(ctx context.Context, actor Actor, q PromotionListQuery) (PromotionListPage, error) {
	if !EligibleBusiness(actor) {
		return PromotionListPage{}, ErrAccessDenied
	}
	limit := q.Limit
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 50 {
		return PromotionListPage{}, ErrInvalidPromotionQuery
	}
	var statePtr *string
	if q.State != "" {
		switch q.State {
		case StatePendingReview, StatePublished, StateRejected, StateWithdrawn, StateRemoved:
			s := q.State
			statePtr = &s
		default:
			return PromotionListPage{}, ErrInvalidPromotionQuery
		}
	}
	var beforeTime *time.Time
	var beforeID *string
	if q.Cursor != "" {
		t, id, err := decodePromotionCursor(q.Cursor)
		if err != nil {
			return PromotionListPage{}, ErrInvalidPromotionQuery
		}
		beforeTime = &t
		beforeID = &id
	}
	return l.Store.ListMyPromotions(ctx, actor.AccountID, PromotionListFilter{
		State:      statePtr,
		Limit:      limit,
		BeforeTime: beforeTime,
		BeforeID:   beforeID,
	})
}

type PromotionReader struct {
	Store PromotionStore
}

func (r PromotionReader) Get(ctx context.Context, actor Actor, postID string) (BusinessPromotionDetail, error) {
	if !EligibleBusiness(actor) {
		return BusinessPromotionDetail{}, ErrAccessDenied
	}
	if _, err := uuid.Parse(postID); err != nil {
		return BusinessPromotionDetail{}, ErrPostNotFound
	}
	return r.Store.GetMyPromotion(ctx, actor.AccountID, postID)
}

func validatePromotionImageInputs(images []PromotionImageUpload) error {
	if len(images) > MaxPromotionImages {
		return ErrTooManyPromotionImages
	}
	for _, img := range images {
		if len(img.Data) > MaxPromotionImageBytes {
			return ErrPromotionImageTooLarge
		}
		if len(img.Data) == 0 {
			return ErrInvalidPromotionImage
		}
		detected := http.DetectContentType(img.Data)
		if detected != "image/jpeg" && detected != "image/png" && detected != "image/webp" {
			return ErrInvalidPromotionImage
		}
		if trimmed := strings.TrimSpace(strings.Split(img.ContentType, ";")[0]); trimmed != "" && trimmed != "application/octet-stream" {
			if !strings.EqualFold(trimmed, detected) {
				return ErrInvalidPromotionImage
			}
		}
	}
	return nil
}

func promotionCreateDigest(contentDigest [sha256.Size]byte, images []PromotionImageUpload) []byte {
	h := sha256.New()
	h.Write(contentDigest[:])
	for _, img := range images {
		ih := sha256.Sum256(img.Data)
		h.Write(ih[:])
	}
	return h.Sum(nil)
}

type promotionCursorPayload struct {
	T time.Time `json:"t"`
	I string    `json:"i"`
}

func EncodePromotionCursor(t time.Time, id string) string {
	b, _ := json.Marshal(promotionCursorPayload{T: t.UTC(), I: id})
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodePromotionCursor(raw string) (time.Time, string, error) {
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return time.Time{}, "", err
	}
	var p promotionCursorPayload
	if err := json.Unmarshal(b, &p); err != nil || p.I == "" || p.T.IsZero() {
		return time.Time{}, "", errors.New("invalid cursor")
	}
	if _, err := uuid.Parse(p.I); err != nil {
		return time.Time{}, "", err
	}
	return p.T, p.I, nil
}
