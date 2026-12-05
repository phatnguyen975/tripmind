// Package placesapi registers the public place discovery routes and maps
// requests to places operations. It owns wire types and request validation but
// no business rules. Its routes take no credential.
package placesapi

import "github.com/gin-gonic/gin"

// Services supplies the places operations exposed by this package.
type Services struct {
	FilterOptions FilterOptionsService
	Search        SearchService
	Details       DetailsService
}

// RegisterRoutes composes every places endpoint on the shared router.
func RegisterRoutes(router *gin.Engine, services Services) {
	registerFilterOptions(router, services.FilterOptions)
	registerSearch(router, services.Search)
	registerDetails(router, services.Details)
}
