package accounts

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestRegistrationStartCreatesPendingMemberAndDeliversAfterCommit(t *testing.T) {
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	store := &registrationMemoryStore{}
	delivery := &registrationMemoryDelivery{store: store}
	service := registrationService(store, delivery)

	result, err := service.Start(context.Background(), validRegistrationInput(), now)
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != "verificationRequired" || result.Delivery != "queued" || result.RegistrationRef == "" {
		t.Fatalf("registration result = %#v", result)
	}
	if !result.ExpiresAt.Equal(now.Add(10*time.Minute)) || !result.ResendAvailableAt.Equal(now.Add(time.Minute)) {
		t.Fatalf("challenge deadlines = (%s, %s)", result.ExpiresAt, result.ResendAvailableAt)
	}
	if store.account.ID == "" || store.account.Role != "member" || store.account.Status != "pending_activation" || store.password != "" {
		t.Fatalf("persisted account = %#v, password = %q", store.account, store.password)
	}
	if len(store.challenges) != 1 || len(delivery.codes) != 1 || delivery.inTransaction {
		t.Fatalf("challenge count = %d, delivered codes = %d, delivery in transaction = %v", len(store.challenges), len(delivery.codes), delivery.inTransaction)
	}
	challenge := store.challenges[0]
	if challenge.Email != "member@example.test" || !service.Codes.Verify(challenge.Digest, challenge.ID, challenge.AccountID, challenge.Email, delivery.codes[0]) {
		t.Fatal("persisted challenge is not bound to the delivered code and canonical recipient")
	}
	if err := service.References.Verify(result.RegistrationRef, store.account.ID, now, now); err != nil {
		t.Fatalf("verify issued registration reference: %v", err)
	}
}

func TestRegistrationStartRejectsExistingOwnersWithoutChanges(t *testing.T) {
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, status := range []string{"active", "suspended", "pending_activation"} {
		t.Run(status, func(t *testing.T) {
			started := now.Add(-time.Hour)
			store := &registrationMemoryStore{account: RegistrationAccount{ID: "existing", Role: "member", Status: status, StartedAt: &started}, exists: true, password: "established-verifier"}
			delivery := &registrationMemoryDelivery{store: store}
			result, err := registrationService(store, delivery).Start(context.Background(), validRegistrationInput(), now)
			if !errors.Is(err, ErrRegistrationUnavailable) || result != (RegistrationResult{}) {
				t.Fatalf("Start() = (%#v, %v), want generic unavailable", result, err)
			}
			if store.account.ID != "existing" || store.password != "established-verifier" || len(store.challenges) != 0 || len(delivery.codes) != 0 || store.mutations != 0 {
				t.Fatalf("existing registration changed: %#v, password %q, challenges %d, sends %d, mutations %d", store.account, store.password, len(store.challenges), len(delivery.codes), store.mutations)
			}
		})
	}
}

func TestRegistrationStartRestartsAtExclusiveDeadlineAndInvalidatesPriorGeneration(t *testing.T) {
	now := time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC)
	started := now.Add(-RegistrationLifetime)
	store := &registrationMemoryStore{account: RegistrationAccount{ID: "pending", Role: "member", Status: "pending_activation", StartedAt: &started}, exists: true}
	oldID := "old-challenge"
	store.challenges = []memoryActivationChallenge{{ActivationChallenge: ActivationChallenge{ID: oldID, AccountID: "pending", Email: "member@example.test", CreatedAt: started, ExpiresAt: started.Add(10 * time.Minute)}}}
	service := registrationService(store, &registrationMemoryDelivery{store: store})
	oldReference, err := service.References.Issue("pending", started)
	if err != nil {
		t.Fatal(err)
	}

	result, err := service.Start(context.Background(), validRegistrationInput(), now)
	if err != nil {
		t.Fatal(err)
	}
	if !store.account.StartedAt.Equal(now) || store.account.DisplayName != "Member" || store.account.Status != "pending_activation" {
		t.Fatalf("restarted account = %#v", store.account)
	}
	if !store.releasedIdentity || len(store.challenges) != 2 || store.challenges[0].RevokedAt == nil || store.challenges[1].ID == oldID {
		t.Fatalf("old registration proof was not invalidated: released=%v challenges=%#v", store.releasedIdentity, store.challenges)
	}
	if err := service.References.Verify(oldReference, "pending", now, now); !errors.Is(err, ErrInvalidRegistrationCredential) {
		t.Fatalf("old registration reference remains valid: %v", err)
	}
	if err := service.References.Verify(result.RegistrationRef, "pending", now, now); err != nil {
		t.Fatalf("new registration reference is invalid: %v", err)
	}
}

