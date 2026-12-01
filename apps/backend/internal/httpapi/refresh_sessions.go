package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

func RegisterRefreshSessions(router *gin.Engine, origin string, sessions accounts.RefreshSessions) {
	router.POST(sessionPath+"/renewal", trustedOrigin(origin), attemptLimit(30), func(c *gin.Context) {
		now := time.Now()
		session, err := sessions.Renew(c.Request.Context(), refreshValue(c), now)
		switch {
		case errors.Is(err, accounts.ErrRenewalRejected):
			accountProblem(c, http.StatusUnauthorized, "renewal-rejected", "Sign in again", "Your session could not be renewed. Sign in again.")
		case err != nil:
			writeAccountInternalError(c)
		default:
			writeSession(c, session, now)
		}
	})
	router.DELETE(sessionPath, trustedOrigin(origin), func(c *gin.Context) {
		if err := sessions.SignOut(c.Request.Context(), refreshValue(c), time.Now()); err != nil {
			writeAccountInternalError(c)
			return
		}
		http.SetCookie(c.Writer, &http.Cookie{
			Name: refreshCookie, Path: sessionPath, MaxAge: -1, Expires: time.Unix(0, 0).UTC(),
			Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
		})
		c.Header("Cache-Control", "no-store")
		c.Status(http.StatusNoContent)
	})
}

func refreshValue(c *gin.Context) string {
	cookie, _ := c.Request.Cookie(refreshCookie)
	if cookie == nil {
		return ""
	}
	return cookie.Value
}
