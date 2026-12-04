package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const initialAdministratorScope = "initial_administrators"

// InitialAdministrators persists one-time administrator setup atomically.
type InitialAdministrators struct {
	Pool *pgxpool.Pool
}

func (s InitialAdministrators) ProvisionInitialAdministrators(ctx context.Context, administrators []accounts.InitialAdministratorAccount) (bool, error) {
	if s.Pool == nil || len(administrators) == 0 {
		return false, errors.New("initial administrator store is not configured")
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return false, fmt.Errorf("begin administrator setup: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, initialAdministratorScope); err != nil {
		return false, fmt.Errorf("lock administrator setup: %w", err)
	}
	var completed bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM auth_bootstrap_states WHERE scope = $1)`, initialAdministratorScope).Scan(&completed); err != nil {
		return false, fmt.Errorf("read administrator setup state: %w", err)
	}
	if completed {
		return false, nil
	}
	var hasAdministrator bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE role = 'admin')`).Scan(&hasAdministrator); err != nil {
		return false, fmt.Errorf("check existing administrators: %w", err)
	}
	if hasAdministrator {
		return false, nil
	}

	for _, administrator := range administrators {
		id, err := randomUUID()
		if err != nil {
			return false, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
			VALUES ($1, $2, $3, 'admin', 'active', $4, now())
		`, id, administrator.Email, administrator.DisplayName, administrator.PasswordHash); err != nil {
			return false, fmt.Errorf("insert initial administrator: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO auth_bootstrap_states (scope, completed_at) VALUES ($1, now())`, initialAdministratorScope); err != nil {
		return false, fmt.Errorf("record administrator setup completion: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit administrator setup: %w", err)
	}
	return true, nil
}

func randomUUID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", errors.New("generate initial administrator ID")
	}
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[0:4], id[4:6], id[6:8], id[8:10], id[10:16]), nil
}
