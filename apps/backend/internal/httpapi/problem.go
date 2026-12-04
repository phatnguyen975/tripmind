package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// WriteProblem writes a Problem Details response and prevents shared caching.
func WriteProblem(c *gin.Context, status int, body gin.H) {
	c.Header("Content-Type", "application/problem+json")
	c.Header("Cache-Control", "no-store")
	body["status"] = status
	c.AbortWithStatusJSON(status, body)
}

// WriteProblemKind writes a stable application problem type with display text.
func WriteProblemKind(c *gin.Context, status int, kind, title, detail string) {
	WriteProblem(c, status, gin.H{"type": "urn:tripmind:problem:" + kind, "title": title, "detail": detail})
}

// WriteInternalError returns the safe generic failure response.
func WriteInternalError(c *gin.Context) {
	WriteProblemKind(c, http.StatusInternalServerError, "internal-error",
		"The request could not be completed", "TripMind could not complete the request. Try again later.")
}

// WriteInvalidInput writes rejected request fields in the published shape.
func WriteInvalidInput(c *gin.Context, issues []RequestFieldIssue) {
	WriteProblem(c, http.StatusUnprocessableEntity, gin.H{
		"type": "urn:tripmind:problem:invalid-input", "title": "Invalid request fields",
		"detail": "Correct the listed fields and try again.", "errors": issues,
	})
}
