package bootstrap

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/placesapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

// loadPlacesEnabled validates the place discovery configuration before the
// server opens PostgreSQL. Place routes are enabled only when
// R2_PUBLIC_BASE_URL is set, because published images are served from it. An
// invalid value stops startup; an unset value leaves the routes absent.
func loadPlacesEnabled(get config.Settings) (bool, error) {
	mediaBaseURL, err := get.PublicMediaBaseURL()
	if err != nil {
		return false, fmt.Errorf("configure place discovery: %w", err)
	}
	return mediaBaseURL != "", nil
}

// registerPlaces binds the PostgreSQL place catalog and the places operations
// to the public place routes. This is the only place that knows the concrete
// adapter.
func registerPlaces(router *gin.Engine, pool *pgxpool.Pool) {
	catalog := postgres.PlaceCatalog{Pool: pool}
	placesapi.RegisterRoutes(router, placesapi.Services{
		FilterOptions: places.FilterOptionsReader{Store: catalog},
	})
}
