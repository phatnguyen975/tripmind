package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func trustedOrigin(origin string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if origin == "" || c.GetHeader("Origin") != origin {
			writeProblem(c, http.StatusForbidden, gin.H{
				"type":   "urn:tripmind:problem:origin-not-allowed",
				"title":  "Browser origin is not allowed",
				"detail": "Open TripMind from its official web address and retry.",
			})
			return
		}
		c.Next()
	}
}

func writeProblem(c *gin.Context, status int, body gin.H) {
	c.Header("Content-Type", "application/problem+json")
	c.Header("Cache-Control", "no-store")
	body["status"] = status
	c.AbortWithStatusJSON(status, body)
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
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type")
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
