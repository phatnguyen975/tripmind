package accounts

import (
	"context"
	"errors"
	"strings"
	"time"
)

const (
	GoogleOutcomeSignedIn             = "signedIn"
	GoogleOutcomeExistingSignIn       = "existingSignInRequired"
	GoogleOutcomeContactEmail         = "contactEmailRequired"
	GoogleOutcomeVerificationRequired = "verificationRequired"
)

var (
	ErrGoogleSignInRejected = errors.New("google sign-in rejected")
	ErrGoogleAccessDenied   = errors.New("google sign-in access denied")
)

type GoogleSignInInput struct {
	AttemptRef string
	IDToken    string
}

type GoogleSignInResult struct {
	Outcome               string
	Session               *Session
	RegistrationRef       string
	Delivery              string
	ExpiresAt             time.Time
	ResendAvailableAt     time.Time
	ContinuationToken     string
	ContinuationExpiresAt time.Time
}

type GoogleContactEmailSubmitter interface {
	Submit(context.Context, GoogleContactEmailInput, time.Time) (GoogleContactEmailResult, error)
}

type GoogleSignIn struct {
	Store         GoogleStore
	Verifier      GoogleProofVerifier
	Continuations GoogleContinuations
	ContactEmail  GoogleContactEmailSubmitter
	Tokens        AccessTokens
}

