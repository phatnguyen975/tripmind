package publishingapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

const (
	promotionsPath             = "/promotions"
	maxPromotionMultipartBytes = 10 * 1024 * 1024 // 4 * 2 MiB images + content + multipart overhead
)

type PromotionCreator interface {
	Create(ctx context.Context, actor publishing.Actor, req publishing.CreatePromotionRequest) (publishing.CreatePromotionOutcome, error)
}

type PromotionLister interface {
	List(ctx context.Context, actor publishing.Actor, q publishing.PromotionListQuery) (publishing.PromotionListPage, error)
}

type PromotionReader interface {
	Get(ctx context.Context, actor publishing.Actor, postID string) (publishing.BusinessPromotionDetail, error)
}

type PromotionEditor interface {
	Edit(ctx context.Context, actor publishing.Actor, req publishing.EditPromotionRequest) (publishing.BusinessPromotionDetail, error)
}

type PromotionWithdrawer interface {
	Withdraw(ctx context.Context, actor publishing.Actor, postID string) error
}

type promotionImageWire struct {
	ImageID string `json:"imageId"`
	URL     string `json:"url"`
}

type moderationDecisionWire struct {
	ID         string  `json:"id"`
	Revision   int64   `json:"revision"`
	Decision   string  `json:"decision"`
	RecordedAt string  `json:"recordedAt"`
	Reason     *string `json:"reason"`
}

type businessPromotionSummaryWire struct {
	PostID         string                  `json:"postId"`
	Revision       int64                   `json:"revision"`
	State          string                  `json:"state"`
	Content        json.RawMessage         `json:"content"`
	Images         []promotionImageWire    `json:"images"`
	CreatedAt      string                  `json:"createdAt"`
	SubmittedAt    string                  `json:"submittedAt"`
	PublishedAt    *string                 `json:"publishedAt"`
	LatestDecision *moderationDecisionWire `json:"latestDecision"`
}

type businessPromotionDetailWire struct {
	PostID            string                   `json:"postId"`
	Revision          int64                    `json:"revision"`
	State             string                   `json:"state"`
	Content           json.RawMessage          `json:"content"`
	Images            []promotionImageWire     `json:"images"`
	CreatedAt         string                   `json:"createdAt"`
	SubmittedAt       string                   `json:"submittedAt"`
	PublishedAt       *string                  `json:"publishedAt"`
	ModerationHistory []moderationDecisionWire `json:"moderationHistory"`
}

func registerCreatePromotion(router *gin.Engine, auth accounts.Authorization, creator PromotionCreator) {
	router.POST(promotionsPath, requireBusiness(auth), func(c *gin.Context) {
		actor := c.MustGet(publishingActorKey).(publishing.Actor)
		ct := strings.ToLower(strings.TrimSpace(c.GetHeader("Content-Type")))
		if !strings.HasPrefix(ct, "multipart/form-data") {
			writePromoProblem(c, http.StatusUnsupportedMediaType, "unsupported-media-type", "Unsupported media type", "Content-Type must be multipart/form-data.")
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxPromotionMultipartBytes)
		if err := c.Request.ParseMultipartForm(maxPromotionMultipartBytes); err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				writePromoProblem(c, http.StatusRequestEntityTooLarge, "payload-too-large", "Payload too large", "Request body exceeds the maximum allowed size.")
				return
			}
			writePromoProblem(c, http.StatusBadRequest, "invalid-multipart", "Invalid multipart request", "Could not parse multipart/form-data body.")
			return
		}
		defer func() {
			if c.Request.MultipartForm != nil {
				_ = c.Request.MultipartForm.RemoveAll()
			}
		}()

		idemKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
		if !publishing.ValidIdempotencyKey(idemKey) {
			writePromoProblem(c, http.StatusBadRequest, "invalid-idempotency-key", "Invalid idempotency key", "Idempotency-Key header must be 16 to 128 letters, digits, hyphens, or underscores.")
			return
		}

		contentStr := c.Request.FormValue("content")
		if contentStr == "" || !json.Valid([]byte(contentStr)) {
			writePromoProblem(c, http.StatusBadRequest, "invalid-json", "Invalid JSON content", "content must be a valid JSON-encoded Tiptap document.")
			return
		}

		images, err := readMultipartImages(c)
		if err != nil {
			writePromoProblem(c, http.StatusBadRequest, "invalid-multipart", "Invalid multipart image", "Could not read uploaded image part.")
			return
		}

		out, err := creator.Create(c.Request.Context(), actor, publishing.CreatePromotionRequest{
			IdempotencyKey: idemKey,
			Content:        []byte(contentStr),
			Images:         images,
		})
		if err != nil {
			writePromotionError(c, err)
			return
		}
		wire := toBusinessPromotionDetailWire(out.Promotion)
		c.Header("Cache-Control", "no-store")
		if out.Created {
			c.Header("Location", promotionsPath+"/"+out.Promotion.PostID)
			c.JSON(http.StatusCreated, wire)
			return
		}
		c.JSON(http.StatusOK, wire)
	})
}

