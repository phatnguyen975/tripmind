package bootstrap

import (
	"context"
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	googleadapter "github.com/phatnguyen975/tripmind/backend/internal/adapters/google"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/mail"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/media"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/accountsapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// loadAccountSettings validates the account configuration before the server
// opens PostgreSQL. Returning enabled=false keeps health-only startup working
// when account sessions are not configured.
func loadAccountSettings(get config.Settings, webOrigin string) (accountSettings, bool, error) {
	if get("ACCESS_TOKEN_SIGNING_KEY") == "" {
		return accountSettings{}, false, nil
	}
	key, err := get.AccessTokenSigningKey()
	if err != nil {
		return accountSettings{}, false, err
	}
	if webOrigin == "" {
		return accountSettings{}, false, errors.New("WEB_ORIGIN is required for account sessions")
	}
	registrationKeys, err := get.RegistrationKeys()
	if err != nil {
		return accountSettings{}, false, err
	}
	googleSettings, err := get.Google()
	if err != nil {
		return accountSettings{}, false, fmt.Errorf("configure Google sign-in: %w", err)
	}
	delivery, err := mail.NewActivationDelivery(get, nil)
	if err != nil {
		return accountSettings{}, false, fmt.Errorf("configure account email delivery: %w", err)
	}
	if delivery == nil {
		return accountSettings{}, false, errors.New("email delivery must be configured when account registration is enabled")
	}
	recoveryDelivery, err := mail.NewPasswordRecoveryDelivery(get, nil)
	if err != nil {
		return accountSettings{}, false, fmt.Errorf("configure password recovery email delivery: %w", err)
	}
	if recoveryDelivery == nil {
		return accountSettings{}, false, errors.New("email delivery must be configured when account recovery is enabled")
	}
	businessDelivery, err := mail.NewBusinessInvitationDelivery(get, webOrigin, nil)
	if err != nil {
		return accountSettings{}, false, fmt.Errorf("configure business invitation email delivery: %w", err)
	}
	statusDelivery, err := mail.NewAccountStatusDelivery(get, nil)
	if err != nil {
		return accountSettings{}, false, fmt.Errorf("configure account status email delivery: %w", err)
	}
	var businessAvatars accounts.BusinessAvatarStorage
	r2Cfg, r2Enabled, err := get.OptionalR2Upload()
	if err != nil {
		return accountSettings{}, false, fmt.Errorf("configure business avatar storage: %w", err)
	} else if r2Enabled {
		store, err := media.NewAvatarStore(r2Cfg)
		if err != nil {
			return accountSettings{}, false, fmt.Errorf("configure business avatar storage: %w", err)
		}
		businessAvatars = businessAvatarAdapter{store: store}
	}
	return accountSettings{
		accessTokenKey: key, registration: registrationKeys,
		google:   googleSettings,
		delivery: delivery, recoveryDelivery: recoveryDelivery, businessDelivery: businessDelivery,
		statusDelivery:  statusDelivery,
		businessAvatars: businessAvatars,
		r2:              r2Cfg,
		r2Enabled:       r2Enabled,
	}, true, nil
}

// registerAccounts binds account adapters and operations to the account HTTP
// routes. This is the only place that knows their concrete implementations.
func registerAccounts(ctx context.Context, router *gin.Engine, webOrigin string, pool *pgxpool.Pool, settings accountSettings) func() {
	sessions := postgres.AccountSessions{Pool: pool}
	interests := postgres.AccountInterests{Pool: pool}
	registrations := postgres.AccountRegistrations{Pool: pool}
	recoveries := postgres.PasswordRecoveryRequests{Pool: pool}
	googleAccounts := postgres.AccountGoogle{Pool: pool}
	businessInvitations := postgres.BusinessInvitations{Pool: pool}
	managedAccountStore := postgres.NewManagedAccountStore(pool)
	tokens := accounts.NewAccessTokens(settings.accessTokenKey)
	passwords := accounts.NewPasswords()
	references := accounts.NewRegistrationReferences(settings.registration.ReferenceSigning)
	codes := accounts.NewActivationCodes(settings.registration.CodeDigest)
	continuations := accounts.NewGoogleContinuations(settings.registration.ReferenceSigning)
	googleProofs := googleadapter.ProofVerifier{Tokens: googleadapter.NewIDTokenVerifier(settings.google.ClientID, settings.google.JWKSURL, nil)}
	googleContactEmail := accounts.GoogleContactEmail{
		Store: googleAccounts, References: references, Codes: codes,
		Delivery: settings.delivery, Continuations: continuations,
	}

	accountsapi.RegisterRoutes(router, webOrigin, accountsapi.Services{
		Authorization: accounts.Authorization{Tokens: tokens, Store: sessions},
		Interests:     accounts.MemberInterests{Store: interests},
		SignIn: accounts.PasswordSignIn{
			Store: sessions, Passwords: passwords, Tokens: tokens,
		},
		Refresh: accounts.RefreshSessions{Store: sessions, Tokens: tokens},
		Registration: accounts.RegistrationStart{
			Store: registrations, References: references, Codes: codes, Delivery: settings.delivery,
		},
		Resend: accounts.RegistrationCodeResend{
			Store: registrations, References: references, Codes: codes, Delivery: settings.delivery,
		},
		Verification: accounts.RegistrationVerification{
			Store: registrations, References: references, Codes: codes, Passwords: passwords, Tokens: tokens,
		},
		GoogleVerification: accounts.GoogleRegistrationVerification{
			Store: googleAccounts, References: references, Codes: codes,
			Continuations: continuations, Tokens: tokens,
		},
		Recovery: accounts.PasswordRecoveryRequest{
			Store: recoveries, Delivery: settings.recoveryDelivery, WebOrigin: webOrigin,
		},
		RecoveryCompletion: accounts.PasswordRecoveryCompletion{
			Store: recoveries, Passwords: passwords,
		},
		GoogleAttempts: accounts.GoogleAttemptIssuer{Store: googleAccounts},
		GoogleSignIn: accounts.GoogleSignIn{
			Store: googleAccounts, Verifier: googleProofs, Continuations: continuations,
			ContactEmail: googleContactEmail, Tokens: tokens,
		},
		GoogleContactEmail:        googleContactEmail,
		GoogleLink:                accounts.GoogleLink{Store: googleAccounts, Continuations: continuations},
		BusinessProvisioner:       accounts.NewBusinessInvitationProvisioner(businessInvitations, settings.businessDelivery, nil),
		BusinessInvitations:       accounts.NewBusinessInvitationLister(businessInvitations, nil),
		ManagedAccountLister:      accounts.NewManagedAccountListService(managedAccountStore),
		ManagedAccountInspector:   accounts.NewManagedAccountInspectService(managedAccountStore),
		ManagedAccountSuspender:   accounts.NewManagedAccountSuspendService(managedAccountStore, settings.statusDelivery),
		ManagedAccountReactivator: accounts.NewManagedAccountReactivateService(managedAccountStore, settings.statusDelivery),
		BusinessReissuer:          accounts.NewBusinessInvitationReissuer(businessInvitations, settings.businessDelivery, nil),
		BusinessRevoker:           accounts.NewBusinessInvitationRevoker(businessInvitations, nil),
		BusinessPreviewer:         accounts.NewBusinessInvitationPreviewer(businessInvitations, nil),
		BusinessActivator:         accounts.NewBusinessAccountActivator(businessInvitations, settings.businessAvatars, passwords, tokens, nil),
	})
	stopRecovery := startPasswordRecoveryCleanup(ctx, postgres.PasswordRecoveryChallengeCleaner{Pool: pool})
	stopGoogle := startGoogleAttemptCleanup(ctx, googleAccounts)
	return func() {
		stopRecovery()
		stopGoogle()
	}
}

type accountSettings struct {
	accessTokenKey   []byte
	registration     config.RegistrationKeys
	google           config.GoogleSettings
	delivery         accounts.ActivationDelivery
	recoveryDelivery accounts.PasswordRecoveryDelivery
	businessDelivery accounts.BusinessInvitationDelivery
	statusDelivery   accounts.AccountStatusDelivery
	businessAvatars  accounts.BusinessAvatarStorage
	r2               config.R2Config
	r2Enabled        bool
}

type businessAvatarAdapter struct {
	store *media.AvatarStore
}

func (a businessAvatarAdapter) UploadBusinessAvatar(ctx context.Context, accountID uuid.UUID, contentType string, data []byte) (string, string, error) {
	url, key, err := a.store.UploadBusinessAvatar(ctx, accountID, contentType, data)
	switch {
	case errors.Is(err, media.ErrAvatarTooLarge):
		return "", "", accounts.ErrBusinessAvatarTooLarge
	case errors.Is(err, media.ErrInvalidAvatarFormat):
		return "", "", accounts.ErrBusinessAvatarInvalid
	case errors.Is(err, media.ErrAvatarUploadUnavailable):
		return "", "", accounts.ErrBusinessAvatarUploadUnavailable
	default:
		return url, key, err
	}
}

func (a businessAvatarAdapter) DeleteObject(ctx context.Context, objectKey string) error {
	return a.store.DeleteObject(ctx, objectKey)
}