func TestRegistrationStartPreservesRecentChallengesWhenRestarting(t *testing.T) {
	now := time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC)
	started := now.Add(-RegistrationLifetime)
	recent := now.Add(-20 * time.Minute)
	store := &registrationMemoryStore{account: RegistrationAccount{ID: "pending", Role: "member", Status: "pending_activation", StartedAt: &started}, exists: true}
	store.challenges = []memoryActivationChallenge{{ActivationChallenge: ActivationChallenge{ID: "recent", AccountID: "pending", Email: "member@example.test", CreatedAt: recent, ExpiresAt: recent.Add(10 * time.Minute)}}}
	if _, err := registrationService(store, &registrationMemoryDelivery{store: store}).Start(context.Background(), validRegistrationInput(), now); err != nil {
		t.Fatal(err)
	}
	if len(store.challenges) != 2 || store.challenges[0].ID != "recent" || store.challenges[0].RevokedAt == nil {
		t.Fatalf("restart discarded recent issuance history: %#v", store.challenges)
	}
}

func TestRegistrationStartUsesSameGenericConflictBeforeExpiredDeadline(t *testing.T) {
	now := time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC)
	started := now.Add(-RegistrationLifetime).Add(time.Nanosecond)
	store := &registrationMemoryStore{account: RegistrationAccount{ID: "pending", Role: "member", Status: "pending_activation", StartedAt: &started}, exists: true}
	result, err := registrationService(store, &registrationMemoryDelivery{store: store}).Start(context.Background(), validRegistrationInput(), now)
	if !errors.Is(err, ErrRegistrationUnavailable) || result != (RegistrationResult{}) {
		t.Fatalf("Start() = (%#v, %v), want generic conflict until exclusive deadline", result, err)
	}
}

func TestRegistrationRestartHonorsRecentIssuanceCooldownAndWindow(t *testing.T) {
	now := time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC)
	started := now.Add(-RegistrationLifetime)
	for _, test := range []struct {
		name      string
		history   ActivationIssuanceHistory
		wantRetry time.Duration
	}{
		{
			name:      "cooldown has not elapsed",
			history:   issuanceHistory(1, now.Add(-59*time.Second), now.Add(-59*time.Second)),
			wantRetry: time.Second,
		},
		{
			name:      "four issues remain in rolling window",
			history:   issuanceHistory(4, now.Add(-10*time.Minute), now.Add(-2*time.Minute)),
			wantRetry: 20 * time.Minute,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &registrationMemoryStore{
				account: RegistrationAccount{ID: "pending", Role: "member", Status: "pending_activation", StartedAt: &started},
				exists:  true, history: test.history,
			}
			delivery := &registrationMemoryDelivery{store: store}
			result, err := registrationService(store, delivery).Start(context.Background(), validRegistrationInput(), now)
			var limited *RegistrationRateLimitError
			if !errors.Is(err, ErrRegistrationRateLimited) || !errors.As(err, &limited) || result != (RegistrationResult{}) {
				t.Fatalf("Start() = (%#v, %v), want rate limited", result, err)
			}
			if limited.RetryAfter != test.wantRetry {
				t.Errorf("retry after = %s, want %s", limited.RetryAfter, test.wantRetry)
			}
			if store.mutations != 0 || len(store.challenges) != 0 || len(delivery.codes) != 0 {
				t.Fatalf("rate limited restart changed state: mutations=%d challenges=%d sends=%d", store.mutations, len(store.challenges), len(delivery.codes))
			}
		})
	}
}

func TestRegistrationRestartAllowsIssuanceAtExactCooldownBoundary(t *testing.T) {
	now := time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC)
	started := now.Add(-RegistrationLifetime)
	store := &registrationMemoryStore{
		account: RegistrationAccount{ID: "pending", Role: "member", Status: "pending_activation", StartedAt: &started},
		exists:  true,
		history: issuanceHistory(1, now.Add(-time.Minute), now.Add(-time.Minute)),
	}
	if _, err := registrationService(store, &registrationMemoryDelivery{store: store}).Start(context.Background(), validRegistrationInput(), now); err != nil {
		t.Fatalf("restart at exact cooldown boundary: %v", err)
	}
}

func TestRegistrationStartAcknowledgesDeliveryFailureWithoutRollingBack(t *testing.T) {
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	store := &registrationMemoryStore{}
	delivery := &registrationMemoryDelivery{store: store, err: errors.New("provider details must not escape")}
	result, err := registrationService(store, delivery).Start(context.Background(), validRegistrationInput(), now)
	if err != nil || result.Delivery != "unavailable" || result.RegistrationRef == "" {
		t.Fatalf("Start() = (%#v, %v), want accepted unavailable-delivery acknowledgement", result, err)
	}
	if store.account.ID == "" || len(store.challenges) != 1 {
		t.Fatal("delivery failure rolled back committed pending registration")
	}
	if strings.Contains(fmt.Sprint(result), "provider details") {
		t.Fatalf("result disclosed provider details: %#v", result)
	}
}

