package accounts

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestPasswordRecoveryRequestIssuesOpaqueExpiringLinkForEligibleAccount(t *testing.T) {
	for _, role := range []string{RoleMember, RoleBusiness} {
		t.Run(role, func(t *testing.T) { testPasswordRecoveryRequestIssuesOpaqueLink(t, role) })
	}
}

func testPasswordRecoveryRequestIssuesOpaqueLink(t *testing.T, role string) {
	t.Helper()
	now := time.Date(2030, 1, 2, 3, 4, 5, 123456789, time.UTC)
	store := &passwordRecoveryRequestStoreStub{account: PasswordRecoveryAccount{
		ID: "account-id", Email: "user@example.test", Role: role, Status: StatusActive, HasPassword: true,
	}}
	delivery := &passwordRecoveryDeliveryStub{}
	service := PasswordRecoveryRequest{Store: store, Delivery: delivery, WebOrigin: "https://tripmind.example"}

	result, err := service.Request(context.Background(), "User@Example.Test", now)
	if err != nil || result.DeliveryFailed {
		t.Fatalf("Request() = (%#v, %v)", result, err)
	}
	if len(store.challenges) != 1 || delivery.calls != 1 || delivery.email != "user@example.test" {
		t.Fatalf("issued=%d deliveries=%d email=%q", len(store.challenges), delivery.calls, delivery.email)
	}
	challenge := store.challenges[0]
	if challenge.AccountID != "account-id" || !challenge.CreatedAt.Equal(now.UTC().Truncate(time.Microsecond)) || !challenge.ExpiresAt.Equal(challenge.CreatedAt.Add(PasswordRecoveryLifetime)) {
		t.Fatalf("challenge = %#v", challenge)
	}
	parsed, err := url.Parse(delivery.link)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "tripmind.example" || parsed.Path != "/reset-password" {
		t.Fatalf("recovery URL = %q, parse error = %v", delivery.link, err)
	}
	token := parsed.Query().Get("token")
	if token == "" || parsed.RawQuery == "" || challenge.TokenDigest != sha256.Sum256([]byte(token)) {
		t.Fatalf("token/digest mismatch: token present=%t digest=%x", token != "", challenge.TokenDigest)
	}
	if strings.Contains(delivery.link, "account-id") || strings.Contains(delivery.link, "user@example.test") {
		t.Fatalf("link exposed account data: %q", delivery.link)
	}
}

func TestPasswordRecoveryRequestAcknowledgesIneligibleAddressesWithoutDelivery(t *testing.T) {
	tests := []struct {
		name    string
		account *PasswordRecoveryAccount
	}{
		{name: "unknown"},
		{name: "google-only", account: &PasswordRecoveryAccount{ID: "id", Role: RoleMember, Status: StatusActive}},
		{name: "pending", account: &PasswordRecoveryAccount{ID: "id", Role: RoleMember, Status: StatusPendingActivation, HasPassword: true}},
		{name: "suspended", account: &PasswordRecoveryAccount{ID: "id", Role: RoleMember, Status: StatusSuspended, HasPassword: true}},
		{name: "pending business", account: &PasswordRecoveryAccount{ID: "id", Role: RoleBusiness, Status: StatusPendingActivation}},
		{name: "suspended business", account: &PasswordRecoveryAccount{ID: "id", Role: RoleBusiness, Status: StatusSuspended, HasPassword: true}},
		{name: "administrator", account: &PasswordRecoveryAccount{ID: "id", Role: RoleAdmin, Status: StatusActive, HasPassword: true}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var account PasswordRecoveryAccount
			if test.account != nil {
				account = *test.account
			}
			store := &passwordRecoveryRequestStoreStub{account: account, missing: test.account == nil}
			delivery := &passwordRecoveryDeliveryStub{}
			result, err := (PasswordRecoveryRequest{Store: store, Delivery: delivery, WebOrigin: "https://tripmind.example"}).Request(context.Background(), "member@example.test", time.Now())
			if err != nil || result != (PasswordRecoveryRequestResult{}) {
				t.Fatalf("Request() = (%#v, %v)", result, err)
			}
			if delivery.calls != 0 || len(store.challenges) != 0 {
				t.Fatalf("ineligible request sent mail or issued a challenge: calls=%d challenges=%d", delivery.calls, len(store.challenges))
			}
		})
	}
}

