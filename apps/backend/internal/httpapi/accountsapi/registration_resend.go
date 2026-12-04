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

const registrationResendPath = "/accounts/registrations/resend"

type RegistrationResender interface {
	Resend(context.Context, string, time.Time) (accounts.RegistrationResult, error)
}

func registerRegistrationResend(router *gin.Engine, service RegistrationResender) {
	router.POST(registrationResendPath, func(c *gin.Context) {
		reference, ok := readRegistrationResend(c)
		if !ok {
			return
		}

		result, err := service.Resend(c.Request.Context(), reference, time.Now())
		switch {
		case errors.Is(err, accounts.ErrInvalidRegistrationReference):
			httpapi.WriteProblemKind(c, http.StatusUnprocessableEntity, "registration-unavailable", "Registration cannot be resumed", "Use sign-in for an existing account or resume verification from the original tab.")
		case errors.Is(err, accounts.ErrRegistrationRateLimited):
			httpapi.WriteRetryAfter(c, err)
		case err != nil:
			httpapi.WriteInternalError(c)
		default:
			c.Header("Cache-Control", "no-store")
			c.JSON(http.StatusAccepted, newRegistrationResponse(result))
		}
	})
}

func readRegistrationResend(c *gin.Context) (string, bool) {
	request, ok := httpapi.ReadRequestObject(c)
	if !ok {
		return "", false
	}
	const message = "Resume registration from the original tab or start again."
	reference, _ := request.InvalidString("registrationRef", 512, message)
	request.RejectUnknown("registrationRef")
	if request.WriteInvalidIfAny(c) {
		return "", false
	}
	return reference, true
}