func registerListPromotions(router *gin.Engine, auth accounts.Authorization, lister PromotionLister) {
	router.GET(promotionsPath, requireBusiness(auth), func(c *gin.Context) {
		actor := c.MustGet(publishingActorKey).(publishing.Actor)
		limit := 0
		if raw := c.Query("limit"); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil {
				writePromoProblem(c, http.StatusBadRequest, "invalid-post-list-query", "Invalid query", "limit must be an integer between 1 and 50.")
				return
			}
			limit = v
		}
		page, err := lister.List(c.Request.Context(), actor, publishing.PromotionListQuery{
			State:  c.Query("state"),
			Limit:  limit,
			Cursor: c.Query("cursor"),
		})
		if err != nil {
			writePromotionError(c, err)
			return
		}
		items := make([]businessPromotionSummaryWire, len(page.Items))
		for i, item := range page.Items {
			items[i] = toBusinessPromotionSummaryWire(item)
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{
			"items":      items,
			"nextCursor": page.NextCursor,
		})
	})
}

func registerGetPromotion(router *gin.Engine, auth accounts.Authorization, reader PromotionReader) {
	router.GET(promotionsPath+"/:postId", requireBusiness(auth), func(c *gin.Context) {
		actor := c.MustGet(publishingActorKey).(publishing.Actor)
		detail, err := reader.Get(c.Request.Context(), actor, c.Param("postId"))
		if err != nil {
			writePromotionError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, toBusinessPromotionDetailWire(detail))
	})
}

