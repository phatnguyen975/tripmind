package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const registrationResendPath = "/accounts/registrations/resend"

type registrationResender interface {
	Resend(context.Context, string, time.Time) (accounts.RegistrationResult, error)
}

func RegisterRegistrationResend(router *gin.Engine, service registrationResender) {
	router.POST(registrationResendPath, func(c *gin.Context) {
		reference, ok := readRegistrationResend(c)
		if !ok {
			return
		}

		result, err := service.Resend(c.Request.Context(), reference, time.Now())
		switch {
		case errors.Is(err, accounts.ErrInvalidRegistrationReference):
			accountProblem(c, http.StatusUnprocessableEntity, "registration-unavailable", "Registration cannot be resumed", "Use sign-in for an existing account or resume verification from the original tab.")
		case errors.Is(err, accounts.ErrRegistrationRateLimited):
			var retry interface{ RetryAfterSeconds() int }
			if errors.As(err, &retry) {
				c.Header("Retry-After", strconv.Itoa(retry.RetryAfterSeconds()))
			}
			accountProblem(c, http.StatusTooManyRequests, "rate-limited", "Try again later", "Wait before trying again.")
		case err != nil:
			writeAccountInternalError(c)
		default:
			c.Header("Cache-Control", "no-store")
			c.JSON(http.StatusAccepted, result)
		}
	})
}

func readRegistrationResend(c *gin.Context) (string, bool) {
	fields, object, ok := readJSONObject(c)
	if !ok {
		return "", false
	}
	if !object {
		writeInvalidInputProblem(c, []gin.H{{
			"pointer": "", "code": "invalid", "message": "Send a JSON object.",
		}})
		return "", false
	}

	value, exists := fields["registrationRef"]
	var reference string
	if !exists || json.Unmarshal(value, &reference) != nil || string(value) == "null" ||
		reference == "" || utf8.RuneCountInString(reference) > 512 || len(fields) != 1 {
		writeInvalidInputProblem(c, []gin.H{{
			"pointer": "/registrationRef", "code": "invalid",
			"message": "Resume registration from the original tab or start again.",
		}})
		return "", false
	}
	return reference, true
}
