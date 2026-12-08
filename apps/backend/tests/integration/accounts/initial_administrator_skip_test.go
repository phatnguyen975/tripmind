//go:build integration

package accountintegration

import (
	"bytes"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func TestInitialAdministratorSkipsAndPublicBoundary(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	setup := func(input []accounts.InitialAdministratorInput) (bool, error) {
		return (accounts.InitialAdministratorSetup{
			Store: postgres.InitialAdministrators{Pool: pool}, Passwords: accounts.NewPasswords(),
		}).Run(ctx, input)
	}
	configured := []accounts.InitialAdministratorInput{{Email: "new-admin@example.test", DisplayName: "New Admin", Password: "Example1!"}}

	t.Run("existing administrator skips and preserves credentials", func(t *testing.T) {
		clearInitialAdministratorState(t, ctx, db)
		if _, err := db.ExecContext(ctx, `INSERT INTO accounts (id,email,display_name,role,status,password_hash,activated_at) VALUES (gen_random_uuid(),'existing-admin@example.test','Existing','admin','active','sentinel-hash',now())`); err != nil {
			t.Fatal(err)
		}
		provisioned, err := setup(configured)
		if err != nil || provisioned {
			t.Fatalf("setup with an existing administrator = %t, %v; want skipped", provisioned, err)
		}
		var hash string
		if err := db.QueryRowContext(ctx, `SELECT password_hash FROM accounts WHERE email = 'existing-admin@example.test'`).Scan(&hash); err != nil || hash != "sentinel-hash" {
			t.Fatalf("existing administrator credential changed: %v", err)
		}
		assertInitialAdministratorCounts(t, ctx, db, 1, 0)
	})

	t.Run("completion marker without administrator skips and cannot roll back", func(t *testing.T) {
		clearInitialAdministratorState(t, ctx, db)
		if _, err := db.ExecContext(ctx, `INSERT INTO auth_bootstrap_states (scope,completed_at) VALUES ('initial_administrators',now())`); err != nil {
			t.Fatal(err)
		}
		provisioned, err := setup(configured)
		if err != nil || provisioned {
			t.Fatalf("setup with completion marker = %t, %v; want skipped", provisioned, err)
		}
		assertInitialAdministratorCounts(t, ctx, db, 0, 1)
		if _, err := migrations.Down(ctx); err != nil {
			t.Fatalf("remove empty business invitation schema: %v", err)
		}
		if _, err := migrations.Down(ctx); err != nil {
			t.Fatalf("remove empty planning schema: %v", err)
		}
		if _, err := migrations.Down(ctx); err != nil {
			t.Fatalf("remove empty place activity schema: %v", err)
		}
		if _, err := migrations.Down(ctx); err != nil {
			t.Fatalf("remove empty travel group schema: %v", err)
		}
		if _, err := migrations.Down(ctx); err != nil {
			t.Fatalf("remove empty Google identity schema: %v", err)
		}
		if _, err := migrations.Down(ctx); err == nil {
			t.Fatal("migration rollback removed a recorded administrator setup marker")
		}
		assertInitialAdministratorCounts(t, ctx, db, 0, 1)
	})

	t.Run("public HTTP cannot initialize administrators", func(t *testing.T) {
		clearInitialAdministratorState(t, ctx, db)
		gin.SetMode(gin.TestMode)
		key := func(value byte) string { return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{value}, 32)) }
		values := map[string]string{
			"DATABASE_URL":                 dsn,
			"ACCESS_TOKEN_SIGNING_KEY":     key('a'),
			"REGISTRATION_REF_SIGNING_KEY": key('b'),
			"ACTIVATION_CODE_DIGEST_KEY":   key('c'),
			"GOOGLE_CLIENT_ID":             "contract-client.apps.googleusercontent.com",
			"WEB_ORIGIN":                   "https://app.example.test",
			"EMAIL_PROVIDER":               "mailpit",
			"EMAIL_FROM":                   "TripMind <noreply@example.test>",
			"MAILPIT_SMTP_ADDR":            "127.0.0.1:1025",
		}
		handler, closeHandler, err := bootstrap.NewHandler(ctx, func(name string) string { return values[name] }, values["WEB_ORIGIN"])
		if err != nil {
			t.Fatal(err)
		}
		defer closeHandler()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/admin/setup", bytes.NewBufferString(`{"administrators":[]}`)))
		if response.Code != http.StatusNotFound {
			t.Fatalf("public administrator setup returned %d, want route not found", response.Code)
		}
		assertInitialAdministratorCounts(t, ctx, db, 0, 0)
	})
}
