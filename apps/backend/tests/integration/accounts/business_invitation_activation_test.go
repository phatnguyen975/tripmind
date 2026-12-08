//go:build integration

package accountintegration

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

type captureBusinessDelivery struct {
	mu    sync.Mutex
	token string
}

func (c *captureBusinessDelivery) SendBusinessInvitation(_ context.Context, _ string, _ string, rawToken string, _ time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.token = rawToken
	return nil
}

type fakeAvatarStorage struct {
	mu      sync.Mutex
	failErr error
	deleted []string
}

func (f *fakeAvatarStorage) UploadBusinessAvatar(_ context.Context, accountID uuid.UUID, _ string, _ []byte) (string, string, error) {
	f.mu.Lock()
	err := f.failErr
	f.mu.Unlock()
	if err != nil {
		return "", "", err
	}
	key := "avatars/" + accountID.String() + "-test.png"
	return "https://media.example.test/" + key, key, nil
}

func (f *fakeAvatarStorage) DeleteObject(_ context.Context, objectKey string) error {
	f.mu.Lock()
	f.deleted = append(f.deleted, objectKey)
	f.mu.Unlock()
	return nil
}

func TestBusinessInvitationPreviewAndActivationIntegration(t *testing.T) {
	ctx, _, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	adminID := uuid.MustParse("11111111-1111-4111-8111-111111111121")
	_, err = pool.Exec(ctx, `
		INSERT INTO accounts (id, email, display_name, role, status, password_hash, auth_version, created_at, activated_at)
		VALUES ($1, 'admin-t03@tripmind.example', 'Admin T03', 'admin', 'active', '$argon2id$v=19$m=19456,t=2,p=1$c3ludGhldGljLXNhbHQxMg$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA', 1, now(), now())
	`, adminID)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	store := postgres.BusinessInvitations{Pool: pool}
	delivery := &captureBusinessDelivery{}
	provisioner := accounts.NewBusinessInvitationProvisioner(store, delivery, clock)

	_, err = provisioner.Provision(ctx, adminID, "Saigon Craft Coffee", "hello@saigoncraft.example")
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	token := delivery.token

	previewer := accounts.NewBusinessInvitationPreviewer(store, clock)
	// Non-consuming repeated preview
	for i := 0; i < 2; i++ {
		p, err := previewer.Preview(ctx, token)
		if err != nil {
			t.Fatalf("Preview %d: %v", i, err)
		}
		if p.DisplayName != "Saigon Craft Coffee" || p.Email != "hello@saigoncraft.example" {
			t.Fatalf("unexpected preview: %+v", p)
		}
	}

	// Exact 72-hour expiry boundary
	expiredPreviewer := accounts.NewBusinessInvitationPreviewer(store, func() time.Time { return now.Add(72 * time.Hour) })
	if _, err := expiredPreviewer.Preview(ctx, token); !errors.Is(err, accounts.ErrBusinessInvitationExpired) {
		t.Fatalf("expected ErrBusinessInvitationExpired at 72h, got %v", err)
	}

	// Recoverable storage failure preserves live invitation, then retry succeeds with avatar
	avatars := &fakeAvatarStorage{failErr: accounts.ErrBusinessAvatarUploadUnavailable}
	passwords := accounts.NewPasswords()
	tokens := accounts.NewAccessTokens([]byte("01234567890123456789012345678901"))
	activator := accounts.NewBusinessAccountActivator(store, avatars, passwords, tokens, clock)

	_, err = activator.Activate(ctx, accounts.ActivateBusinessAccountInput{
		Token:             token,
		Password:          "Craft#2026!",
		HasAvatar:         true,
		AvatarContentType: "image/png",
		AvatarData:        []byte{0x89, 'P', 'N', 'G'},
	})
	if !errors.Is(err, accounts.ErrBusinessAvatarUploadUnavailable) {
		t.Fatalf("expected ErrBusinessAvatarUploadUnavailable, got %v", err)
	}

	avatars.mu.Lock()
	avatars.failErr = nil
	avatars.mu.Unlock()

	session, err := activator.Activate(ctx, accounts.ActivateBusinessAccountInput{
		Token:             token,
		Password:          "Craft#2026!",
		HasAvatar:         true,
		AvatarContentType: "image/png",
		AvatarData:        []byte{0x89, 'P', 'N', 'G'},
	})
	if err != nil {
		t.Fatalf("retry Activate: %v", err)
	}
	if session.Account.Role != accounts.RoleBusiness || session.Account.AvatarURL == nil {
		t.Fatalf("unexpected activated account: %+v", session.Account)
	}

	// Replay after consumption is rejected as unusable
	if _, err := previewer.Preview(ctx, token); !errors.Is(err, accounts.ErrBusinessInvitationUnusable) {
		t.Fatalf("expected ErrBusinessInvitationUnusable after consume, got %v", err)
	}
}

func TestBusinessInvitationConcurrentActivationAndRevoke(t *testing.T) {
	ctx, _, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	adminID := uuid.MustParse("11111111-1111-4111-8111-111111111122")
	_, err = pool.Exec(ctx, `
		INSERT INTO accounts (id, email, display_name, role, status, password_hash, auth_version, created_at, activated_at)
		VALUES ($1, 'admin-race@tripmind.example', 'Admin Race', 'admin', 'active', '$argon2id$v=19$m=19456,t=2,p=1$c3ludGhldGljLXNhbHQxMg$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA', 1, now(), now())
	`, adminID)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	store := postgres.BusinessInvitations{Pool: pool}
	delivery := &captureBusinessDelivery{}
	provisioner := accounts.NewBusinessInvitationProvisioner(store, delivery, clock)

	_, err = provisioner.Provision(ctx, adminID, "Race Bistro", "race@bistro.example")
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	token := delivery.token

	avatars := &fakeAvatarStorage{}
	activator := accounts.NewBusinessAccountActivator(
		store,
		avatars,
		accounts.NewPasswords(),
		accounts.NewAccessTokens([]byte("01234567890123456789012345678901")),
		clock,
	)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, errs[idx] = activator.Activate(ctx, accounts.ActivateBusinessAccountInput{
				Token:    token,
				Password: "Bistro#2026!",
			})
		}(i)
	}
	wg.Wait()

	successes := 0
	unusable := 0
	for _, e := range errs {
		if e == nil {
			successes++
		} else if errors.Is(e, accounts.ErrBusinessInvitationUnusable) {
			unusable++
		} else {
			t.Fatalf("unexpected concurrent error: %v", e)
		}
	}
	if successes != 1 || unusable != 1 {
		t.Fatalf("expected 1 success and 1 unusable, got %d/%d", successes, unusable)
	}
}
