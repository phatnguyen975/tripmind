package accounts

import (
	"context"
	"errors"
	"time"
)

var (
	ErrInvalidGoogleContactEmail  = errors.New("invalid google contact email")
	ErrGoogleRegistrationRejected = errors.New("google registration rejected")
)

// GoogleRegistrationTransaction is the persistence surface for contact-email
// fallback and its Google-bound verification.
type GoogleRegistrationTransaction interface {
	LockGoogleIdentity(context.Context, string) error
	FindGoogleIdentity(context.Context, string) (GoogleIdentity, error)
	BindGoogleIdentity(context.Context, string, string, time.Time) (bool, error)
	DeleteGoogleIdentityByAccount(context.Context, string) error

	LockGoogleRegistrationByEmail(context.Context, string) (RegistrationAccount, error)
	LockGoogleRegistration(context.Context, string) (RegistrationAccount, error)
	CreateGooglePendingMember(context.Context, RegistrationAccount, string, *string, time.Time) (time.Time, error)
	RestartGooglePendingMember(context.Context, string, string, *string, time.Time) (time.Time, error)

	ActivationIssuanceHistory(context.Context, string, time.Time) (ActivationIssuanceHistory, error)
	RevokeOpenActivationChallenges(context.Context, string, time.Time) error
	InsertActivationChallenge(context.Context, ActivationChallenge) error
	LockCurrentActivationChallenge(context.Context, string) (ActivationChallenge, error)
	RecentActivationFailures(context.Context, string, time.Time) (int, error)
	RecordActivationFailure(context.Context, string, time.Time) error
	ActivateGoogleMember(context.Context, string, string, time.Time, [32]byte, time.Time) (SessionAccount, error)
}

type GoogleRegistrationStore interface {
	WithGoogleRegistrationTransaction(context.Context, func(GoogleRegistrationTransaction) error) error
}

type GoogleContactEmailInput struct {
	Email             string
	ContinuationToken string
}

// GoogleContactEmailResult is the documented follow-up for a contact-email
// submission. ContinuationToken is the verification proof, or the linking
// proof when sign-in to an existing account is required.
type GoogleContactEmailResult struct {
	Outcome               string
	RegistrationRef       string
	Delivery              string
	ExpiresAt             time.Time
	ResendAvailableAt     time.Time
	ContinuationToken     string
	ContinuationExpiresAt time.Time
}

type GoogleContactEmail struct {
	Store         GoogleRegistrationStore
	References    RegistrationReferences
	Codes         ActivationCodes
	Delivery      ActivationDelivery
	Continuations GoogleContinuations
}

func (s GoogleContactEmail) Submit(ctx context.Context, input GoogleContactEmailInput, now time.Time) (GoogleContactEmailResult, error) {
	if s.Store == nil || s.Delivery == nil {
		return GoogleContactEmailResult{}, errors.New("google contact email is not configured")
	}
	email := CanonicalEmail(input.Email)
	if email == "" {
		return GoogleContactEmailResult{}, ErrInvalidGoogleContactEmail
	}
	continuation, err := s.Continuations.Parse(input.ContinuationToken, now)
	if err != nil || continuation.Purpose != GoogleContactContinuationPurpose {
		return GoogleContactEmailResult{}, ErrInvalidGoogleContinuation
	}
	now = now.UTC().Truncate(time.Microsecond)

	var result GoogleContactEmailResult
	var challenge ActivationChallenge
	var startedAt time.Time
	var code string
	err = s.Store.WithGoogleRegistrationTransaction(ctx, func(tx GoogleRegistrationTransaction) error {
		if err := tx.LockGoogleIdentity(ctx, continuation.Subject); err != nil {
			return err
		}
		existing, err := tx.LockGoogleRegistrationByEmail(ctx, email)
		switch {
		case err == nil:
			return s.existingAccount(ctx, tx, existing, continuation, now, &result, &challenge, &startedAt, &code)
		case !errors.Is(err, ErrRegistrationAccountNotFound):
			return err
		}
		return s.startPending(ctx, tx, email, continuation, now, &result, &challenge, &startedAt, &code)
	})
	if err != nil {
		return GoogleContactEmailResult{}, err
	}
	if result.Outcome == GoogleOutcomeExistingSignIn {
		return result, nil
	}

	reference, err := s.References.Issue(challenge.AccountID, startedAt)
	if err != nil {
		return GoogleContactEmailResult{}, err
	}
	proof, err := s.Continuations.Issue(GoogleVerificationContinuationPurpose, continuation.Subject, challenge.AccountID, &startedAt, challenge.ExpiresAt)
	if err != nil {
		return GoogleContactEmailResult{}, err
	}
	result.RegistrationRef = reference
	result.ContinuationToken = proof
	result.ContinuationExpiresAt = challenge.ExpiresAt
	result.ExpiresAt = challenge.ExpiresAt
	result.ResendAvailableAt = challenge.CreatedAt.Add(ActivationResendCooldown)
	if result.Delivery == "" {
		result.Delivery = "queued"
		if s.Delivery.SendActivation(ctx, challenge.Email, code) != nil {
			result.Delivery = "unavailable"
		}
	}
	return result, nil
}

