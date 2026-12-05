package bootstrap

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/media"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/placesapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

// loadPlaceSettings validates the place discovery configuration before the
// server opens PostgreSQL. Place routes are enabled only when
// R2_PUBLIC_BASE_URL is set, because published images are served from it. An
// invalid value stops startup; an unset value leaves the routes absent.
func loadPlaceSettings(get config.Settings) (placeSettings, bool, error) {
	mediaBaseURL, err := get.PublicMediaBaseURL()
	if err != nil {
		return placeSettings{}, false, fmt.Errorf("configure place discovery: %w", err)
	}
	if mediaBaseURL == "" {
		return placeSettings{}, false, nil
	}
	urls, err := media.NewPublicURLs(mediaBaseURL)
	if err != nil {
		return placeSettings{}, false, fmt.Errorf("configure place discovery: R2_PUBLIC_BASE_URL: %w", err)
	}
	return placeSettings{media: urls}, true, nil
}

type placeSettings struct {
	media media.PublicURLs
}

// registerPlaces binds the PostgreSQL place catalog and the places operations
// to the public place routes. This is the only place that knows the concrete
// adapter.
func registerPlaces(router *gin.Engine, pool *pgxpool.Pool, settings placeSettings) {
	catalog := postgres.PlaceCatalog{Pool: pool}
	placesapi.RegisterRoutes(router, placesapi.Services{
		FilterOptions: places.FilterOptionsReader{Store: catalog},
		Search:        places.Searcher{Store: catalog, Media: settings.media},
		Details:       places.DetailsReader{Store: catalog, Media: settings.media},
	})
}