func TestPasswordRecoveryRequestKeepsAcknowledgementOnDeliveryFailureAndAllowsRetry(t *testing.T) {
	now := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	store := &passwordRecoveryRequestStoreStub{account: PasswordRecoveryAccount{ID: "id", Email: "member@example.test", Role: RoleMember, Status: StatusActive, HasPassword: true}}
	delivery := &passwordRecoveryDeliveryStub{err: errors.New("provider rejected message")}
	service := PasswordRecoveryRequest{Store: store, Delivery: delivery, WebOrigin: "https://tripmind.example"}

	first, err := service.Request(context.Background(), "member@example.test", now)
	if err != nil || !first.DeliveryFailed || len(store.challenges) != 1 {
		t.Fatalf("failed delivery result=(%#v,%v), challenges=%d", first, err, len(store.challenges))
	}
	firstDigest := store.challenges[0].TokenDigest
	delivery.err = nil
	second, err := service.Request(context.Background(), "member@example.test", now.Add(time.Minute))
	if err != nil || second.DeliveryFailed || len(store.challenges) != 2 || delivery.calls != 2 {
		t.Fatalf("retry result=(%#v,%v), challenges=%d deliveries=%d", second, err, len(store.challenges), delivery.calls)
	}
	if store.challenges[0].RevokedAt == nil || store.challenges[1].RevokedAt != nil || store.challenges[1].TokenDigest == firstDigest {
		t.Fatalf("retry did not replace the unavailable link: %#v", store.challenges)
	}
}

func TestPasswordRecoveryRequestDoesNotSendMailWhenPersistenceFails(t *testing.T) {
	store := &passwordRecoveryRequestStoreStub{account: PasswordRecoveryAccount{ID: "id", Email: "member@example.test", Role: RoleMember, Status: StatusActive, HasPassword: true}, err: errors.New("database unavailable")}
	delivery := &passwordRecoveryDeliveryStub{}
	_, err := (PasswordRecoveryRequest{Store: store, Delivery: delivery, WebOrigin: "https://tripmind.example"}).Request(context.Background(), "member@example.test", time.Now())
	if err == nil || delivery.calls != 0 {
		t.Fatalf("persistence failure err=%v deliveries=%d", err, delivery.calls)
	}
}

type passwordRecoveryRequestStoreStub struct {
	account    PasswordRecoveryAccount
	missing    bool
	err        error
	challenges []PasswordRecoveryChallenge
}

func (s *passwordRecoveryRequestStoreStub) WithPasswordRecoveryRequestTransaction(_ context.Context, run func(PasswordRecoveryRequestTransaction) error) error {
	if s.err != nil {
		return s.err
	}
	return run(passwordRecoveryRequestTransactionStub{store: s})
}

type passwordRecoveryRequestTransactionStub struct {
	store *passwordRecoveryRequestStoreStub
}

func (tx passwordRecoveryRequestTransactionStub) FindPasswordRecoveryAccount(context.Context, string) (PasswordRecoveryAccount, error) {
	if tx.store.missing {
		return PasswordRecoveryAccount{}, ErrPasswordRecoveryAccountNotFound
	}
	return tx.store.account, nil
}

func (tx passwordRecoveryRequestTransactionStub) ReplacePasswordRecoveryChallenge(_ context.Context, challenge PasswordRecoveryChallenge) error {
	for index := range tx.store.challenges {
		if tx.store.challenges[index].AccountID == challenge.AccountID && tx.store.challenges[index].ConsumedAt == nil {
			revokedAt := challenge.CreatedAt
			tx.store.challenges[index].RevokedAt = &revokedAt
		}
	}
	tx.store.challenges = append(tx.store.challenges, challenge)
	return nil
}

type passwordRecoveryDeliveryStub struct {
	calls int
	email string
	link  string
	err   error
}

func (d *passwordRecoveryDeliveryStub) SendPasswordRecovery(_ context.Context, email, link string) error {
	d.calls++
	d.email, d.link = email, link
	return d.err
}
