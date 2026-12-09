package publishingapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

type commentAuthorResponse struct {
	DisplayName string  `json:"displayName"`
	AvatarURL   *string `json:"avatarUrl"`
}

type commentViewerResponse struct {
	CanDelete bool `json:"canDelete"`
}

type commentResponse struct {
	CommentID string                 `json:"commentId"`
	Text      string                 `json:"text"`
	Author    commentAuthorResponse  `json:"author"`
	CreatedAt string                 `json:"createdAt"`
	Viewer    *commentViewerResponse `json:"viewer"`
}

func toCommentResponse(c publishing.Comment) commentResponse {
	var viewer *commentViewerResponse
	if c.Viewer != nil {
		viewer = &commentViewerResponse{CanDelete: c.Viewer.CanDelete}
	}
	return commentResponse{
		CommentID: c.ID,
		Text:      c.Text,
		Author: commentAuthorResponse{
			DisplayName: c.Author.DisplayName,
			AvatarURL:   c.Author.AvatarURL,
		},
		CreatedAt: c.CreatedAt.UTC().Format(time.RFC3339),
		Viewer:    viewer,
	}
}

// registerAddComment registers POST /posts/{postId}/comments.
func registerAddComment(router *gin.Engine, auth accounts.Authorization, add CommentAdder) {
	router.POST(postsPath+"/:postId/comments", requireActiveAccount(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		body, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		key := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
		if !publishing.ValidIdempotencyKey(key) {
			writeInvalidKey(c)
			return
		}
		body.RejectUnknown("text")
		if body.WriteInvalidIfAny(c) {
			return
		}

		req := publishing.AddCommentRequest{
			PostID:    c.Param("postId"),
			CreateKey: key,
		}
		if raw, found := body.Raw("text"); found {
			req.TextPresent = true
			var text string
			if err := json.Unmarshal(raw, &text); err != nil {
				req.TextWrongType = true
			} else {
				req.Text = text
			}
		}

		outcome, err := add.Add(c.Request.Context(), actor, req)
		if err == nil {
			status := http.StatusOK
			if outcome.Created {
				status = http.StatusCreated
			}
			c.JSON(status, toCommentResponse(outcome.Comment))
			return
		}
		var inv *publishing.InvalidContentError
		if errors.As(err, &inv) {
			for _, f := range inv.Fields {
				body.AddIssue(f.Pointer, f.Code, commentFieldMessage(f.Code))
			}
			body.WriteInvalidIfAny(c)
			return
		}
		switch {
		case errors.Is(err, publishing.ErrAccessDenied):
			httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied", "Account is not eligible for this operation",
				"Your account cannot perform this action.")
		case errors.Is(err, publishing.ErrInvalidIdempotencyKey):
			writeInvalidKey(c)
		case errors.Is(err, publishing.ErrPostNotFound):
			writePostNotFound(c)
		case errors.Is(err, publishing.ErrIdempotencyKeyReused):
			httpapi.WriteProblemKind(c, http.StatusConflict, "idempotency-key-reused", "Idempotency key already used",
				"This Idempotency-Key was already used with a different request.")
		default:
			slog.Error("add comment failed", "error", err)
			httpapi.WriteInternalError(c)
		}
	})
}

func commentFieldMessage(code string) string {
	switch code {
	case "required":
		return "Enter a comment."
	case "tooLong":
		return "Use at most 1,000 characters."
	case "invalid":
		return "Comment text must be a string."
	default:
		return "Check this field."
	}
}

type commentListResponse struct {
	Items      []commentResponse `json:"items"`
	NextCursor *string           `json:"nextCursor"`
}

// registerListComments registers GET /posts/{postId}/comments.
func registerListComments(router *gin.Engine, auth accounts.Authorization, list CommentLister) {
	router.GET(postsPath+"/:postId/comments", httpapi.PublicAuthority(auth, setViewer), func(c *gin.Context) {
		query, ok := parseCommentListQuery(c)
		if !ok {
			writeInvalidListQuery(c)
			return
		}
		page, err := list.List(c.Request.Context(), viewerFromContext(c), query)
		switch {
		case err == nil:
			items := make([]commentResponse, 0, len(page.Items))
			for _, item := range page.Items {
				items = append(items, toCommentResponse(item))
			}
			c.JSON(http.StatusOK, commentListResponse{
				Items:      items,
				NextCursor: page.NextCursor,
			})
		case errors.Is(err, publishing.ErrInvalidFeedQuery):
			writeInvalidListQuery(c)
		case errors.Is(err, publishing.ErrPostNotFound):
			writePostNotFound(c)
		default:
			slog.Error("list comments failed", "error", err)
			httpapi.WriteInternalError(c)
		}
	})
}

func parseCommentListQuery(c *gin.Context) (publishing.CommentListQuery, bool) {
	raw := c.Request.URL.Query()
	for name, values := range raw {
		if (name != "limit" && name != "cursor") || len(values) > 1 {
			return publishing.CommentListQuery{}, false
		}
	}
	query := publishing.CommentListQuery{
		PostID: c.Param("postId"),
		Limit:  20,
		Cursor: c.Query("cursor"),
	}
	if limitStr, hasLimit := raw["limit"]; hasLimit {
		var n int
		for _, ch := range limitStr[0] {
			if ch < '0' || ch > '9' {
				return publishing.CommentListQuery{}, false
			}
			n = n*10 + int(ch-'0')
			if n > 50 {
				return publishing.CommentListQuery{}, false
			}
		}
		if limitStr[0] == "" || n < 1 {
			return publishing.CommentListQuery{}, false
		}
		query.Limit = n
	}
	return query, true
}

func writeInvalidListQuery(c *gin.Context) {
	httpapi.WriteProblemKind(c, http.StatusBadRequest, "invalid-post-list-query", "Invalid list query",
		"Check limit and cursor parameters.")
}

// registerDeleteComment registers DELETE /posts/{postId}/comments/{commentId}.
func registerDeleteComment(router *gin.Engine, auth accounts.Authorization, del CommentDeleter) {
	router.DELETE(postsPath+"/:postId/comments/:commentId", requireActiveAccount(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		err := del.Delete(c.Request.Context(), actor, c.Param("postId"), c.Param("commentId"))
		switch {
		case err == nil:
			c.Status(http.StatusNoContent)
		case errors.Is(err, publishing.ErrAccessDenied):
			httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied", "Account is not eligible for this operation",
				"Your account cannot perform this action.")
		case errors.Is(err, publishing.ErrPostNotFound):
			writePostNotFound(c)
		case errors.Is(err, publishing.ErrCommentNotFound):
			httpapi.WriteProblemKind(c, http.StatusNotFound, "comment-not-found", "Comment not found",
				"This comment is not available.")
		case errors.Is(err, publishing.ErrNotAuthor):
			httpapi.WriteProblemKind(c, http.StatusForbidden, "not-author", "Only the author can perform this action",
				"You can only delete your own comments.")
		default:
			slog.Error("delete comment failed", "error", err)
			httpapi.WriteInternalError(c)
		}
	})
}
