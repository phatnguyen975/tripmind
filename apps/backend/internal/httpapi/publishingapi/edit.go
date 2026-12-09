package publishingapi

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

// registerEditMoment registers PUT /moments/{postId}. The signed-in account is
// the editor and the identifier comes only from the path; nothing in the body
// can name another author or moment. Checks run in the contract order: access,
// the media type and JSON, then the operation's moment, author, revision and
// content checks.
func registerEditMoment(router *gin.Engine, auth accounts.Authorization, edit MomentEditor) {
	router.PUT(momentsPath+"/:postId", requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		body, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		revision, document := decodeEdit(body)
		// A body with field issues still goes to the operation: the moment,
		// author and revision are checked before any 422.
		rejected := body.HasIssues()
		post, err := edit.Edit(c.Request.Context(), actor, publishing.EditRequest{
			PostID: c.Param("postId"), Revision: revision, Document: document, BodyRejected: rejected,
		})
		if rejected {
			switch {
			case errors.Is(err, publishing.ErrInvalidRequest):
				if !body.WriteInvalidIfAny(c) {
					httpapi.WriteInternalError(c)
				}
				return
			case err == nil:
				// The operation accepted what the transport layer rejected.
				slog.Error("edit accepted a rejected request body")
				httpapi.WriteInternalError(c)
				return
			}
		}
		if writeMomentError(c, err, "edit moment failed") {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, postResponse(post))
	})
}

// decodeEdit reads the request's two fields: the revision being replaced, which
// is 0 when none valid was named, and the content document. It reports a
// missing, null or invalid revision, missing content and every undeclared
// field. The document's own rules belong to the operation.
func decodeEdit(body *httpapi.RequestObject) (revision int64, document []byte) {
	if body.HasIssues() {
		// The body is not an object, so no field can be read from it.
		return 0, nil
	}
	body.RejectUnknown("revision", "content")
	revision = decodeRevision(body)
	raw, found := body.Raw("content")
	if !found || string(raw) == "null" {
		body.AddIssue(publishing.ContentPointer, httpapi.FieldRequired, contentMessage(publishing.FieldError{Code: publishing.CodeRequired}))
		return revision, nil
	}
	return revision, raw
}

// decodeRevision reads the revision as a JSON integer of at least 1 that fits
// 64 bits, written without a sign, fraction or exponent.
func decodeRevision(body *httpapi.RequestObject) int64 {
	raw, found := body.Raw("revision")
	if !found || string(raw) == "null" {
		body.AddIssue("/revision", httpapi.FieldRequired, "Send the revision you are editing.")
		return 0
	}
	text := string(raw)
	if text == "" || text[0] < '1' || text[0] > '9' {
		body.AddIssue("/revision", httpapi.FieldInvalid, "Send the revision you are editing.")
		return 0
	}
	for _, digit := range text {
		if digit < '0' || digit > '9' {
			body.AddIssue("/revision", httpapi.FieldInvalid, "Send the revision you are editing.")
			return 0
		}
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		body.AddIssue("/revision", httpapi.FieldInvalid, "Send the revision you are editing.")
		return 0
	}
	return value
}
