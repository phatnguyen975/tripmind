package accounts

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var ErrInvalidInitialAdministrators = errors.New("invalid initial administrator configuration")

type InitialAdministratorInput struct {
	Email       string
	DisplayName string
	Password    string
}

type InitialAdministratorAccount struct {
	Email        string
	DisplayName  string
	PasswordHash string
}

type InitialAdministratorStore interface {
	ProvisionInitialAdministrators(context.Context, []InitialAdministratorAccount) (bool, error)
}

// InitialAdministratorSetup validates and hashes the complete configured set
// before asking the store to provision it atomically.
type InitialAdministratorSetup struct {
	Store     InitialAdministratorStore
	Passwords *Passwords
}

// Run returns true when this invocation provisions the configured set.
func (s InitialAdministratorSetup) Run(ctx context.Context, input []InitialAdministratorInput) (bool, error) {
	if s.Store == nil || s.Passwords == nil || len(input) == 0 {
		return false, ErrInvalidInitialAdministrators
	}

	accountsToCreate := make([]InitialAdministratorAccount, 0, len(input))
	emails := make(map[string]struct{}, len(input))
	for _, administrator := range input {
		email := CanonicalEmail(strings.TrimSpace(administrator.Email))
		displayName := strings.TrimSpace(administrator.DisplayName)
		if email == "" || displayName == "" || !ValidNewPassword(administrator.Password) {
			return false, ErrInvalidInitialAdministrators
		}
		if _, exists := emails[email]; exists {
			return false, ErrInvalidInitialAdministrators
		}
		emails[email] = struct{}{}
		accountsToCreate = append(accountsToCreate, InitialAdministratorAccount{Email: email, DisplayName: displayName})
	}

	for index, administrator := range input {
		hash, err := s.Passwords.Hash(ctx, administrator.Password)
		if err != nil {
			return false, fmt.Errorf("hash initial administrator password: %w", err)
		}
		accountsToCreate[index].PasswordHash = hash
	}

	provisioned, err := s.Store.ProvisionInitialAdministrators(ctx, accountsToCreate)
	if err != nil {
		return false, fmt.Errorf("provision initial administrators: %w", err)
	}
	return provisioned, nil
}
