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

type PasswordSigner interface {
	SignIn(context.Context, string, string, time.Time) (accounts.Session, error)
}

func registerPasswordSignIn(router *gin.Engine, origin string, service PasswordSigner) {
	router.POST(sessionPath, httpapi.TrustedOrigin(origin), httpapi.AttemptLimit(10), func(c *gin.Context) {
		request, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		email, emailOK := request.NonEmptyString("email", accounts.EmailMaxLength, "Enter a valid email address.")
		if emailOK && accounts.CanonicalEmail(email) == "" {
			request.AddIssue("/email", httpapi.FieldInvalid, "Enter a valid email address.")
		}
		password, _ := request.NonEmptyString("password", 8192, "Enter your existing password.")
		request.RejectUnknown("email", "password")
		if request.WriteInvalidIfAny(c) {
			return
		}

		now := time.Now()
		session, err := service.SignIn(c.Request.Context(), email, password, now)
		switch {
		case errors.Is(err, accounts.ErrSignInRejected):
			httpapi.WriteProblemKind(c, http.StatusUnauthorized, "sign-in-rejected", "Sign-in could not be completed", "Check your credentials or use password recovery if available.")
		case err != nil:
			httpapi.WriteInternalError(c)
		default:
			writeSession(c, session, now)
		}
	})
}
