package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// writeProblem writes a Problem Details response and prevents shared caching.
func writeProblem(c *gin.Context, status int, body gin.H) {
	c.Header("Content-Type", "application/problem+json")
	c.Header("Cache-Control", "no-store")
	body["status"] = status
	c.AbortWithStatusJSON(status, body)
}

func accountProblem(c *gin.Context, status int, kind, title, detail string) {
	writeProblem(c, status, gin.H{"type": "urn:tripmind:problem:" + kind, "title": title, "detail": detail})
}

func writeAccountInternalError(c *gin.Context) {
	accountProblem(c, http.StatusInternalServerError, "internal-error",
		"The request could not be completed", "TripMind could not complete the request. Try again later.")
}

func writeInvalidInputProblem(c *gin.Context, issues []requestFieldIssue) {
	writeProblem(c, http.StatusUnprocessableEntity, gin.H{
		"type": "urn:tripmind:problem:invalid-input", "title": "Invalid request fields",
		"detail": "Correct the listed fields and try again.", "errors": issues,
	})
}
