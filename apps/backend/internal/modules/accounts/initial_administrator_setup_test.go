package accounts

import (
	"context"
	"errors"
	"testing"
)

func TestInitialAdministratorSetup(t *testing.T) {
	valid := []InitialAdministratorInput{
		{Email: "Admin@Example.com", DisplayName: " Admin One ", Password: "Example1!"},
		{Email: "second@example.com", DisplayName: "Admin Two", Password: "Example2!"},
	}
	tests := []struct {
		name       string
		input      []InitialAdministratorInput
		storeError error
		wantError  bool
	}{
		{name: "valid administrators", input: valid},
		{name: "empty list", wantError: true},
		{name: "invalid email", input: []InitialAdministratorInput{{Email: "not-an-email", DisplayName: "Admin", Password: "Example1!"}}, wantError: true},
		{name: "duplicate canonical email", input: []InitialAdministratorInput{{Email: "Admin@example.com", DisplayName: "One", Password: "Example1!"}, {Email: "admin@example.com", DisplayName: "Two", Password: "Example2!"}}, wantError: true},
		{name: "empty display name", input: []InitialAdministratorInput{{Email: "admin@example.com", DisplayName: " ", Password: "Example1!"}}, wantError: true},
		{name: "weak password", input: []InitialAdministratorInput{{Email: "admin@example.com", DisplayName: "Admin", Password: "weak"}}, wantError: true},
		{name: "store failure", input: valid, storeError: errors.New("database unavailable"), wantError: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := &initialAdministratorSetupStore{err: test.storeError}
			setup := InitialAdministratorSetup{Store: store, Passwords: NewPasswords()}
			_, err := setup.Run(context.Background(), test.input)
			if (err != nil) != test.wantError {
				t.Fatalf("Run() error = %v, wantError %t", err, test.wantError)
			}
			if test.wantError && store.called && test.storeError == nil {
				t.Fatal("store called for invalid administrator input")
			}
			if test.storeError != nil && !errors.Is(err, test.storeError) {
				t.Fatalf("Run() error = %v, want wrapped store error", err)
			}
			if test.name == "valid administrators" {
				if !store.called || len(store.admins) != 2 {
					t.Fatalf("store got %d administrators, called=%t", len(store.admins), store.called)
				}
				if store.admins[0].Email != "admin@example.com" || store.admins[0].DisplayName != "Admin One" {
					t.Fatalf("administrator was not canonicalized: %#v", store.admins[0])
				}
				if store.admins[0].PasswordHash == "Example1!" || store.admins[0].PasswordHash == "" {
					t.Fatal("store received a missing or plaintext password")
				}
			}
		})
	}
}

type initialAdministratorSetupStore struct {
	admins []InitialAdministratorAccount
	err    error
	called bool
}

func (s *initialAdministratorSetupStore) ProvisionInitialAdministrators(_ context.Context, administrators []InitialAdministratorAccount) (bool, error) {
	s.called = true
	s.admins = administrators
	return s.err == nil, s.err
}
