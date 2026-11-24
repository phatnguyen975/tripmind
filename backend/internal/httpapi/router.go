package httpapi

import "github.com/gin-gonic/gin"

// NewRouter creates the HTTP router and registers the API routes and middleware.
func NewRouter() *gin.Engine {
	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())
	registerRoutes(router)
	return router
}

func registerRoutes(router gin.IRoutes) {
	registerHealthRoutes(router)
}
