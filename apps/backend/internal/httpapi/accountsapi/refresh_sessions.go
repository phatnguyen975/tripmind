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

type RefreshSessionService interface {
	Renew(context.Context, string, time.Time) (accounts.Session, error)
	SignOut(context.Context, string, time.Time) error
}

func registerRefreshSessions(router *gin.Engine, origin string, sessions RefreshSessionService) {
	router.POST(sessionPath+"/renewal", httpapi.TrustedOrigin(origin), httpapi.AttemptLimit(30), func(c *gin.Context) {
		now := time.Now()
		session, err := sessions.Renew(c.Request.Context(), refreshValue(c), now)
		switch {
		case errors.Is(err, accounts.ErrRenewalRejected):
			httpapi.WriteProblemKind(c, http.StatusUnauthorized, "renewal-rejected", "Sign in again", "Your session could not be renewed. Sign in again.")
		case err != nil:
			httpapi.WriteInternalError(c)
		default:
			writeSession(c, session, now)
		}
	})
	router.DELETE(sessionPath, httpapi.TrustedOrigin(origin), func(c *gin.Context) {
		if err := sessions.SignOut(c.Request.Context(), refreshValue(c), time.Now()); err != nil {
			httpapi.WriteInternalError(c)
			return
		}
		clearSessionCookie(c)
		c.Header("Cache-Control", "no-store")
		c.Status(http.StatusNoContent)
	})
}
