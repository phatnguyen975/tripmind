package httpapi

import (
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// PublicAuthority serves a public read that adapts to an active session. It
// never rejects a request for its token: a missing, malformed, expired or
// superseded token, and the token of a pending or suspended account, are
// served as signed out. onSession runs only for the account of a valid token
// that is active; any role qualifies. A failure to look the account up is the
// only error.
func PublicAuthority(auth accounts.Authorization, onSession func(*gin.Context, accounts.Authority)) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		scheme, raw, found := strings.Cut(c.GetHeader("Authorization"), " ")
		if !found || !strings.EqualFold(scheme, "Bearer") {
			raw = ""
		}
		authority, err := auth.Authenticate(c.Request.Context(), raw, time.Now())
		switch {
		case err == nil:
			onSession(c, authority)
		case errors.Is(err, accounts.ErrInvalidAccessToken), errors.Is(err, accounts.ErrAccessDenied):
			// Served as signed out, without a challenge.
		default:
			slog.Error("public read authentication failed", "error", err)
			WriteInternalError(c)
			return
		}
		c.Next()
	}
}
