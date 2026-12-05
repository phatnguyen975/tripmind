package bootstrap

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const administratorSetupTimeout = 30 * time.Second

// RunInitialAdministratorSetup provisions configured initial administrators.
// It is exposed through cmd/adminsetup and is not registered as an HTTP route.
func RunInitialAdministratorSetup() (bool, error) {
	get, err := config.Environment()
	if err != nil {
		return false, fmt.Errorf("load administrator setup configuration: %w", err)
	}
	input, err := get.InitialAdministrators()
	if err != nil {
		return false, err
	}
	database, err := get.PostgreSQL()
	if err != nil {
		return false, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), administratorSetupTimeout)
	defer cancel()
	pool, err := pgxpool.New(ctx, database.DSN)
	if err != nil {
		return false, fmt.Errorf("configure administrator setup database: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return false, fmt.Errorf("connect administrator setup database: %w", err)
	}
	return (accounts.InitialAdministratorSetup{
		Store:     postgres.InitialAdministrators{Pool: pool},
		Passwords: accounts.NewPasswords(),
	}).Run(ctx, toInitialAdministratorInputs(input))
}

func toInitialAdministratorInputs(input []config.InitialAdministrator) []accounts.InitialAdministratorInput {
	converted := make([]accounts.InitialAdministratorInput, len(input))
	for index, administrator := range input {
		converted[index] = accounts.InitialAdministratorInput{
			Email: administrator.Email, DisplayName: administrator.DisplayName, Password: administrator.Password,
		}
	}
	return converted
}
