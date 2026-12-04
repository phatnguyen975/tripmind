package bootstrap

import (
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
)

// routeRegistration registers one capability after shared startup resources exist.
type routeRegistration func(*gin.Engine, *pgxpool.Pool)

// validateWithoutDatabase checks the settings that must stop startup even when
// DATABASE_URL is unset and the server exposes health only. Accounts are not
// among them: their configuration is read only once a database is configured.
func validateWithoutDatabase(get config.Settings) error {
	_, _, err := loadPlaceSettings(get)
	return err
}

// prepareRouteGroups validates capability configuration before the server opens
// PostgreSQL, then returns the registrations to run once the pool is ready.
// Add a capability by preparing it here and keeping its wiring in its own file.
func prepareRouteGroups(get config.Settings, webOrigin string) ([]routeRegistration, error) {
	var groups []routeRegistration

	accounts, accountsEnabled, err := loadAccountSettings(get, webOrigin)
	if err != nil {
		return nil, err
	}
	if accountsEnabled {
		groups = append(groups, func(router *gin.Engine, pool *pgxpool.Pool) {
			registerAccounts(router, webOrigin, pool, accounts)
		})
	}

	places, placesEnabled, err := loadPlaceSettings(get)
	if err != nil {
		return nil, err
	}
	if placesEnabled {
		groups = append(groups, func(router *gin.Engine, pool *pgxpool.Pool) {
			registerPlaces(router, pool, places)
		})
	}

	return groups, nil
}
