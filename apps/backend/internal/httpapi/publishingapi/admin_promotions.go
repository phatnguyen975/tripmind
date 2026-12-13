package publishingapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

const adminPromotionsPath = "/admin/promotions"

type AdminPromotionLister interface {
	List(ctx context.Context, actor publishing.Actor, q publishing.AdminPromotionListQuery) (publishing.AdminPromotionListPage, error)
}

type AdminPromotionReader interface {
	Get(ctx context.Context, actor publishing.Actor, postID string) (publishing.AdminPromotionDetail, error)
}

type AdminPromotionApprover interface {
	Approve(ctx context.Context, actor publishing.Actor, req publishing.AdminDecisionRequest) (publishing.AdminPromotionDetail, error)
}

type AdminPromotionRejecter interface {
	Reject(ctx context.Context, actor publishing.Actor, req publishing.AdminDecisionRequest) (publishing.AdminPromotionDetail, error)
}

type AdminPromotionRemover interface {
	Remove(ctx context.Context, actor publishing.Actor, req publishing.AdminDecisionRequest) (publishing.AdminPromotionDetail, error)
}

type adminActorWire struct {
	AccountID   string `json:"accountId"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
}

type adminModerationDecisionWire struct {
	ID         string         `json:"id"`
	Revision   int64          `json:"revision"`
	Decision   string         `json:"decision"`
	RecordedAt string         `json:"recordedAt"`
	Reason     *string        `json:"reason"`
	ActedBy    adminActorWire `json:"actedBy"`
}

type promotionAuthorWire struct {
	AccountID   string  `json:"accountId"`
	DisplayName string  `json:"displayName"`
	AvatarURL   *string `json:"avatarUrl"`
	Status      string  `json:"status"`
}

type adminPromotionSummaryWire struct {
	PostID         string                       `json:"postId"`
	Revision       int64                        `json:"revision"`
	State          string                       `json:"state"`
	Author         promotionAuthorWire          `json:"author"`
	Content        json.RawMessage              `json:"content"`
	Images         []promotionImageWire         `json:"images"`
	CreatedAt      string                       `json:"createdAt"`
	SubmittedAt    string                       `json:"submittedAt"`
	PublishedAt    *string                      `json:"publishedAt"`
	LatestDecision *adminModerationDecisionWire `json:"latestDecision"`
}

type promotionRevisionItemWire struct {
	Revision    int64                `json:"revision"`
	Content     json.RawMessage      `json:"content"`
	Images      []promotionImageWire `json:"images"`
	SubmittedAt string               `json:"submittedAt"`
}

type adminPromotionDetailWire struct {
	PostID            string                        `json:"postId"`
	Revision          int64                         `json:"revision"`
	State             string                        `json:"state"`
	Author            promotionAuthorWire           `json:"author"`
	CreatedAt         string                        `json:"createdAt"`
	SubmittedAt       string                        `json:"submittedAt"`
	PublishedAt       *string                       `json:"publishedAt"`
	Revisions         []promotionRevisionItemWire   `json:"revisions"`
	ModerationHistory []adminModerationDecisionWire `json:"moderationHistory"`
}

func requireAdmin(auth accounts.Authorization) gin.HandlerFunc {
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
		if !publishing.EligibleAdmin(actor) {
			writePromoProblem(c, http.StatusForbidden, "access-denied", "Access denied", "An active administrator account is required.")
			c.Abort()
			return
		}
		c.Set(publishingActorKey, actor)
		c.Next()
	}
}

func registerListAdminPromotions(router *gin.Engine, auth accounts.Authorization, lister AdminPromotionLister) {
	router.GET(adminPromotionsPath, requireAdmin(auth), func(c *gin.Context) {
		actor := c.MustGet(publishingActorKey).(publishing.Actor)
		q := c.Request.URL.Query()
		for k, vals := range q {
			if (k != "state" && k != "limit" && k != "cursor") || len(vals) > 1 {
				writePromoProblem(c, http.StatusBadRequest, "invalid-post-list-query", "Invalid list query", "Unsupported or repeated query parameter.")
				return
			}
		}

		var statePtr *string
		if vals, ok := q["state"]; ok {
			v := vals[0]
			statePtr = &v
		}

		limit := 0
		if vals, ok := q["limit"]; ok {
			parsed, err := strconv.Atoi(vals[0])
			if err != nil || parsed < 1 || parsed > 50 {
				writePromoProblem(c, http.StatusBadRequest, "invalid-post-list-query", "Invalid list query", "limit must be an integer between 1 and 50.")
				return
			}
			limit = parsed
		}

		var cursor string
		if vals, ok := q["cursor"]; ok {
			cursor = vals[0]
		}

		page, err := lister.List(c.Request.Context(), actor, publishing.AdminPromotionListQuery{
			State:  statePtr,
			Limit:  limit,
			Cursor: cursor,
		})
		if err != nil {
			if errors.Is(err, publishing.ErrInvalidPromotionQuery) {
				writePromoProblem(c, http.StatusBadRequest, "invalid-post-list-query", "Invalid list query", "Invalid state or cursor parameter.")
				return
			}
			writePromotionError(c, err)
			return
		}

		items := make([]adminPromotionSummaryWire, len(page.Items))
		for i, item := range page.Items {
			items[i] = toAdminPromotionSummaryWire(item)
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{
			"items":      items,
			"nextCursor": page.NextCursor,
		})
	})
}

func registerGetAdminPromotion(router *gin.Engine, auth accounts.Authorization, reader AdminPromotionReader) {
	router.GET(adminPromotionsPath+"/:postId", requireAdmin(auth), func(c *gin.Context) {
		actor := c.MustGet(publishingActorKey).(publishing.Actor)
		detail, err := reader.Get(c.Request.Context(), actor, c.Param("postId"))
		if err != nil {
			writePromotionError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, toAdminPromotionDetailWire(detail))
	})
}

func toAdminPromotionSummaryWire(s publishing.AdminPromotionSummary) adminPromotionSummaryWire {
	imgs := make([]promotionImageWire, len(s.Images))
	for i, img := range s.Images {
		imgs[i] = promotionImageWire{ImageID: img.ImageID, URL: img.URL}
	}
	var pubAt *string
	if s.PublishedAt != nil {
		v := s.PublishedAt.UTC().Format(time.RFC3339)
		pubAt = &v
	}
	var latest *adminModerationDecisionWire
	if s.LatestDecision != nil {
		w := toAdminModerationDecisionWire(*s.LatestDecision)
		latest = &w
	}
	return adminPromotionSummaryWire{
		PostID:   s.PostID,
		Revision: s.Revision,
		State:    s.State,
		Author: promotionAuthorWire{
			AccountID:   s.Author.AccountID,
			DisplayName: s.Author.DisplayName,
			AvatarURL:   s.Author.AvatarURL,
			Status:      s.Author.Status,
		},
		Content:        json.RawMessage(s.Content),
		Images:         imgs,
		CreatedAt:      s.CreatedAt.UTC().Format(time.RFC3339),
		SubmittedAt:    s.SubmittedAt.UTC().Format(time.RFC3339),
		PublishedAt:    pubAt,
		LatestDecision: latest,
	}
}

func toAdminPromotionDetailWire(d publishing.AdminPromotionDetail) adminPromotionDetailWire {
	var pubAt *string
	if d.PublishedAt != nil {
		v := d.PublishedAt.UTC().Format(time.RFC3339)
		pubAt = &v
	}
	revs := make([]promotionRevisionItemWire, len(d.Revisions))
	for i, r := range d.Revisions {
		imgs := make([]promotionImageWire, len(r.Images))
		for j, img := range r.Images {
			imgs[j] = promotionImageWire{ImageID: img.ImageID, URL: img.URL}
		}
		revs[i] = promotionRevisionItemWire{
			Revision:    r.Revision,
			Content:     json.RawMessage(r.Content),
			Images:      imgs,
			SubmittedAt: r.SubmittedAt.UTC().Format(time.RFC3339),
		}
	}
	hist := make([]adminModerationDecisionWire, len(d.ModerationHistory))
	for i, h := range d.ModerationHistory {
		hist[i] = toAdminModerationDecisionWire(h)
	}
	return adminPromotionDetailWire{
		PostID:   d.PostID,
		Revision: d.Revision,
		State:    d.State,
		Author: promotionAuthorWire{
			AccountID:   d.Author.AccountID,
			DisplayName: d.Author.DisplayName,
			AvatarURL:   d.Author.AvatarURL,
			Status:      d.Author.Status,
		},
		CreatedAt:         d.CreatedAt.UTC().Format(time.RFC3339),
		SubmittedAt:       d.SubmittedAt.UTC().Format(time.RFC3339),
		PublishedAt:       pubAt,
		Revisions:         revs,
		ModerationHistory: hist,
	}
}

func toAdminModerationDecisionWire(d publishing.AdminModerationDecision) adminModerationDecisionWire {
	return adminModerationDecisionWire{
		ID:         d.ID,
		Revision:   d.Revision,
		Decision:   d.Decision,
		RecordedAt: d.RecordedAt.UTC().Format(time.RFC3339),
		Reason:     d.Reason,
		ActedBy: adminActorWire{
			AccountID:   d.ActedBy.AccountID,
			DisplayName: d.ActedBy.DisplayName,
			Email:       d.ActedBy.Email,
		},
	}
}

type adminApprovalRequestWire struct {
	Revision *int64  `json:"revision"`
	Reason   *string `json:"reason"`
}

func registerApproveAdminPromotion(router *gin.Engine, auth accounts.Authorization, approver AdminPromotionApprover) {
	router.POST(adminPromotionsPath+"/:postId/approval", requireAdmin(auth), func(c *gin.Context) {
		actor := c.MustGet(publishingActorKey).(publishing.Actor)
		req, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		rev := decodeRevision(req)
		if req.HasIssues() {
			req.WriteInvalidIfAny(c)
			return
		}
		var reason *string
		if rawReason, found := req.Raw("reason"); found && string(rawReason) != "null" {
			var s string
			if err := json.Unmarshal(rawReason, &s); err != nil {
				writeAdminInvalidInput(c, "/reason", "invalid", "reason must be a string or null.")
				return
			}
			reason = &s
		}
		detail, err := approver.Approve(c.Request.Context(), actor, publishing.AdminDecisionRequest{
			PostID:   c.Param("postId"),
			Revision: rev,
			Reason:   reason,
		})
		if err != nil {
			writeAdminModerationError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, toAdminPromotionDetailWire(detail))
	})
}

func writeAdminInvalidInput(c *gin.Context, pointer, code, message string) {
	c.Header("Cache-Control", "no-store")
	c.Header("Content-Type", "application/problem+json")
	c.JSON(http.StatusUnprocessableEntity, gin.H{
		"type":   "urn:tripmind:problem:invalid-input",
		"title":  "Invalid input",
		"status": http.StatusUnprocessableEntity,
		"detail": "One or more fields failed validation.",
		"errors": []gin.H{
			{"pointer": pointer, "code": code, "message": message},
		},
	})
}

func writeAdminModerationError(c *gin.Context, err error) {
	var stale *publishing.AdminPromotionStaleError
	if errors.As(err, &stale) {
		c.Header("Cache-Control", "no-store")
		c.Header("Content-Type", "application/problem+json")
		c.JSON(http.StatusConflict, gin.H{
			"type":             "urn:tripmind:problem:post-revision-stale",
			"title":            "Promotion revision is stale",
			"status":           http.StatusConflict,
			"detail":           "The promotion was edited or moderated; review currentPromotion.",
			"currentPromotion": toAdminPromotionDetailWire(stale.Current),
		})
		return
	}
	switch {
	case errors.Is(err, publishing.ErrInvalidModerationReason):
		writeAdminInvalidInput(c, "/reason", "invalid", "reason must be 1 to 500 trimmed characters.")
	case errors.Is(err, publishing.ErrInvalidRevision):
		writeAdminInvalidInput(c, "/revision", "invalid", "revision must be a positive integer.")
	case errors.Is(err, publishing.ErrPromotionOwnerSuspended):
		writePromoProblem(c, http.StatusConflict, "promotion-owner-suspended", "Promotion owner is suspended", "Cannot approve a promotion while its owning business account is suspended.")
	case errors.Is(err, publishing.ErrPromotionStateConflict):
		writePromoProblem(c, http.StatusConflict, "promotion-state-conflict", "Promotion state conflict", "The promotion is not in a valid state for this action.")
	default:
		writePromotionError(c, err)
	}
}

func registerRejectAdminPromotion(router *gin.Engine, auth accounts.Authorization, rejecter AdminPromotionRejecter) {
	registerAdminDecisionWithRequiredReason(router, auth, adminPromotionsPath+"/:postId/rejection", rejecter.Reject)
}

func registerRemoveAdminPromotion(router *gin.Engine, auth accounts.Authorization, remover AdminPromotionRemover) {
	registerAdminDecisionWithRequiredReason(router, auth, adminPromotionsPath+"/:postId/removal", remover.Remove)
}

func registerAdminDecisionWithRequiredReason(
	router *gin.Engine,
	auth accounts.Authorization,
	path string,
	fn func(context.Context, publishing.Actor, publishing.AdminDecisionRequest) (publishing.AdminPromotionDetail, error),
) {
	router.POST(path, requireAdmin(auth), func(c *gin.Context) {
		actor := c.MustGet(publishingActorKey).(publishing.Actor)
		req, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		rev := decodeRevision(req)
		if req.HasIssues() {
			req.WriteInvalidIfAny(c)
			return
		}
		rawReason, found := req.Raw("reason")
		if !found || string(rawReason) == "null" {
			writeAdminInvalidInput(c, "/reason", "required", "reason is required.")
			return
		}
		var reason string
		if err := json.Unmarshal(rawReason, &reason); err != nil {
			writeAdminInvalidInput(c, "/reason", "invalid", "reason must be a string.")
			return
		}
		detail, err := fn(c.Request.Context(), actor, publishing.AdminDecisionRequest{
			PostID:   c.Param("postId"),
			Revision: rev,
			Reason:   &reason,
		})
		if err != nil {
			writeAdminModerationError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, toAdminPromotionDetailWire(detail))
	})
}
