//go:build integration

package accountintegration

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func TestPasswordRecoveryRequestPostgresPersistsOpaqueChallengeAndAllowsDeliveryRetry(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := db.ExecContext(ctx, `INSERT INTO accounts (id,email,display_name,role,status,password_hash,activated_at)
		VALUES ('00000000-0000-0000-0000-000000000020','recovery@example.test','Recovery','member','active','existing-hash',now())`); err != nil {
		t.Fatal(err)
	}
	delivery := &passwordRecoveryCapture{checkCommitted: func() error {
		var count int
		return pool.QueryRow(ctx, `SELECT count(*) FROM member_password_recovery_challenges WHERE account_id='00000000-0000-0000-0000-000000000020' AND revoked_at IS NULL`).Scan(&count)
	}}
	service := accounts.PasswordRecoveryRequest{Store: postgres.PasswordRecoveryRequests{Pool: pool}, Delivery: delivery, WebOrigin: "https://tripmind.example"}
	now := time.Date(2030, 2, 3, 4, 5, 6, 123456789, time.UTC)
	first, err := service.Request(ctx, "Recovery@Example.Test", now)
	if err != nil || first.DeliveryFailed {
		t.Fatalf("first request=(%#v,%v)", first, err)
	}
	firstLink := delivery.link
	parsed, err := url.Parse(firstLink)
	if err != nil || parsed.Path != "/reset-password" || parsed.Query().Get("token") == "" {
		t.Fatalf("recovery link=%q, parse error=%v", firstLink, err)
	}
	firstDigest := sha256.Sum256([]byte(parsed.Query().Get("token")))
	var storedDigest []byte
	var createdAt, expiresAt time.Time
	if err := db.QueryRowContext(ctx, `SELECT token_digest,created_at,expires_at FROM member_password_recovery_challenges WHERE account_id='00000000-0000-0000-0000-000000000020' AND revoked_at IS NULL`).Scan(&storedDigest, &createdAt, &expiresAt); err != nil {
		t.Fatal(err)
	}
	if string(storedDigest) != string(firstDigest[:]) || !expiresAt.Equal(createdAt.Add(accounts.PasswordRecoveryLifetime)) || !createdAt.Equal(now.UTC().Truncate(time.Microsecond)) {
		t.Fatalf("stored challenge digest/time mismatch: digest=%x created=%s expiry=%s", storedDigest, createdAt, expiresAt)
	}

	delivery.err = errors.New("synthetic provider failure")
	failed, err := service.Request(ctx, "recovery@example.test", now.Add(time.Minute))
	if err != nil || !failed.DeliveryFailed {
		t.Fatalf("delivery failure result=(%#v,%v)", failed, err)
	}
	delivery.err = nil
	retried, err := service.Request(ctx, "recovery@example.test", now.Add(2*time.Minute))
	if err != nil || retried.DeliveryFailed {
		t.Fatalf("retry result=(%#v,%v)", retried, err)
	}
	var history, open int
	if err := db.QueryRowContext(ctx, `SELECT count(*),count(*) FILTER (WHERE revoked_at IS NULL) FROM member_password_recovery_challenges WHERE account_id='00000000-0000-0000-0000-000000000020'`).Scan(&history, &open); err != nil || history != 3 || open != 1 {
		t.Fatalf("challenge history=%d open=%d err=%v", history, open, err)
	}
}

func TestPasswordRecoveryRequestPostgresConcurrentRequestsKeepOneCurrentChallenge(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := db.ExecContext(ctx, `INSERT INTO accounts (id,email,display_name,role,status,password_hash,activated_at)
		VALUES ('00000000-0000-0000-0000-000000000021','concurrent@example.test','Member','member','active','existing-hash',now())`); err != nil {
		t.Fatal(err)
	}
	store := postgres.PasswordRecoveryRequests{Pool: pool}
	delivery := &passwordRecoveryCapture{}
	service := accounts.PasswordRecoveryRequest{Store: store, Delivery: delivery, WebOrigin: "https://tripmind.example"}
	gate := make(chan struct{})
	var wait sync.WaitGroup
	errorsFound := make(chan error, 2)
	for i := range 2 {
		wait.Add(1)
		go func(at time.Time) {
			defer wait.Done()
			<-gate
			_, err := service.Request(ctx, "concurrent@example.test", at)
			errorsFound <- err
		}(time.Date(2030, 2, 3, 4, 5, 6+i, 0, time.UTC))
	}
	close(gate)
	wait.Wait()
	close(errorsFound)
	for err := range errorsFound {
		if err != nil {
			t.Fatal(err)
		}
	}
	var total, open int
	if err := db.QueryRowContext(ctx, `SELECT count(*),count(*) FILTER (WHERE revoked_at IS NULL) FROM member_password_recovery_challenges WHERE account_id='00000000-0000-0000-0000-000000000021'`).Scan(&total, &open); err != nil || total != 2 || open != 1 {
		t.Fatalf("concurrent challenge total=%d open=%d err=%v", total, open, err)
	}
}

type passwordRecoveryCapture struct {
	mu             sync.Mutex
	emails         []string
	link           string
	err            error
	checkCommitted func() error
}

func (d *passwordRecoveryCapture) SendPasswordRecovery(_ context.Context, email, link string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.emails = append(d.emails, email)
	d.link = link
	if d.checkCommitted != nil {
		if err := d.checkCommitted(); err != nil {
			return err
		}
	}
	return d.err
}
