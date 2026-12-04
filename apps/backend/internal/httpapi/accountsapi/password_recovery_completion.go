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

const passwordRecoveryCompletionPath = "/accounts/password-recovery/completion"

type PasswordRecoveryCompleter interface {
	Complete(context.Context, string, string, time.Time) error
}

func registerPasswordRecoveryCompletion(router *gin.Engine, service PasswordRecoveryCompleter) {
	router.POST(passwordRecoveryCompletionPath, httpapi.AttemptLimit(10), func(c *gin.Context) {
		request, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		token, _ := request.NonEmptyString("resetToken", 8192, "Open the password reset form from your email.")
		password, passwordOK := request.String("newPassword", accounts.RegistrationPasswordMaxLength, "Use eight or more characters with uppercase, lowercase, a digit and a special character.")
		if passwordOK && !accounts.ValidNewPassword(password) {
			request.AddIssue("/newPassword", httpapi.FieldWeakPassword, "Use eight or more characters with uppercase, lowercase, a digit and a special character.")
		}
		request.RejectUnknown("resetToken", "newPassword")
		if request.WriteInvalidIfAny(c) {
			return
		}

		err := service.Complete(c.Request.Context(), token, password, time.Now())
		switch {
		case errors.Is(err, accounts.ErrInvalidNewPassword):
			httpapi.WriteInvalidInput(c, []httpapi.RequestFieldIssue{{Pointer: "/newPassword", Code: httpapi.FieldWeakPassword, Message: "Use eight or more characters with uppercase, lowercase, a digit and a special character."}})
		case errors.Is(err, accounts.ErrPasswordRecoveryRejected):
			httpapi.WriteProblemKind(c, http.StatusUnprocessableEntity, "recovery-rejected", "Recovery link cannot be used", "Request a new password reset link and open the latest email.")
		case err != nil:
			httpapi.WriteInternalError(c)
		default:
			c.Header("Cache-Control", "no-store")
			c.Status(http.StatusNoContent)
		}
	})
}
