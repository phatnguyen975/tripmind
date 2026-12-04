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

const registrationPath = "/accounts/registrations"

type RegistrationStarter interface {
	Start(context.Context, accounts.RegistrationInput, time.Time) (accounts.RegistrationResult, error)
}

type registrationResponse struct {
	Outcome           string    `json:"outcome"`
	RegistrationRef   string    `json:"registrationRef"`
	Delivery          string    `json:"delivery"`
	ExpiresAt         time.Time `json:"expiresAt"`
	ResendAvailableAt time.Time `json:"resendAvailableAt"`
}

func newRegistrationResponse(result accounts.RegistrationResult) registrationResponse {
	return registrationResponse{
		Outcome:           result.Outcome,
		RegistrationRef:   result.RegistrationRef,
		Delivery:          result.Delivery,
		ExpiresAt:         result.ExpiresAt,
		ResendAvailableAt: result.ResendAvailableAt,
	}
}

func registerRegistration(router *gin.Engine, service RegistrationStarter) {
	router.POST(registrationPath, func(c *gin.Context) {
		input, ok := readRegistration(c)
		if !ok {
			return
		}
		result, err := service.Start(c.Request.Context(), input, time.Now())
		switch {
		case errors.Is(err, accounts.ErrRegistrationUnavailable):
			httpapi.WriteProblemKind(c, http.StatusConflict, "registration-unavailable", "Registration is unavailable for this address", "Use sign-in for an existing account or resume verification from the original tab.")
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

func readRegistration(c *gin.Context) (accounts.RegistrationInput, bool) {
	request, ok := httpapi.ReadRequestObject(c)
	if !ok {
		return accounts.RegistrationInput{}, false
	}

	name, nameOK := request.String("displayName", accounts.RegistrationNameMaxLength, "Enter your display name.")
	if nameOK && !accounts.ValidRegistrationDisplayName(name) {
		request.AddIssue("/displayName", httpapi.FieldInvalid, "Enter your display name.")
	}
	email, emailOK := request.String("email", accounts.EmailMaxLength, "Enter a valid email address.")
	if emailOK && accounts.CanonicalEmail(email) == "" {
		request.AddIssue("/email", httpapi.FieldInvalid, "Enter a valid email address.")
	}
	password, passwordOK := request.String("password", accounts.RegistrationPasswordMaxLength, "Use eight or more characters with uppercase, lowercase, a digit and a special character.")
	if passwordOK && !accounts.ValidNewPassword(password) {
		request.AddIssue("/password", httpapi.FieldWeakPassword, "Use eight or more characters with uppercase, lowercase, a digit and a special character.")
	}
	request.RejectUnknown("displayName", "email", "password")
	if request.WriteInvalidIfAny(c) {
		return accounts.RegistrationInput{}, false
	}
	return accounts.RegistrationInput{DisplayName: name, Email: email, Password: password}, true
}
