package bootstrap

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
)

// routeRegistration registers one capability after shared startup resources exist.
type routeRegistration func(context.Context, *gin.Engine, *pgxpool.Pool) func()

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
		groups = append(groups, func(ctx context.Context, router *gin.Engine, pool *pgxpool.Pool) func() {
			return registerAccounts(ctx, router, webOrigin, pool, accounts)
		})
	}

	return groups, nil
}