func (s GoogleContactEmail) existingAccount(ctx context.Context, tx GoogleRegistrationTransaction, existing RegistrationAccount, continuation GoogleContinuation, now time.Time, result *GoogleContactEmailResult, challenge *ActivationChallenge, startedAt *time.Time, code *string) error {
	live := existing.Role == RoleMember && existing.Status == StatusPendingActivation && existing.StartedAt != nil
	if existing.Role == RoleMember && existing.Status == StatusActive {
		token, err := s.Continuations.Issue(GoogleLinkContinuationPurpose, continuation.Subject, existing.ID, nil, now.Add(GoogleContinuationLifetime))
		if err != nil {
			return err
		}
		*result = GoogleContactEmailResult{
			Outcome: GoogleOutcomeExistingSignIn, ContinuationToken: token,
			ContinuationExpiresAt: now.Add(GoogleContinuationLifetime),
		}
		return nil
	}
	if !live {
		return ErrGoogleAccessDenied
	}
	if now.Before(existing.StartedAt.Add(RegistrationLifetime)) {
		return s.resumePending(ctx, tx, existing, continuation, now, result, challenge, startedAt, code)
	}
	return s.restartPending(ctx, tx, existing, continuation, now, result, challenge, startedAt, code)
}

func (s GoogleContactEmail) resumePending(ctx context.Context, tx GoogleRegistrationTransaction, existing RegistrationAccount, continuation GoogleContinuation, now time.Time, result *GoogleContactEmailResult, challenge *ActivationChallenge, startedAt *time.Time, code *string) error {
	identity, err := tx.FindGoogleIdentity(ctx, continuation.Subject)
	if err != nil || identity.AccountID != existing.ID {
		return ErrGoogleAccessDenied
	}
	current, err := tx.LockCurrentActivationChallenge(ctx, existing.ID)
	if err == nil && current.Email == existing.Email && current.ConsumedAt == nil && current.RevokedAt == nil &&
		!current.CreatedAt.Before(existing.StartedAt.UTC()) && !now.Before(current.CreatedAt) && now.Before(current.ExpiresAt) {
		*challenge, *startedAt = current, existing.StartedAt.UTC()
		*result = GoogleContactEmailResult{Outcome: GoogleOutcomeVerificationRequired, Delivery: "queued"}
		return nil
	}
	if err != nil && !errors.Is(err, ErrActivationChallengeUnavailable) {
		return err
	}
	return s.replaceChallenge(ctx, tx, existing, now, result, challenge, startedAt, code)
}

