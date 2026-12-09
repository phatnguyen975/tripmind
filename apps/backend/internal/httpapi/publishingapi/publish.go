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

// registerPublishMoment registers POST /moments. The signed-in account is the
// author; nothing in the body can name another. Checks run in the contract
// order: access, the media type and JSON, the key's shape, the body's shape,
// then the operation's key and content checks.
func registerPublishMoment(router *gin.Engine, auth accounts.Authorization, publish MomentPublisher) {
	router.POST(momentsPath, requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		body, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		key := c.GetHeader("Idempotency-Key")
		if !publishing.ValidIdempotencyKey(key) {
			writeInvalidKey(c)
			return
		}
		document := decodeMoment(body)
		// A body with field issues still goes to the operation: the key's
		// binding is checked before any 422, so a bound key is a 409.
		rejected := body.HasIssues()
		outcome, err := publish.Publish(c.Request.Context(), actor, publishing.PublishRequest{Key: key, Document: document, BodyRejected: rejected})
		if rejected {
			switch {
			case errors.Is(err, publishing.ErrInvalidRequest):
				body.WriteInvalidIfAny(c)
				return
			case err == nil:
				// The operation accepted what the transport layer rejected.
				slog.Error("publish accepted a rejected request body")
				httpapi.WriteInternalError(c)
				return
			}
		}
		if writeMomentError(c, err, "publish moment failed") {
			return
		}
		c.Header("Cache-Control", "no-store")
		if outcome.Replayed {
			c.JSON(http.StatusOK, postResponse(outcome.Post))
			return
		}
		c.Header("Location", postsPath+"/"+outcome.Post.ID)
		c.JSON(http.StatusCreated, postResponse(outcome.Post))
	})
}

// decodeMoment reads the request's only field, the content document, and
// reports a missing or null one and every field that is not declared. The
// document's own rules belong to the operation.
func decodeMoment(body *httpapi.RequestObject) []byte {
	if body.HasIssues() {
		// The body is not an object, so no field can be read from it.
		return nil
	}
	body.RejectUnknown("content")
	raw, found := body.Raw("content")
	if !found || string(raw) == "null" {
		body.AddIssue(publishing.ContentPointer, httpapi.FieldRequired, contentMessage(publishing.FieldError{Code: publishing.CodeRequired}))
		return nil
	}
	return raw
}

func writeInvalidKey(c *gin.Context) {
	httpapi.WriteProblemKind(c, http.StatusBadRequest, "invalid-idempotency-key", "A valid Idempotency-Key is required",
		"Send an Idempotency-Key of 16–128 letters, digits, hyphens or underscores.")
}

// writeMomentError maps an operation error to its documented response and
// reports whether it wrote one. failure names the operation in the log record
// of an unexpected error.
func writeMomentError(c *gin.Context, err error, failure string) bool {
	var invalid *publishing.InvalidContentError
	var stale *publishing.StaleRevisionError
	switch {
	case err == nil:
		return false
	case errors.As(err, &invalid):
		issues := make([]httpapi.RequestFieldIssue, len(invalid.Fields))
		for i, field := range invalid.Fields {
			issues[i] = httpapi.RequestFieldIssue{Pointer: field.Pointer, Code: field.Code, Message: contentMessage(field)}
		}
		httpapi.WriteInvalidInput(c, issues)
	case errors.Is(err, publishing.ErrIdempotencyKeyReused):
		httpapi.WriteProblemKind(c, http.StatusConflict, "idempotency-key-reused", "This request key was already used",
			"Use a new key for different content.")
	case errors.Is(err, publishing.ErrPostNotFound):
		writePostNotFound(c)
	case errors.Is(err, publishing.ErrNotAuthor):
		httpapi.WriteProblemKind(c, http.StatusForbidden, "not-author", "Only the author can do this",
			"You can only change content you wrote.")
	case errors.As(err, &stale):
		httpapi.WriteProblem(c, http.StatusConflict, gin.H{
			"type": "urn:tripmind:problem:post-revision-stale", "title": "This moment changed elsewhere",
			"detail":      "Your moment was changed in another tab. Review the latest version and try again.",
			"currentPost": postResponse(stale.Current),
		})
	case errors.Is(err, publishing.ErrAccessDenied):
		httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied", "Account is not eligible for this operation",
			"Your account cannot perform this action.")
	case errors.Is(err, publishing.ErrInvalidIdempotencyKey):
		writeInvalidKey(c)
	default:
		slog.Error(failure, "error", err)
		httpapi.WriteInternalError(c)
	}
	return true
}