// Exchange consumes a live popup attempt and signs in the verified Google
// identity. The attempt is only consumed after the proof verifies, and every
// account mutation happens inside the identity transaction.
func (s GoogleSignIn) Exchange(ctx context.Context, input GoogleSignInInput, now time.Time) (GoogleSignInResult, error) {
	if s.Store == nil || s.Verifier == nil {
		return GoogleSignInResult{}, errors.New("google sign-in is not configured")
	}
	if input.AttemptRef == "" || input.IDToken == "" {
		return GoogleSignInResult{}, ErrGoogleSignInRejected
	}
	now = now.UTC().Truncate(time.Microsecond)

	digest := GoogleSecretDigest(input.AttemptRef)
	attempt, ok, err := s.Store.FindGoogleAttempt(ctx, digest)
	if err != nil {
		return GoogleSignInResult{}, err
	}
	if !ok || attempt.ConsumedAt != nil || !now.Before(attempt.ExpiresAt) {
		return GoogleSignInResult{}, ErrGoogleSignInRejected
	}
	proof, err := s.Verifier.Verify(ctx, input.IDToken, attempt.NonceDigest, now)
	if err != nil || proof.Subject == "" || len(proof.Subject) > 256 || strings.TrimSpace(proof.Subject) != proof.Subject {
		return GoogleSignInResult{}, ErrGoogleSignInRejected
	}

	var (
		account          GoogleAccount
		refreshToken     string
		refreshExpiresAt time.Time
		signIn           bool
		continuation     GoogleContinuation
		hasContinuation  bool
		fallbackEmail    string
		operationErr     error
	)

	err = s.Store.WithGoogleTransaction(ctx, func(tx GoogleTransaction) error {
		if err := tx.LockGoogleIdentity(ctx, proof.Subject); err != nil {
			return err
		}
		consumed, err := tx.ConsumeGoogleAttempt(ctx, digest, attempt.NonceDigest, now)
		if err != nil {
			return err
		}
		if !consumed {
			return ErrGoogleSignInRejected
		}

		identity, err := tx.FindGoogleIdentity(ctx, proof.Subject)
		if err == nil {
			linked, err := tx.LockGoogleAccount(ctx, identity.AccountID)
			if err != nil {
				return err
			}
			if googlePending(linked) {
				continuation = GoogleContinuation{
					Purpose: GoogleContactContinuationPurpose, Subject: proof.Subject,
				}
				hasContinuation = true
				return nil
			}
			if !googleEligible(linked) {
				operationErr = ErrGoogleAccessDenied
				return nil
			}
			var refreshDigest [32]byte
			refreshToken, refreshDigest, err = newRefreshCredential()
			if err != nil {
				return err
			}
			refreshExpiresAt = now.Add(RefreshFamilyLifetime)
			if err := tx.CreateGoogleRefreshFamily(ctx, linked.ID, refreshDigest, refreshExpiresAt); err != nil {
				return err
			}
			account, signIn = linked, true
			return nil
		}
		if !errors.Is(err, ErrGoogleIdentityNotFound) {
			return err
		}

		email := ""
		if proof.EmailVerified {
			email = CanonicalEmail(proof.Email)
		}
		if email == "" {
			continuation = GoogleContinuation{
				Purpose: GoogleContactContinuationPurpose, Subject: proof.Subject,
			}
			hasContinuation = true
			return nil
		}
		if !proof.EmailAuthoritative {
			if s.ContactEmail == nil {
				return errors.New("google contact email is not configured")
			}
			fallbackEmail = email
			return nil
		}

		existing, err := tx.FindGoogleAccountByEmail(ctx, email)
		switch {
		case err == nil:
			if googlePending(existing) {
				continuation = GoogleContinuation{
					Purpose: GoogleContactContinuationPurpose, Subject: proof.Subject,
				}
				hasContinuation = true
				return nil
			}
			if !googleEligible(existing) {
				operationErr = ErrGoogleAccessDenied
				return nil
			}
			continuation = GoogleContinuation{
				Purpose: GoogleLinkContinuationPurpose, Subject: proof.Subject, AccountID: existing.ID,
			}
			hasContinuation = true
			return nil
		case !errors.Is(err, ErrGoogleAccountNotFound):
			return err
		}

		memberID, err := newRegistrationID()
		if err != nil {
			return errors.New("cannot create member identity")
		}
		created, err := tx.CreateGoogleMember(ctx, GoogleMember{
			ID: memberID, Email: email, DisplayName: googleDisplayName(proof, email),
			AvatarURL: proof.PictureURL, ActivatedAt: now,
		})
		if err != nil {
			return err
		}
		bound, err := tx.BindGoogleIdentity(ctx, proof.Subject, created.ID, now)
		if err != nil {
			return err
		}
		if !bound {
			return ErrGoogleAccessDenied
		}
		var refreshDigest [32]byte
		refreshToken, refreshDigest, err = newRefreshCredential()
		if err != nil {
			return err
		}
		refreshExpiresAt = now.Add(RefreshFamilyLifetime)
		if err := tx.CreateGoogleRefreshFamily(ctx, created.ID, refreshDigest, refreshExpiresAt); err != nil {
			return err
		}
		account, signIn = created, true
		return nil
	})
	if err != nil {
		return GoogleSignInResult{}, err
	}
	if operationErr != nil {
		return GoogleSignInResult{}, operationErr
	}
	if fallbackEmail != "" {
		expiresAt := now.Add(GoogleContinuationLifetime)
		contactProof, err := s.Continuations.IssueProfile(
			GoogleContactContinuationPurpose, proof.Subject, "", nil, expiresAt,
			googleContinuationName(proof.Name), proof.PictureURL,
		)
		if err != nil {
			return GoogleSignInResult{}, err
		}
		pending, err := s.ContactEmail.Submit(ctx, GoogleContactEmailInput{
			Email: fallbackEmail, ContinuationToken: contactProof,
		}, now)
		if err != nil {
			return GoogleSignInResult{}, err
		}
		if pending.Outcome == GoogleOutcomeExistingSignIn {
			return GoogleSignInResult{
				Outcome: GoogleOutcomeExistingSignIn, ContinuationToken: pending.ContinuationToken,
				ContinuationExpiresAt: pending.ContinuationExpiresAt,
			}, nil
		}
		if pending.Outcome != GoogleOutcomeVerificationRequired {
			return GoogleSignInResult{}, ErrGoogleSignInRejected
		}
		return GoogleSignInResult{
			Outcome:         GoogleOutcomeVerificationRequired,
			RegistrationRef: pending.RegistrationRef, Delivery: pending.Delivery,
			ExpiresAt: pending.ExpiresAt, ResendAvailableAt: pending.ResendAvailableAt,
			ContinuationToken:     pending.ContinuationToken,
			ContinuationExpiresAt: pending.ContinuationExpiresAt,
		}, nil
	}

	if hasContinuation {
		expiresAt := now.Add(GoogleContinuationLifetime)
		var token string
		var err error
		if continuation.Purpose == GoogleContactContinuationPurpose {
			token, err = s.Continuations.IssueProfile(continuation.Purpose, continuation.Subject, continuation.AccountID, nil, expiresAt, googleContinuationName(proof.Name), proof.PictureURL)
		} else {
			token, err = s.Continuations.Issue(continuation.Purpose, continuation.Subject, continuation.AccountID, nil, expiresAt)
		}
		if err != nil {
			return GoogleSignInResult{}, err
		}
		return GoogleSignInResult{
			Outcome:               continuation.Outcome(),
			ContinuationToken:     token,
			ContinuationExpiresAt: expiresAt,
		}, nil
	}
	if !signIn {
		return GoogleSignInResult{}, ErrGoogleSignInRejected
	}

	access, err := s.Tokens.Issue(account.ID, account.AuthVersion, now)
	if err != nil {
		return GoogleSignInResult{}, err
	}
	return GoogleSignInResult{
		Outcome: GoogleOutcomeSignedIn,
		Session: &Session{
			Account: SessionAccount{
				ID: account.ID, Role: account.Role, DisplayName: account.DisplayName,
				Email: account.Email, AvatarURL: account.AvatarURL,
			},
			AccessToken: access, RefreshToken: refreshToken, RefreshExpiresAt: refreshExpiresAt,
		},
	}, nil
}

func googleContinuationName(name string) string {
	if len(name) > 512 {
		return ""
	}
	return name
}

func (c GoogleContinuation) Outcome() string {
	switch c.Purpose {
	case GoogleLinkContinuationPurpose:
		return GoogleOutcomeExistingSignIn
	case GoogleVerificationContinuationPurpose:
		return GoogleOutcomeVerificationRequired
	default:
		return GoogleOutcomeContactEmail
	}
}

func googleEligible(account GoogleAccount) bool {
	return account.Role == RoleMember && account.Status == StatusActive
}

func googlePending(account GoogleAccount) bool {
	return account.Role == RoleMember && account.Status == StatusPendingActivation
}

// googleDisplayName prefers the verified Google name and falls back to the
// contact address local part so provisioning never stores a blank name.
func googleDisplayName(proof GoogleProof, email string) string {
	if name := strings.TrimSpace(proof.Name); ValidRegistrationDisplayName(name) {
		return name
	}
	if local, _, ok := strings.Cut(email, "@"); ok && ValidRegistrationDisplayName(local) {
		return local
	}
	return "Member"
}
