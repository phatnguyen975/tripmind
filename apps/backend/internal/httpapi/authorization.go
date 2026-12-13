package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// BearerToken returns the access token of the Authorization header, or "" when
// the request carries no bearer token.
func BearerToken(c *gin.Context) string {
	scheme, raw, found := strings.Cut(c.GetHeader("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return raw
}

// RequireAuthority authenticates the request and delegates resource authorization to the operation.
func RequireAuthority(auth accounts.Authorization, allow func(*gin.Context, accounts.Authority) bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		authority, err := auth.Authenticate(c.Request.Context(), BearerToken(c), time.Now())
		switch {
		case errors.Is(err, accounts.ErrInvalidAccessToken):
			c.Header("WWW-Authenticate", "Bearer")
			WriteProblemKind(c, http.StatusUnauthorized, "invalid-access-token", "Sign in again", "A valid access token is required.")
		case errors.Is(err, accounts.ErrAccessDenied):
			WriteProblemKind(c, http.StatusForbidden, "access-denied", "Access denied", "You cannot access this resource.")
		case err != nil:
			WriteInternalError(c)
		case !allow(c, authority):
			WriteProblemKind(c, http.StatusForbidden, "access-denied", "Access denied", "You cannot access this resource.")
		default:
			c.Next()
		}
	}
}
