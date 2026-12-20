package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// NewRouter creates the HTTP router and registers the API routes and middleware.
func NewRouter(webOrigin string) *gin.Engine {
	router := gin.New()
	router.ForwardedByClientIP = false
	// Match routes on the escaped path so a percent-encoded slash stays inside
	// one path value instead of splitting it. Gin still unescapes each value.
	router.UseRawPath = true
	router.Use(
		accessLog,
		gin.CustomRecoveryWithWriter(nil, recoverRequest),
	)
	router.Use(browserCORS(webOrigin))
	router.GET("/health", health)
	router.GET("/version", version)
	return router
}

func recoverRequest(c *gin.Context, _ any) {
	slog.Error("HTTP handler panicked")
	WriteProblemKind(c, http.StatusInternalServerError, "internal-error",
		"The request could not be completed", "TripMind could not complete the request. Try again later.")
}

// accessLog records each request as a structured slog record. It logs the
// route template instead of the path, so path values and query strings stay
// out of the logs.
func accessLog(c *gin.Context) {
	started := time.Now()
	c.Next()
	route := c.FullPath()
	if route == "" {
		route = "unmatched"
	}
	slog.InfoContext(c.Request.Context(), "HTTP request",
		slog.String("method", c.Request.Method),
		slog.String("route", route),
		slog.Int("status", c.Writer.Status()),
		slog.Int64("duration_ms", time.Since(started).Milliseconds()),
	)
}
