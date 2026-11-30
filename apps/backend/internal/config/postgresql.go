package config

import (
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

type PostgreSQLConfig struct {
	DSN string
}

func (get Settings) PostgreSQL() (PostgreSQLConfig, error) {
	dsn := get("DATABASE_URL")
	if strings.TrimSpace(dsn) == "" {
		return PostgreSQLConfig{}, errors.New("DATABASE_URL is required")
	}
	if _, err := pgx.ParseConfig(dsn); err != nil {
		return PostgreSQLConfig{}, errors.New("DATABASE_URL is invalid")
	}
	return PostgreSQLConfig{DSN: dsn}, nil
}
