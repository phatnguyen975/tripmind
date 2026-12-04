package accounts

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"
)

func TestPasswordSignInCreatesSessionForCanonicalEmail(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	password := "Established1!Password"
	hash := signInTestHash(password)
	store := &passwordSignInStoreStub{
		account: PasswordAccount{ID: "account-1", Status: "active", PasswordHash: &hash, AuthVersion: 4},
		profile: SessionAccount{ID: "account-1", Role: "member", DisplayName: "Member", Email: "member@example.test"},
	}
	tokens := NewAccessTokens([]byte(strings.Repeat("k", 32)))
	service := PasswordSignIn{Store: store, Passwords: NewPasswords(), Tokens: tokens}

	session, err := service.SignIn(context.Background(), " Member@Example.Test ", password, now)
	if err != nil {
		t.Fatal(err)
	}
	if store.email != "member@example.test" {
		t.Fatalf("lookup email = %q, want canonical email", store.email)
	}
	if store.created == 0 || store.createdAccount.ID != "account-1" {
		t.Fatal("successful authentication did not persist a session for the account")
	}
	if session.Account.Email != "member@example.test" {
		t.Fatalf("session email = %q, want the account email", session.Account.Email)
	}
	if session.RefreshToken == "" || session.RefreshExpiresAt != now.Add(RefreshFamilyLifetime) {
		t.Fatal("session is missing its refresh credential or family deadline")
	}
	id, version, err := tokens.Verify(session.AccessToken, now)
	if err != nil || id != "account-1" || version != 4 {
		t.Fatalf("access token identity/version = %q/%d, err = %v", id, version, err)
	}
}

func TestPasswordSignInRejectsUnavailableCredentialsWithoutCreatingSession(t *testing.T) {
	validHash := signInTestHash("Established1!Password")
	for _, test := range []struct {
		name    string
		account PasswordAccount
		findErr error
		secret  string
	}{
		{name: "unknown account", findErr: ErrSignInRejected, secret: "any-password"},
		{name: "pending account", account: PasswordAccount{ID: "pending", Status: "pending_activation", PasswordHash: &validHash}, secret: "Established1!Password"},
		{name: "account without password", account: PasswordAccount{ID: "google-only", Status: "active"}, secret: "Established1!Password"},
		{name: "wrong password", account: PasswordAccount{ID: "member", Status: "active", PasswordHash: &validHash}, secret: "wrong-password"},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &passwordSignInStoreStub{account: test.account, findErr: test.findErr}
			service := PasswordSignIn{Store: store, Passwords: NewPasswords(), Tokens: NewAccessTokens([]byte(strings.Repeat("k", 32)))}

			if _, err := service.SignIn(context.Background(), "member@example.test", test.secret, time.Now()); !errors.Is(err, ErrSignInRejected) {
				t.Fatalf("SignIn() error = %v, want generic credential rejection", err)
			}
			if store.created != 0 {
				t.Fatal("rejected credentials created a session")
			}
		})
	}
}

func TestPasswordSignInPropagatesStoreFailures(t *testing.T) {
	storeErr := errors.New("database unavailable")
	store := &passwordSignInStoreStub{findErr: storeErr}
	service := PasswordSignIn{Store: store, Passwords: NewPasswords(), Tokens: NewAccessTokens([]byte(strings.Repeat("k", 32)))}

	if _, err := service.SignIn(context.Background(), "member@example.test", "password", time.Now()); !errors.Is(err, storeErr) {
		t.Fatalf("SignIn() error = %v, want store failure", err)
	}
	if store.created != 0 {
		t.Fatal("session persistence ran after account lookup failed")
	}
}

func TestPasswordSignInPropagatesSessionPersistenceFailure(t *testing.T) {
	password := "Established1!Password"
	hash := signInTestHash(password)
	storeErr := errors.New("session write failed")
	store := &passwordSignInStoreStub{
		account:   PasswordAccount{ID: "account-1", Status: "active", PasswordHash: &hash, AuthVersion: 1},
		createErr: storeErr,
	}
	service := PasswordSignIn{Store: store, Passwords: NewPasswords(), Tokens: NewAccessTokens([]byte(strings.Repeat("k", 32)))}

	if _, err := service.SignIn(context.Background(), "member@example.test", password, time.Now()); !errors.Is(err, storeErr) {
		t.Fatalf("SignIn() error = %v, want persistence failure", err)
	}
}

type passwordSignInStoreStub struct {
	account        PasswordAccount
	profile        SessionAccount
	findErr        error
	createErr      error
	email          string
	createdAccount PasswordAccount
	created        int
}

func (s *passwordSignInStoreStub) FindPasswordAccount(_ context.Context, email string) (PasswordAccount, error) {
	s.email = email
	return s.account, s.findErr
}

func (s *passwordSignInStoreStub) CreatePasswordSession(_ context.Context, account PasswordAccount, _ [32]byte, _ time.Time) (SessionAccount, error) {
	s.created++
	s.createdAccount = account
	return s.profile, s.createErr
}

func signInTestHash(password string) string {
	salt := []byte("sign-in-test-salt")
	encoding := base64.RawStdEncoding
	key := argon2.IDKey([]byte(password), salt, 2, 19456, 1, 32)
	return "$argon2id$v=19$m=19456,t=2,p=1$" + encoding.EncodeToString(salt) + "$" + encoding.EncodeToString(key)
}