func (s GoogleContactEmail) restartPending(ctx context.Context, tx GoogleRegistrationTransaction, existing RegistrationAccount, continuation GoogleContinuation, now time.Time, result *GoogleContactEmailResult, challenge *ActivationChallenge, startedAt *time.Time, code *string) error {
	if err := tx.DeleteGoogleIdentityByAccount(ctx, existing.ID); err != nil {
		return err
	}
	bound, err := tx.BindGoogleIdentity(ctx, continuation.Subject, existing.ID, now)
	if err != nil {
		return err
	}
	if !bound {
		return ErrGoogleAccessDenied
	}
	name, avatar := googlePendingProfile(continuation, existing.Email)
	stored, err := tx.RestartGooglePendingMember(ctx, existing.ID, name, avatar, now)
	if err != nil {
		return err
	}
	if err := tx.RevokeOpenActivationChallenges(ctx, existing.ID, now); err != nil {
		return err
	}
	return s.issueChallenge(ctx, tx, existing.ID, existing.Email, stored.UTC(), now, result, challenge, startedAt, code)
}

func (s GoogleContactEmail) replaceChallenge(ctx context.Context, tx GoogleRegistrationTransaction, existing RegistrationAccount, now time.Time, result *GoogleContactEmailResult, challenge *ActivationChallenge, startedAt *time.Time, code *string) error {
	history, err := tx.ActivationIssuanceHistory(ctx, existing.ID, now.Add(-30*time.Minute))
	if err != nil {
		return err
	}
	if retry := registrationIssuanceRetry(history, now); retry > 0 {
		return &RegistrationRateLimitError{RetryAfter: retry}
	}
	if err := tx.RevokeOpenActivationChallenges(ctx, existing.ID, now); err != nil {
		return err
	}
	return s.issueChallenge(ctx, tx, existing.ID, existing.Email, existing.StartedAt.UTC(), now, result, challenge, startedAt, code)
}

func (s GoogleContactEmail) startPending(ctx context.Context, tx GoogleRegistrationTransaction, email string, continuation GoogleContinuation, now time.Time, result *GoogleContactEmailResult, challenge *ActivationChallenge, startedAt *time.Time, code *string) error {
	memberID, err := newRegistrationID()
	if err != nil {
		return errors.New("cannot create member identity")
	}
	name, avatar := googlePendingProfile(continuation, email)
	stored, err := tx.CreateGooglePendingMember(ctx, RegistrationAccount{ID: memberID, Email: email}, name, avatar, now)
	if err != nil {
		return err
	}
	bound, err := tx.BindGoogleIdentity(ctx, continuation.Subject, memberID, now)
	if err != nil {
		return err
	}
	if !bound {
		return ErrGoogleAccessDenied
	}
	return s.issueChallenge(ctx, tx, memberID, email, stored.UTC(), now, result, challenge, startedAt, code)
}

func (s GoogleContactEmail) issueChallenge(ctx context.Context, tx GoogleRegistrationTransaction, accountID, email string, startedAt, now time.Time, result *GoogleContactEmailResult, challenge *ActivationChallenge, storedStart *time.Time, codeOut *string) error {
	challengeID, err := newRegistrationID()
	if err != nil {
		return errors.New("cannot create activation challenge")
	}
	code, err := s.Codes.Generate()
	if err != nil {
		return errors.New("cannot create activation challenge")
	}
	digest, err := s.Codes.Digest(challengeID, accountID, email, code)
	if err != nil {
		return err
	}
	expires := now.Add(ActivationCodeLifetime)
	if deadline := startedAt.Add(RegistrationLifetime); deadline.Before(expires) {
		expires = deadline
	}
	*challenge = ActivationChallenge{
		ID: challengeID, AccountID: accountID, Email: email, Digest: digest,
		CreatedAt: now, ExpiresAt: expires,
	}
	*codeOut = code
	if err := tx.InsertActivationChallenge(ctx, *challenge); err != nil {
		return err
	}
	*storedStart = startedAt
	*result = GoogleContactEmailResult{Outcome: GoogleOutcomeVerificationRequired}
	return nil
}

func googlePendingProfile(continuation GoogleContinuation, email string) (string, *string) {
	name := googleDisplayName(GoogleProof{Name: continuation.Name}, email)
	return name, continuation.PictureURL
}
