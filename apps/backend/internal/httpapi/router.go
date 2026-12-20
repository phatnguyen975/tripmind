package httpapi

import (
	"log/slog"
	"net/http"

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
		gin.LoggerWithConfig(gin.LoggerConfig{SkipQueryString: true}),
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
