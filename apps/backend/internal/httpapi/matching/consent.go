package matchingapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

func registerConsentRoutes(router *gin.Engine, auth accounts.Authorization, svc ConsentManager) {
	guard := requireActiveMember(auth)
	router.GET(consentPath, guard, handleGetConsent(svc))
	router.PUT(consentPath, guard, handleOptInConsent(svc))
	router.DELETE(consentPath, guard, handleOptOutConsent(svc))
}

func handleGetConsent(svc ConsentManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		state, err := svc.Get(c.Request.Context(), actor)
		if err != nil {
			writeMatchingError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, consentBody(state))
	}
}

func handleOptInConsent(svc ConsentManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		state, err := svc.OptIn(c.Request.Context(), actor)
		if err != nil {
			writeMatchingError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, consentBody(state))
	}
}

func handleOptOutConsent(svc ConsentManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		state, err := svc.OptOut(c.Request.Context(), actor)
		if err != nil {
			writeMatchingError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, consentBody(state))
	}
}

func writeMatchingError(c *gin.Context, err error) {
	writeMatchingErrorWithPointer(c, err, "", "", "")
}

func writeMatchingErrorWithPointer(c *gin.Context, err error, pointer, selfMsg, invalidMsg string) {
	switch {
	case errors.Is(err, matching.ErrAccessDenied):
		httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied",
			"Access denied", "Your account cannot use this operation.")
	case errors.Is(err, matching.ErrInterestsRequired):
		httpapi.WriteProblemKind(c, http.StatusConflict, "matching-interests-required",
			"Interest tags are required", "Add at least one interest tag to your profile before opting in to companion matching.")
	case errors.Is(err, matching.ErrConsentRequired):
		httpapi.WriteProblemKind(c, http.StatusConflict, "matching-consent-required",
			"Matching consent is required", "Opt in to companion matching before using this feature.")
	case errors.Is(err, matching.ErrIdempotencyKeyReused):
		httpapi.WriteProblemKind(c, http.StatusConflict, "idempotency-key-reused",
			"This request key was already used", "Use a new key for different report content.")
	case errors.Is(err, matching.ErrInvalidIdempotencyKey):
		httpapi.WriteProblemKind(c, http.StatusBadRequest, "invalid-idempotency-key",
			"A valid Idempotency-Key is required",
			"Send an Idempotency-Key of 16 to 128 letters, digits, hyphens, or underscores.")
	case errors.Is(err, matching.ErrMemberNotFound):
		httpapi.WriteProblemKind(c, http.StatusNotFound, "member-not-found",
			"Member not found", "No matching member account was found for this identifier.")
	case errors.Is(err, matching.ErrSelfTarget):
		httpapi.WriteInvalidInput(c, []httpapi.RequestFieldIssue{{Pointer: pointer, Code: "invalid", Message: selfMsg}})
	case errors.Is(err, matching.ErrInvalidInput):
		httpapi.WriteInvalidInput(c, []httpapi.RequestFieldIssue{{Pointer: pointer, Code: "invalid", Message: invalidMsg}})
	case errors.Is(err, matching.ErrScoringUnavailable):
		httpapi.WriteProblemKind(c, http.StatusServiceUnavailable, "matching-unavailable",
			"Companion matching is temporarily unavailable", "Match scores could not be calculated right now. Please try again later.")
	case errors.Is(err, matching.ErrInvalidQuery):
		writeInvalidMatchingQuery(c)
	default:
		httpapi.WriteInternalError(c)
	}
}
