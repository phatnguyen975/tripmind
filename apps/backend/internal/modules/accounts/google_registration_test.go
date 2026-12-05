package accounts

import (
	"context"
	"errors"
	"testing"
	"time"
)

type googleRegistrationStoreStub struct{ calls int }

func (s *googleRegistrationStoreStub) WithGoogleRegistrationTransaction(context.Context, func(GoogleRegistrationTransaction) error) error {
	s.calls++
	return errors.New("store must not be reached")
}

func googleRegistrationTestKeys() (RegistrationReferences, GoogleContinuations, ActivationCodes) {
	return NewRegistrationReferences([]byte("0123456789abcdef0123456789abcdef")),
		NewGoogleContinuations([]byte("abcdef0123456789abcdef0123456789")),
		NewActivationCodes([]byte("fedcba9876543210fedcba9876543210"))
}

func TestGoogleContactEmailRejectsInvalidInputBeforeStorage(t *testing.T) {
	now := time.Date(2031, 1, 2, 3, 4, 5, 0, time.UTC)
	references, continuations, codes := googleRegistrationTestKeys()
	contactProof, err := continuations.Issue(GoogleContactContinuationPurpose, "subject", "", nil, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	linkProof, err := continuations.Issue(GoogleLinkContinuationPurpose, "subject", "account", nil, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		input GoogleContactEmailInput
		want  error
		store *googleRegistrationStoreStub
	}{
		{"invalid email", GoogleContactEmailInput{Email: "not-an-address", ContinuationToken: contactProof}, ErrInvalidGoogleContactEmail, &googleRegistrationStoreStub{}},
		{"empty email", GoogleContactEmailInput{Email: "", ContinuationToken: contactProof}, ErrInvalidGoogleContactEmail, &googleRegistrationStoreStub{}},
		{"wrong purpose", GoogleContactEmailInput{Email: "member@example.test", ContinuationToken: linkProof}, ErrInvalidGoogleContinuation, &googleRegistrationStoreStub{}},
		{"tampered proof", GoogleContactEmailInput{Email: "member@example.test", ContinuationToken: contactProof + "x"}, ErrInvalidGoogleContinuation, &googleRegistrationStoreStub{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := GoogleContactEmail{Store: tc.store, References: references, Codes: codes, Continuations: continuations, Delivery: &googleRegistrationDeliveryStub{}}
			if _, err := service.Submit(context.Background(), tc.input, now); !errors.Is(err, tc.want) {
				t.Fatalf("submit error = %v, want %v", err, tc.want)
			}
			if tc.store.calls != 0 {
				t.Fatal("invalid input reached the transaction")
			}
		})
	}
}

func TestGoogleContactEmailRequiresConfiguration(t *testing.T) {
	now := time.Now()
	for _, service := range []GoogleContactEmail{{}, {Store: &googleRegistrationStoreStub{}}} {
		if _, err := service.Submit(context.Background(), GoogleContactEmailInput{Email: "member@example.test", ContinuationToken: "proof"}, now); err == nil {
			t.Fatal("unconfigured contact email accepted a request")
		}
	}
}

func TestGoogleRegistrationVerificationRejectsMismatchedProofBeforeStorage(t *testing.T) {
	now := time.Date(2031, 1, 2, 3, 4, 5, 0, time.UTC)
	references, continuations, codes := googleRegistrationTestKeys()
	started := now.Add(-time.Minute)
	ref, err := references.Issue("account-id", started)
	if err != nil {
		t.Fatal(err)
	}
	valid, err := continuations.Issue(GoogleVerificationContinuationPurpose, "subject", "account-id", &started, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	otherIdentity, err := continuations.Issue(GoogleVerificationContinuationPurpose, "other", "other-account", &started, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	contactProof, err := continuations.Issue(GoogleContactContinuationPurpose, "subject", "", nil, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	later := started.Add(time.Second)
	otherGeneration, err := continuations.Issue(GoogleVerificationContinuationPurpose, "subject", "account-id", &later, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		input GoogleRegistrationVerificationInput
	}{
		{"wrong purpose", GoogleRegistrationVerificationInput{RegistrationRef: ref, Code: "012345", ContinuationToken: contactProof}},
		{"different account", GoogleRegistrationVerificationInput{RegistrationRef: ref, Code: "012345", ContinuationToken: otherIdentity}},
		{"different generation", GoogleRegistrationVerificationInput{RegistrationRef: ref, Code: "012345", ContinuationToken: otherGeneration}},
		{"invalid reference", GoogleRegistrationVerificationInput{RegistrationRef: "bad", Code: "012345", ContinuationToken: valid}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &googleRegistrationStoreStub{}
			service := GoogleRegistrationVerification{Store: store, References: references, Codes: codes, Continuations: continuations, Tokens: NewAccessTokens(testContinuationKey())}
			if _, err := service.Verify(context.Background(), tc.input, now); !errors.Is(err, ErrRegistrationVerificationRejected) {
				t.Fatalf("verify error = %v", err)
			}
			if store.calls != 0 {
				t.Fatal("invalid proof reached the transaction")
			}
		})
	}
}

func TestGooglePendingProfileFallsBackToAddressLocalPart(t *testing.T) {
	picture := "https://lh3.googleusercontent.com/avatar"
	name, avatar := googlePendingProfile(GoogleContinuation{Name: "  "}, "linh.nguyen@example.test")
	if name != "linh.nguyen" || avatar != nil {
		t.Fatalf("fallback profile = %q, %v", name, avatar)
	}
	name, avatar = googlePendingProfile(GoogleContinuation{Name: "Linh", PictureURL: &picture}, "linh@example.test")
	if name != "Linh" || avatar == nil || *avatar != picture {
		t.Fatalf("verified profile = %q, %v", name, avatar)
	}
}

type googleRegistrationDeliveryStub struct{}

func (googleRegistrationDeliveryStub) SendActivation(context.Context, string, string) error {
	return nil
}