func TestRegistrationStartDoesNotDispatchOrPersistWhenTransactionFails(t *testing.T) {
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	store := &registrationMemoryStore{err: errors.New("transaction failed")}
	delivery := &registrationMemoryDelivery{store: store}
	result, err := registrationService(store, delivery).Start(context.Background(), validRegistrationInput(), now)
	if err == nil || result != (RegistrationResult{}) || len(delivery.codes) != 0 || len(store.challenges) != 0 {
		t.Fatalf("Start() = (%#v, %v), delivered=%d challenges=%d", result, err, len(delivery.codes), len(store.challenges))
	}
}

func TestRegistrationStartRejectsInvalidFieldsBeforePersistence(t *testing.T) {
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	store := &registrationMemoryStore{}
	delivery := &registrationMemoryDelivery{store: store}
	input := RegistrationInput{DisplayName: "  ", Email: "not-an-email", Password: "weak"}
	if _, err := registrationService(store, delivery).Start(context.Background(), input, now); err == nil {
		t.Fatal("Start() accepted invalid registration input")
	}
	if store.calls != 0 || len(delivery.codes) != 0 {
		t.Fatalf("invalid input reached persistence/delivery: calls=%d sends=%d", store.calls, len(delivery.codes))
	}
}

func registrationService(store RegistrationStore, delivery RegistrationDelivery) RegistrationStart {
	return RegistrationStart{
		Store:      store,
		References: NewRegistrationReferences([]byte(strings.Repeat("r", 32))),
		Codes:      NewActivationCodes([]byte(strings.Repeat("c", 32))),
		Delivery:   delivery,
	}
}

func validRegistrationInput() RegistrationInput {
	return RegistrationInput{DisplayName: " Member ", Email: "Member@Example.Test", Password: "Example1!"}
}

func issuanceHistory(count int, earliest, latest time.Time) ActivationIssuanceHistory {
	return ActivationIssuanceHistory{Count: count, EarliestAt: &earliest, LatestAt: &latest}
}

type registrationMemoryStore struct {
	account          RegistrationAccount
	exists           bool
	password         string
	challenges       []memoryActivationChallenge
	releasedIdentity bool
	mutations        int
	calls            int
	err              error
	transactionOpen  bool
	history          ActivationIssuanceHistory
}

type memoryActivationChallenge struct {
	ActivationChallenge
	RevokedAt *time.Time
}

func (s *registrationMemoryStore) WithRegistrationTransaction(ctx context.Context, fn func(RegistrationTransaction) error) error {
	s.calls++
	if s.err != nil {
		return s.err
	}
	snapshot := *s
	snapshot.challenges = append([]memoryActivationChallenge(nil), s.challenges...)
	s.transactionOpen = true
	defer func() { s.transactionOpen = false }()
	if err := fn((*registrationMemoryTransaction)(s)); err != nil {
		*s = snapshot
		return err
	}
	return nil
}

type registrationMemoryTransaction registrationMemoryStore

func (s *registrationMemoryTransaction) FindRegistrationAccount(_ context.Context, email string) (RegistrationAccount, error) {
	if s.exists && email == "member@example.test" {
		return s.account, nil
	}
	return RegistrationAccount{}, ErrRegistrationAccountNotFound
}

func (s *registrationMemoryTransaction) ActivationIssuanceHistory(context.Context, string, time.Time) (ActivationIssuanceHistory, error) {
	return s.history, nil
}

func (s *registrationMemoryTransaction) CreatePendingMember(_ context.Context, account RegistrationAccount, displayName string, startedAt time.Time) (time.Time, error) {
	s.exists, s.account, s.password = true, account, ""
	s.account.DisplayName = displayName
	s.account.StartedAt = &startedAt
	s.mutations++
	return startedAt, nil
}

func (s *registrationMemoryTransaction) RestartPendingMember(_ context.Context, id, displayName string, at time.Time) (time.Time, error) {
	s.account.ID, s.account.DisplayName, s.account.StartedAt = id, displayName, &at
	s.mutations++
	return at, nil
}

func (s *registrationMemoryTransaction) RevokeOpenActivationChallenges(_ context.Context, _ string, at time.Time) error {
	for i := range s.challenges {
		if s.challenges[i].RevokedAt == nil {
			revoked := at
			s.challenges[i].RevokedAt = &revoked
		}
	}
	s.mutations++
	return nil
}

func (s *registrationMemoryTransaction) ReleaseProvisionalGoogleIdentity(context.Context, string) error {
	s.releasedIdentity = true
	return nil
}

func (s *registrationMemoryTransaction) InsertActivationChallenge(_ context.Context, challenge ActivationChallenge) error {
	s.challenges = append(s.challenges, memoryActivationChallenge{ActivationChallenge: challenge})
	return nil
}

type registrationMemoryDelivery struct {
	store         *registrationMemoryStore
	codes         []string
	err           error
	inTransaction bool
}

func (d *registrationMemoryDelivery) SendActivation(_ context.Context, _ string, code string) error {
	d.inTransaction = d.store.transactionOpen
	d.codes = append(d.codes, code)
	return d.err
}
