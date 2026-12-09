package httpapi

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// corsAllowedMethods lists, in one place, the methods a browser on the
// configured origin may use. PATCH is not CORS-safelisted, so a browser sends
// it only if the preflight answer names it.
var corsAllowedMethods = strings.Join([]string{
	http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete,
}, ", ")

// TrustedOrigin rejects browser requests that do not carry the configured origin.
func TrustedOrigin(origin string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if origin == "" || c.GetHeader("Origin") != origin {
			WriteProblemKind(c, http.StatusForbidden, "origin-not-allowed",
				"Browser origin is not allowed", "Open TripMind from its official web address and retry.")
			return
		}
		c.Next()
	}
}

func browserCORS(origin string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Add("Vary", "Origin")
		preflight := c.Request.Method == http.MethodOptions &&
			c.GetHeader("Access-Control-Request-Method") != ""
		if preflight {
			c.Writer.Header().Add("Vary", "Access-Control-Request-Method, Access-Control-Request-Headers")
		}
		if origin == "" || c.GetHeader("Origin") != origin {
			c.Next()
			return
		}
		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Access-Control-Expose-Headers", "Retry-After")
		if preflight {
			c.Header("Access-Control-Allow-Methods", corsAllowedMethods)
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key")
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
