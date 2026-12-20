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
	if _, _, err := loadPlaceSettings(get); err != nil {
		return err
	}
	_, err := get.AgentPlanning()
	return err
}

// prepareRouteGroups validates capability configuration before the server opens
// PostgreSQL, then returns the registrations to run once the pool is ready.
// Add a capability by preparing it here and keeping its wiring in its own file.
func prepareRouteGroups(get config.Settings, webOrigin string) ([]routeRegistration, error) {
	return prepareRouteGroupsWithAgentStages(get, webOrigin, AgentStages{})
}

func prepareRouteGroupsWithAgentStages(get config.Settings, webOrigin string, stages AgentStages) ([]routeRegistration, error) {
	var groups []routeRegistration

	places, placesEnabled, err := loadPlaceSettings(get)
	if err != nil {
		return nil, err
	}
	accounts, accountsEnabled, err := loadAccountSettings(get, webOrigin)
	if err != nil {
		return nil, err
	}
	if accountsEnabled {
		agentPlanning, err := get.AgentPlanning()
		if err != nil {
			return nil, err
		}
		composeStages, err := planningStages(get, agentPlanning, stages)
		if err != nil {
			return nil, err
		}
		groupAttempts, err := loadGroupSettings(get)
		if err != nil {
			return nil, err
		}
		scorer, scoringLimit, err := matchingScorer(get)
		if err != nil {
			return nil, err
		}
		groups = append(groups, func(ctx context.Context, router *gin.Engine, pool *pgxpool.Pool) func() {
			return registerAccounts(ctx, router, webOrigin, pool, accounts)
		})
		groups = append(groups, func(ctx context.Context, router *gin.Engine, pool *pgxpool.Pool) func() {
			return registerGroups(ctx, router, pool, accounts, groupAttempts)
		})
		// Place Activity needs the same session and account records. Its image
		// URLs come from the place media setting when that is configured.
		groups = append(groups, func(_ context.Context, router *gin.Engine, pool *pgxpool.Pool) func() {
			registerPlaceActivity(router, pool, accounts, places, placesEnabled)
			return nil // place activity owns no background work to stop
		})
		// Itinerary Planning needs the same session and account records.
		groups = append(groups, func(ctx context.Context, router *gin.Engine, pool *pgxpool.Pool) func() {
			composed := composeStages(pool)
			if stages.Now != nil {
				composed.Now = stages.Now
			}
			return registerPlanning(ctx, router, pool, accounts, agentPlanning, composed)
		})
		// Moments and Reactions need the same session and account records.
		groups = append(groups, func(_ context.Context, router *gin.Engine, pool *pgxpool.Pool) func() {
			registerPublishing(router, pool, accounts)
			return nil // publishing owns no background work to stop
		})
		// Stop Feedback needs the same session and account records.
		groups = append(groups, func(_ context.Context, router *gin.Engine, pool *pgxpool.Pool) func() {
			registerStopFeedback(router, pool, accounts)
			return nil // stop feedback owns no background work to stop
		})
		// Companion Matching needs the same session and account records.
		groups = append(groups, func(_ context.Context, router *gin.Engine, pool *pgxpool.Pool) func() {
			registerMatching(router, pool, accounts, scorer, scoringLimit)
			return nil // matching owns no background work to stop
		})
	}

	if placesEnabled {
		groups = append(groups, func(_ context.Context, router *gin.Engine, pool *pgxpool.Pool) func() {
			registerPlaces(router, pool, places)
			return nil // places owns no background work to stop
		})
	}

	return groups, nil
}
