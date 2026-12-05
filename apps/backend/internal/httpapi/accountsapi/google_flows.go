package accountsapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const (
	googleSessionPath      = "/accounts/session/google"
	googleContactEmailPath = "/accounts/session/google/contact-email"
	googleIdentityPath     = "/accounts/me/google-identity"
)

type GoogleSignInExchanger interface {
	Exchange(context.Context, accounts.GoogleSignInInput, time.Time) (accounts.GoogleSignInResult, error)
}

type GoogleContactEmailSubmitter interface {
	Submit(context.Context, accounts.GoogleContactEmailInput, time.Time) (accounts.GoogleContactEmailResult, error)
}

type GoogleIdentityLinker interface {
	Link(context.Context, accounts.Authority, string, time.Time) error
}

type googleContinuationResponse struct {
	Outcome           string    `json:"outcome"`
	ContinuationToken string    `json:"continuationToken"`
	ExpiresAt         time.Time `json:"expiresAt"`
}

type googlePendingVerificationResponse struct {
	Outcome               string    `json:"outcome"`
	RegistrationRef       string    `json:"registrationRef"`
	Delivery              string    `json:"delivery"`
	ExpiresAt             time.Time `json:"expiresAt"`
	ResendAvailableAt     time.Time `json:"resendAvailableAt"`
	ContinuationToken     string    `json:"continuationToken"`
	ContinuationExpiresAt time.Time `json:"continuationExpiresAt"`
}

func registerGoogleSignIn(router *gin.Engine, origin string, service GoogleSignInExchanger) {
	router.POST(googleSessionPath, httpapi.TrustedOrigin(origin), httpapi.AttemptLimit(10), func(c *gin.Context) {
		request, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		attemptRef, attemptOK := request.NonEmptyString("attemptRef", 512, "Start Google sign-in again and complete the popup.")
		idToken, _ := request.NonEmptyString("idToken", 8192, "Complete the Google popup again.")
		request.RejectUnknown("attemptRef", "idToken")
		if request.WriteInvalidIfAny(c) {
			return
		}
		if !attemptOK {
			return
		}
		if service == nil {
			httpapi.WriteInternalError(c)
			return
		}

		now := time.Now()
		result, err := service.Exchange(c.Request.Context(), accounts.GoogleSignInInput{AttemptRef: attemptRef, IDToken: idToken}, now)
		switch {
		case errors.Is(err, accounts.ErrGoogleSignInRejected):
			httpapi.WriteProblemKind(c, http.StatusUnauthorized, "google-proof-rejected", "Google sign-in proof is invalid", "Start Google sign-in again and complete the popup.")
		case errors.Is(err, accounts.ErrGoogleAccessDenied):
			httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied", "Google sign-in is unavailable", "Your account cannot perform this action.")
		case err != nil:
			httpapi.WriteInternalError(c)
		case result.Outcome == accounts.GoogleOutcomeSignedIn && result.Session != nil:
			writeSession(c, *result.Session, now)
		case result.Outcome == accounts.GoogleOutcomeVerificationRequired:
			c.Header("Cache-Control", "no-store")
			c.JSON(http.StatusAccepted, googlePendingVerificationResponse{
				Outcome: result.Outcome, RegistrationRef: result.RegistrationRef,
				Delivery: result.Delivery, ExpiresAt: result.ExpiresAt,
				ResendAvailableAt:     result.ResendAvailableAt,
				ContinuationToken:     result.ContinuationToken,
				ContinuationExpiresAt: result.ContinuationExpiresAt,
			})
		case result.Outcome == accounts.GoogleOutcomeContactEmail || result.Outcome == accounts.GoogleOutcomeExistingSignIn:
			c.Header("Cache-Control", "no-store")
			c.JSON(http.StatusOK, googleContinuationResponse{
				Outcome: result.Outcome, ContinuationToken: result.ContinuationToken,
				ExpiresAt: result.ContinuationExpiresAt,
			})
		default:
			httpapi.WriteInternalError(c)
		}
	})
}

