package publishingapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

type likeStateResponse struct {
	PostID    string `json:"postId"`
	LikeCount int64  `json:"likeCount"`
	LikedByMe bool   `json:"likedByMe"`
}

// registerLikePost registers PUT /posts/{postId}/my-like. Any active account
// may like a visible post.
func registerLikePost(router *gin.Engine, auth accounts.Authorization, like PostLiker) {
	router.PUT(postsPath+"/:postId/my-like", requireActiveAccount(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		state, err := like.Like(c.Request.Context(), actor, c.Param("postId"))
		switch {
		case err == nil:
			c.JSON(http.StatusOK, likeStateResponse{
				PostID:    state.PostID,
				LikeCount: state.LikeCount,
				LikedByMe: state.LikedByMe,
			})
		case errors.Is(err, publishing.ErrAccessDenied):
			httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied", "Account is not eligible for this operation",
				"Your account cannot perform this action.")
		case errors.Is(err, publishing.ErrPostNotFound):
			writePostNotFound(c)
		default:
			slog.Error("like post failed", "error", err)
			httpapi.WriteInternalError(c)
		}
	})
}
