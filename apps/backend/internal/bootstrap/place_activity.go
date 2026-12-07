package bootstrap

import (
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/placesapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

// registerPlaceActivity binds the PostgreSQL activity adapter and the member
// operations to the Place Activity routes. Like groups, the routes have no
// setting of their own: they are registered together with accounts, whose
// access tokens and account records they depend on, so the health-only
// configuration exposes none. Image URLs are built from R2_PUBLIC_BASE_URL
// when the place media setting is configured; without it entries carry no
// primary image.
func registerPlaceActivity(router *gin.Engine, pool *pgxpool.Pool, settings accountSettings, place placeSettings, mediaConfigured bool) {
	var urls places.MediaURLs
	if mediaConfigured {
		urls = place.media
	}
	store := postgres.PlaceActivity{Pool: pool}
	placesapi.RegisterActivityRoutes(router, placesapi.ActivityServices{
		Authorization: accounts.Authorization{
			Tokens: accounts.NewAccessTokens(settings.accessTokenKey),
			Store:  postgres.AccountSessions{Pool: pool},
		},
		Save:       places.PlaceSaver{Store: store, Media: urls},
		Remove:     places.PlaceRemover{Store: store},
		List:       places.PlaceLister{Store: store, Media: urls},
		CheckIn:    places.CheckInRecorder{Store: store},
		Visited:    places.VisitedLister{Store: store},
		Rate:       places.PlaceRater{Store: store},
		MyActivity: places.PlaceActivityReader{Store: store},
	})
}