func registerGoogleContactEmail(router *gin.Engine, origin string, service GoogleContactEmailSubmitter) {
	router.POST(googleContactEmailPath, httpapi.TrustedOrigin(origin), httpapi.AttemptLimit(10), func(c *gin.Context) {
		request, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		email, emailOK := request.String("email", accounts.EmailMaxLength, "Enter a valid email address.")
		if emailOK && accounts.CanonicalEmail(email) == "" {
			request.AddIssue("/email", httpapi.FieldInvalid, "Enter a valid email address.")
		}
		continuation := mustString(request, "continuationToken", 8192, "Start Google sign-in again to continue.")
		request.RejectUnknown("email", "continuationToken")
		if request.WriteInvalidIfAny(c) {
			return
		}
		if !emailOK || service == nil {
			if service == nil {
				httpapi.WriteInternalError(c)
			}
			return
		}

		now := time.Now()
		result, err := service.Submit(c.Request.Context(), accounts.GoogleContactEmailInput{
			Email: email, ContinuationToken: continuation,
		}, now)
		switch {
		case errors.Is(err, accounts.ErrInvalidGoogleContactEmail):
			httpapi.WriteInvalidInput(c, []httpapi.RequestFieldIssue{{Pointer: "/email", Code: httpapi.FieldInvalid, Message: "Enter a valid email address."}})
		case errors.Is(err, accounts.ErrInvalidGoogleContinuation):
			httpapi.WriteProblemKind(c, http.StatusUnauthorized, "google-proof-rejected", "Google sign-in proof is invalid", "Start Google sign-in again and complete the popup.")
		case errors.Is(err, accounts.ErrGoogleAccessDenied):
			httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied", "Google registration is unavailable", "Your account cannot perform this action.")
		case errors.Is(err, accounts.ErrRegistrationRateLimited):
			httpapi.WriteRetryAfter(c, err)
		case err != nil:
			httpapi.WriteInternalError(c)
		case result.Outcome == accounts.GoogleOutcomeExistingSignIn:
			c.Header("Cache-Control", "no-store")
			c.JSON(http.StatusOK, googleContinuationResponse{
				Outcome: result.Outcome, ContinuationToken: result.ContinuationToken,
				ExpiresAt: result.ContinuationExpiresAt,
			})
		case result.Outcome == accounts.GoogleOutcomeVerificationRequired:
			c.Header("Cache-Control", "no-store")
			c.JSON(http.StatusAccepted, googlePendingVerificationResponse{
				Outcome: result.Outcome, RegistrationRef: result.RegistrationRef,
				Delivery: result.Delivery, ExpiresAt: result.ExpiresAt,
				ResendAvailableAt:     result.ResendAvailableAt,
				ContinuationToken:     result.ContinuationToken,
				ContinuationExpiresAt: result.ContinuationExpiresAt,
			})
		default:
			httpapi.WriteInternalError(c)
		}
	})
}

func registerGoogleIdentityLink(router *gin.Engine, auth accounts.Authorization, service GoogleIdentityLinker) {
	member := httpapi.RequireAuthority(auth, func(c *gin.Context, authority accounts.Authority) bool {
		if authority.Role != accounts.RoleMember {
			return false
		}
		c.Set("googleIdentityLinkActor", authority)
		return true
	})
	router.PUT(googleIdentityPath, member, httpapi.AttemptLimit(10), func(c *gin.Context) {
		actorValue, exists := c.Get("googleIdentityLinkActor")
		actor, valid := actorValue.(accounts.Authority)
		if !exists || !valid || service == nil {
			httpapi.WriteInternalError(c)
			return
		}
		request, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		continuation := mustString(request, "continuationToken", 8192, "Start Google sign-in again to continue.")
		request.RejectUnknown("continuationToken")
		if request.WriteInvalidIfAny(c) {
			return
		}
		err := service.Link(c.Request.Context(), actor, continuation, time.Now())
		switch {
		case errors.Is(err, accounts.ErrGoogleLinkRejected):
			writeGoogleProofRejected(c)
		case errors.Is(err, accounts.ErrGoogleAccessDenied):
			httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied", "Account is not eligible for this operation", "Your account cannot perform this action.")
		case errors.Is(err, accounts.ErrGoogleLinkConflict):
			httpapi.WriteProblemKind(c, http.StatusConflict, "identity-link-conflict", "Google identity cannot be linked to this account", "This Google identity cannot be linked to the signed-in account.")
		case err != nil:
			httpapi.WriteInternalError(c)
		default:
			c.Header("Cache-Control", "no-store")
			c.Status(http.StatusNoContent)
		}
	})
}

func writeGoogleProofRejected(c *gin.Context) {
	httpapi.WriteProblemKind(c, http.StatusUnprocessableEntity, "google-proof-rejected", "Google link proof is invalid", "Start Google sign-in again and complete the popup.")
}
