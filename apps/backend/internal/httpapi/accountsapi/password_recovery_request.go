package accountsapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const passwordRecoveryRequestPath = "/accounts/password-recovery"

type PasswordRecoveryRequester interface {
	Request(context.Context, string, time.Time) (accounts.PasswordRecoveryRequestResult, error)
}

type passwordRecoveryRequestResponse struct {
	Outcome string `json:"outcome"`
}

func registerPasswordRecoveryRequest(router *gin.Engine, service PasswordRecoveryRequester) {
	router.POST(passwordRecoveryRequestPath, httpapi.AttemptLimit(10), func(c *gin.Context) {
		request, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		email, emailOK := request.String("email", accounts.EmailMaxLength, "Enter a valid email address.")
		if emailOK && accounts.CanonicalEmail(email) == "" {
			request.AddIssue("/email", httpapi.FieldInvalid, "Enter a valid email address.")
		}
		request.RejectUnknown("email")
		if request.WriteInvalidIfAny(c) {
			return
		}

		result, err := service.Request(c.Request.Context(), email, time.Now())
		if errors.Is(err, accounts.ErrInvalidPasswordRecoveryEmail) {
			httpapi.WriteInvalidInput(c, []httpapi.RequestFieldIssue{{Pointer: "/email", Code: httpapi.FieldInvalid, Message: "Enter a valid email address."}})
			return
		}
		if err != nil {
			httpapi.WriteInternalError(c)
			return
		}
		if result.DeliveryFailed {
			slog.Warn("password recovery email delivery failed")
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusAccepted, passwordRecoveryRequestResponse{Outcome: "accepted"})
	})
}