func registerEditPromotion(router *gin.Engine, auth accounts.Authorization, editor PromotionEditor) {
	router.PUT(promotionsPath+"/:postId", requireBusiness(auth), func(c *gin.Context) {
		actor := c.MustGet(publishingActorKey).(publishing.Actor)
		ct := strings.ToLower(strings.TrimSpace(c.GetHeader("Content-Type")))
		if !strings.HasPrefix(ct, "multipart/form-data") {
			writePromoProblem(c, http.StatusUnsupportedMediaType, "unsupported-media-type", "Unsupported media type", "Content-Type must be multipart/form-data.")
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxPromotionMultipartBytes)
		if err := c.Request.ParseMultipartForm(maxPromotionMultipartBytes); err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				writePromoProblem(c, http.StatusRequestEntityTooLarge, "payload-too-large", "Payload too large", "Request body exceeds the maximum allowed size.")
				return
			}
			writePromoProblem(c, http.StatusBadRequest, "invalid-multipart", "Invalid multipart request", "Could not parse multipart/form-data body.")
			return
		}
		defer func() {
			if c.Request.MultipartForm != nil {
				_ = c.Request.MultipartForm.RemoveAll()
			}
		}()

		revStr := strings.TrimSpace(c.Request.FormValue("revision"))
		rev, err := strconv.ParseInt(revStr, 10, 64)
		if err != nil {
			writePromoProblem(c, http.StatusBadRequest, "invalid-json", "Invalid revision", "revision must be a positive integer.")
			return
		}
		contentStr := c.Request.FormValue("content")
		if contentStr == "" || !json.Valid([]byte(contentStr)) {
			writePromoProblem(c, http.StatusBadRequest, "invalid-json", "Invalid JSON content", "content must be a valid JSON-encoded Tiptap document.")
			return
		}
		var retainedIDs []string
		if rawRetained := strings.TrimSpace(c.Request.FormValue("retainedImageIds")); rawRetained != "" {
			if err := json.Unmarshal([]byte(rawRetained), &retainedIDs); err != nil {
				writePromoProblem(c, http.StatusBadRequest, "invalid-json", "Invalid retainedImageIds", "retainedImageIds must be a JSON array of image UUIDs.")
				return
			}
		}
		images, err := readMultipartImages(c)
		if err != nil {
			writePromoProblem(c, http.StatusBadRequest, "invalid-multipart", "Invalid multipart image", "Could not read uploaded image part.")
			return
		}

		detail, err := editor.Edit(c.Request.Context(), actor, publishing.EditPromotionRequest{
			PostID:           c.Param("postId"),
			Revision:         rev,
			Content:          []byte(contentStr),
			RetainedImageIDs: retainedIDs,
			Images:           images,
		})
		if err != nil {
			writePromotionError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, toBusinessPromotionDetailWire(detail))
	})
}

func registerWithdrawPromotion(router *gin.Engine, auth accounts.Authorization, withdrawer PromotionWithdrawer) {
	router.DELETE(promotionsPath+"/:postId", requireBusiness(auth), func(c *gin.Context) {
		actor := c.MustGet(publishingActorKey).(publishing.Actor)
		if err := withdrawer.Withdraw(c.Request.Context(), actor, c.Param("postId")); err != nil {
			writePromotionError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Status(http.StatusNoContent)
	})
}

func requireBusiness(auth accounts.Authorization) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := strings.CutPrefix(strings.TrimSpace(c.GetHeader("Authorization")), "Bearer ")
		token = strings.TrimSpace(token)
		if !ok || token == "" {
			writePromoProblem(c, http.StatusUnauthorized, "invalid-access-token", "Authentication required", "A valid bearer access token is required.")
			c.Abort()
			return
		}
		session, err := auth.Authenticate(c.Request.Context(), token, time.Now().UTC())
		if err != nil {
			writePromoProblem(c, http.StatusUnauthorized, "invalid-access-token", "Authentication required", "A valid bearer access token is required.")
			c.Abort()
			return
		}
		actor := publishing.Actor{
			AccountID: session.AccountID,
			Role:      session.Role,
			Status:    session.Status,
		}
		if !publishing.EligibleBusiness(actor) {
			writePromoProblem(c, http.StatusForbidden, "access-denied", "Access denied", "An active business account is required.")
			c.Abort()
			return
		}
		c.Set(publishingActorKey, actor)
		c.Next()
	}
}

func readMultipartImages(c *gin.Context) ([]publishing.PromotionImageUpload, error) {
	if c.Request.MultipartForm == nil {
		return nil, nil
	}
	files := c.Request.MultipartForm.File["images"]
	out := make([]publishing.PromotionImageUpload, 0, len(files))
	for _, fh := range files {
		f, err := fh.Open()
		if err != nil {
			return nil, err
		}
		data, readErr := io.ReadAll(f)
		_ = f.Close()
		if readErr != nil {
			return nil, readErr
		}
		out = append(out, publishing.PromotionImageUpload{
			ContentType: fh.Header.Get("Content-Type"),
			Data:        data,
		})
	}
	return out, nil
}

