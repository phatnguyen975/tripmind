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

// registerGetPost registers GET /posts/{postId}. Anyone may read; an active
// session only adds the viewer's own state. A token that is not valid is a
// signed-out read, never a rejection.
func registerGetPost(router *gin.Engine, auth accounts.Authorization, read PostReader) {
	router.GET(postsPath+"/:postId", httpapi.PublicAuthority(auth, setViewer), func(c *gin.Context) {
		post, err := read.Read(c.Request.Context(), c.Param("postId"), viewerFromContext(c))
		switch {
		case err == nil:
			c.JSON(http.StatusOK, postResponse(post))
		case errors.Is(err, publishing.ErrPostNotFound):
			writePostNotFound(c)
		default:
			slog.Error("get post failed", "error", err)
			httpapi.WriteInternalError(c)
		}
	})
}

// setViewer keeps the active session account of a public read. Any role is a
// viewer; the operation decides what the viewer may do.
func setViewer(c *gin.Context, authority accounts.Authority) {
	c.Set(publishingActorKey, publishing.Actor{AccountID: authority.AccountID, Role: authority.Role, Status: authority.Status})
}

// viewerFromContext is the active session account, or nil for a signed-out
// reader.
func viewerFromContext(c *gin.Context) *publishing.Actor {
	actor, ok := actorFromContext(c)
	if !ok {
		return nil
	}
	return &actor
}

// writePostNotFound is the answer for a post that is unknown, malformed or not
// visible. It is the same for every reader, including the author.
func writePostNotFound(c *gin.Context) {
	httpapi.WriteProblemKind(c, http.StatusNotFound, "post-not-found", "Post not found", "This post is not available.")
}
