package accounts

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRegistrationCodeResendPropagatesStoreFailure(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 1, 0, 0, time.UTC)
	startedAt := now.Add(-time.Minute)
	references := NewRegistrationReferences([]byte("0123456789abcdef0123456789abcdef"))
	reference, err := references.Issue("account-id", startedAt)
	if err != nil {
		t.Fatalf("issue registration reference: %v", err)
	}
	storeErr := errors.New("database unavailable")
	delivery := &registrationResendDeliveryStub{}
	service := RegistrationCodeResend{
		Store:      registrationResendStoreStub{transaction: registrationResendTransactionStub{lockErr: storeErr}},
		References: references,
		Codes:      NewActivationCodes([]byte("abcdef0123456789abcdef0123456789")),
		Delivery:   delivery,
	}

	_, err = service.Resend(context.Background(), reference, now)
	if !errors.Is(err, storeErr) {
		t.Fatalf("resend error = %v, want underlying store failure", err)
	}
	if delivery.calls != 0 {
		t.Fatalf("delivery called %d times after transaction failure", delivery.calls)
	}
}

type registrationResendStoreStub struct {
	transaction RegistrationResendTransaction
}

func (s registrationResendStoreStub) WithRegistrationResendTransaction(_ context.Context, run func(RegistrationResendTransaction) error) error {
	return run(s.transaction)
}

type registrationResendTransactionStub struct {
	lockErr error
}

func (tx registrationResendTransactionStub) LockPendingRegistration(context.Context, string) (RegistrationAccount, error) {
	return RegistrationAccount{}, tx.lockErr
}

func (registrationResendTransactionStub) ActivationIssuanceHistory(context.Context, string, time.Time) (ActivationIssuanceHistory, error) {
	return ActivationIssuanceHistory{}, nil
}

func (registrationResendTransactionStub) ReplaceActivationChallenge(context.Context, string, ActivationChallenge) error {
	return nil
}

type registrationResendDeliveryStub struct {
	calls int
}

func (d *registrationResendDeliveryStub) SendActivation(context.Context, string, string) error {
	d.calls++
	return nil
}