func writePromoProblem(c *gin.Context, status int, problemType, title, detail string) {
	httpapi.WriteProblem(c, status, gin.H{
		"type":   "urn:tripmind:problem:" + problemType,
		"title":  title,
		"status": status,
		"detail": detail,
	})
}

func writePromotionError(c *gin.Context, err error) {
	var invalidContent *publishing.InvalidContentError
	var staleErr *publishing.PromotionStaleError
	switch {
	case errors.As(err, &staleErr):
		httpapi.WriteProblem(c, http.StatusConflict, gin.H{
			"type":             "urn:tripmind:problem:post-revision-stale",
			"title":            "This promotion changed elsewhere",
			"status":           http.StatusConflict,
			"detail":           "Your promotion was updated in another tab or moderated. Review the latest version and try again.",
			"currentPromotion": toBusinessPromotionDetailWire(staleErr.Current),
		})
	case errors.Is(err, publishing.ErrPromotionStateConflict):
		writePromoProblem(c, http.StatusConflict, "promotion-state-conflict", "Promotion state conflict", "This promotion cannot be modified in its current state.")
	case errors.Is(err, publishing.ErrInvalidRevision):
		httpapi.WriteProblem(c, http.StatusUnprocessableEntity, gin.H{
			"type":   "urn:tripmind:problem:invalid-input",
			"title":  "Invalid revision",
			"status": http.StatusUnprocessableEntity,
			"errors": []gin.H{{"pointer": "/revision", "code": "invalid", "detail": "revision must be a positive integer."}},
		})
	case errors.Is(err, publishing.ErrInvalidRetainedImages):
		httpapi.WriteProblem(c, http.StatusUnprocessableEntity, gin.H{
			"type":   "urn:tripmind:problem:invalid-input",
			"title":  "Invalid retainedImageIds",
			"status": http.StatusUnprocessableEntity,
			"errors": []gin.H{{"pointer": "/retainedImageIds", "code": "invalid", "detail": "retainedImageIds must reference unique images from the current revision."}},
		})
	case errors.Is(err, publishing.ErrAccessDenied):
		writePromoProblem(c, http.StatusForbidden, "access-denied", "Access denied", "An active business account is required.")
	case errors.Is(err, publishing.ErrPostNotFound):
		writePromoProblem(c, http.StatusNotFound, "post-not-found", "Post not found", "The requested promotional post could not be found.")
	case errors.Is(err, publishing.ErrInvalidIdempotencyKey):
		writePromoProblem(c, http.StatusBadRequest, "invalid-idempotency-key", "Invalid idempotency key", "Idempotency-Key header must be 16 to 128 letters, digits, hyphens, or underscores.")
	case errors.Is(err, publishing.ErrIdempotencyKeyReused):
		writePromoProblem(c, http.StatusConflict, "idempotency-key-reused", "Idempotency key reused", "This Idempotency-Key was already used with a different promotional post payload.")
	case errors.Is(err, publishing.ErrInvalidPromotionQuery):
		writePromoProblem(c, http.StatusBadRequest, "invalid-post-list-query", "Invalid query", "The promotion list query parameters are invalid.")
	case errors.Is(err, publishing.ErrPromotionImageTooLarge):
		writePromoProblem(c, http.StatusRequestEntityTooLarge, "payload-too-large", "Image too large", "Each promotional image must be 2 MiB or smaller.")
	case errors.Is(err, publishing.ErrTooManyPromotionImages):
		httpapi.WriteProblem(c, http.StatusUnprocessableEntity, gin.H{
			"type":   "urn:tripmind:problem:invalid-input",
			"title":  "Invalid promotional post",
			"detail": "At most 4 images may be attached.",
			"status": http.StatusUnprocessableEntity,
			"errors": []gin.H{{"pointer": "/images", "code": "invalid", "message": "At most 4 images may be attached."}},
		})
	case errors.Is(err, publishing.ErrInvalidPromotionImage):
		httpapi.WriteProblem(c, http.StatusUnprocessableEntity, gin.H{
			"type":   "urn:tripmind:problem:invalid-input",
			"title":  "Invalid promotional image",
			"detail": "Each image must be a valid JPEG, PNG, or WebP file.",
			"status": http.StatusUnprocessableEntity,
			"errors": []gin.H{{"pointer": "/images", "code": "invalid", "message": "Each image must be a valid JPEG, PNG, or WebP file."}},
		})
	case errors.As(err, &invalidContent):
		fields := make([]gin.H, len(invalidContent.Fields))
		for i, f := range invalidContent.Fields {
			fields[i] = gin.H{
				"pointer": f.Pointer,
				"code":    f.Code,
			}
		}
		httpapi.WriteProblem(c, http.StatusUnprocessableEntity, gin.H{
			"type":   "urn:tripmind:problem:invalid-input",
			"title":  "Invalid promotional content",
			"status": http.StatusUnprocessableEntity,
			"errors": fields,
		})
	case errors.Is(err, publishing.ErrMediaUploadUnavailable):
		writePromoProblem(c, http.StatusServiceUnavailable, "media-upload-unavailable", "Media storage unavailable", "Promotional image storage is temporarily unavailable. Please try again.")
	default:
		writePromoProblem(c, http.StatusInternalServerError, "internal-error", "Internal server error", "An unexpected error occurred.")
	}
}

