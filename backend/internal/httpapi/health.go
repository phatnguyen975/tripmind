package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func registerHealthRoutes(router gin.IRoutes) {
	router.GET("/health", health)
}

func health(c *gin.Context) {
	c.Status(http.StatusNoContent)
}
