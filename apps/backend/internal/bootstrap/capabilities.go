package bootstrap

import (
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
)

// routeRegistration registers one capability after shared startup resources exist.
type routeRegistration func(*gin.Engine, *pgxpool.Pool)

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

	return groups, nil
}