func toBusinessPromotionSummaryWire(s publishing.BusinessPromotionSummary) businessPromotionSummaryWire {
	var pub *string
	if s.PublishedAt != nil {
		v := s.PublishedAt.UTC().Format(time.RFC3339)
		pub = &v
	}
	var latest *moderationDecisionWire
	if s.LatestDecision != nil {
		latest = &moderationDecisionWire{
			ID:         s.LatestDecision.ID,
			Revision:   s.LatestDecision.Revision,
			Decision:   s.LatestDecision.Decision,
			RecordedAt: s.LatestDecision.RecordedAt.UTC().Format(time.RFC3339),
			Reason:     s.LatestDecision.Reason,
		}
	}
	return businessPromotionSummaryWire{
		PostID:         s.PostID,
		Revision:       s.Revision,
		State:          s.State,
		Content:        json.RawMessage(s.Content),
		Images:         toPromotionImagesWire(s.Images),
		CreatedAt:      s.CreatedAt.UTC().Format(time.RFC3339),
		SubmittedAt:    s.SubmittedAt.UTC().Format(time.RFC3339),
		PublishedAt:    pub,
		LatestDecision: latest,
	}
}

func toBusinessPromotionDetailWire(d publishing.BusinessPromotionDetail) businessPromotionDetailWire {
	var pub *string
	if d.PublishedAt != nil {
		v := d.PublishedAt.UTC().Format(time.RFC3339)
		pub = &v
	}
	history := make([]moderationDecisionWire, len(d.ModerationHistory))
	for i, h := range d.ModerationHistory {
		history[i] = moderationDecisionWire{
			ID:         h.ID,
			Revision:   h.Revision,
			Decision:   h.Decision,
			RecordedAt: h.RecordedAt.UTC().Format(time.RFC3339),
			Reason:     h.Reason,
		}
	}
	return businessPromotionDetailWire{
		PostID:            d.PostID,
		Revision:          d.Revision,
		State:             d.State,
		Content:           json.RawMessage(d.Content),
		Images:            toPromotionImagesWire(d.Images),
		CreatedAt:         d.CreatedAt.UTC().Format(time.RFC3339),
		SubmittedAt:       d.SubmittedAt.UTC().Format(time.RFC3339),
		PublishedAt:       pub,
		ModerationHistory: history,
	}
}

func toPromotionImagesWire(images []publishing.PromotionImage) []promotionImageWire {
	out := make([]promotionImageWire, len(images))
	for i, img := range images {
		out[i] = promotionImageWire{
			ImageID: img.ImageID,
			URL:     img.URL,
		}
	}
	return out
}
