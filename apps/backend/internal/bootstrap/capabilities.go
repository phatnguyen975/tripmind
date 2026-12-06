package bootstrap

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
)

// routeRegistration registers one capability after shared startup resources exist.
type routeRegistration func(context.Context, *gin.Engine, *pgxpool.Pool) func()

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
		groupAttempts, err := loadGroupSettings(get)
		if err != nil {
			return nil, err
		}
		groups = append(groups, func(ctx context.Context, router *gin.Engine, pool *pgxpool.Pool) func() {
			return registerAccounts(ctx, router, webOrigin, pool, accounts)
		})
		groups = append(groups, func(_ context.Context, router *gin.Engine, pool *pgxpool.Pool) func() {
			registerGroups(router, pool, accounts, groupAttempts)
			return nil // groups owns no background work to stop
		})
	}

	places, placesEnabled, err := loadPlaceSettings(get)
	if err != nil {
		return nil, err
	}
	if placesEnabled {
		groups = append(groups, func(_ context.Context, router *gin.Engine, pool *pgxpool.Pool) func() {
			registerPlaces(router, pool, places)
			return nil // places owns no background work to stop
		})
	}

	return groups, nil
}
