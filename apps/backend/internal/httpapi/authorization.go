package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// RequireAuthority authenticates the request and delegates resource authorization to the operation.
func RequireAuthority(auth accounts.Authorization, allow func(*gin.Context, accounts.Authority) bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		scheme, raw, found := strings.Cut(c.GetHeader("Authorization"), " ")
		if !found || !strings.EqualFold(scheme, "Bearer") {
			raw = ""
		}
		authority, err := auth.Authenticate(c.Request.Context(), raw, time.Now())
		switch {
		case errors.Is(err, accounts.ErrInvalidAccessToken):
			c.Header("WWW-Authenticate", "Bearer")
			accountProblem(c, http.StatusUnauthorized, "invalid-access-token", "Sign in again", "A valid access token is required.")
		case errors.Is(err, accounts.ErrAccessDenied):
			accountProblem(c, http.StatusForbidden, "access-denied", "Access denied", "You cannot access this resource.")
		case err != nil:
			writeAccountInternalError(c)
		case !allow(c, authority):
			accountProblem(c, http.StatusForbidden, "access-denied", "Access denied", "You cannot access this resource.")
		default:
			c.Next()
		}
	}
}
