//go:build integration

package accountintegration

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func TestInitialAdministratorSetupPostgres(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := postgres.InitialAdministrators{Pool: pool}
	passwords := accounts.NewPasswords()
	setup := func(input []accounts.InitialAdministratorInput) (bool, error) {
		return (accounts.InitialAdministratorSetup{Store: store, Passwords: passwords}).Run(ctx, input)
	}
	first := []accounts.InitialAdministratorInput{
		{Email: "first-admin@example.test", DisplayName: "First Admin", Password: "Example1!"},
		{Email: "second-admin@example.test", DisplayName: "Second Admin", Password: "Example2!"},
	}

	t.Run("atomic provisioning and repeat skip", func(t *testing.T) {
		provisioned, err := setup(first)
		if err != nil || !provisioned {
			t.Fatalf("initial setup = %t, %v; want provisioned", provisioned, err)
		}
		assertInitialAdministrators(t, ctx, db, first)
		signIn := accounts.PasswordSignIn{
			Store: postgres.AccountSessions{Pool: pool}, Passwords: accounts.NewPasswords(),
			Tokens: accounts.NewAccessTokens(bytes.Repeat([]byte{0x55}, 32)),
		}
		for _, administrator := range first {
			session, err := signIn.SignIn(ctx, administrator.Email, administrator.Password, time.Now().UTC())
			if err != nil || session.Account.Role != accounts.RoleAdmin || session.Account.Email != accounts.CanonicalEmail(administrator.Email) {
				t.Fatalf("configured administrator sign-in did not return an active admin: %v", err)
			}
		}
		before := initialAdministratorHashes(t, ctx, db)
		provisioned, err = setup([]accounts.InitialAdministratorInput{{Email: "replacement@example.test", DisplayName: "Replacement", Password: "Example3!"}})
		if err != nil || provisioned {
			t.Fatalf("repeat setup = %t, %v; want skipped", provisioned, err)
		}
		assertInitialAdministratorCounts(t, ctx, db, 2, 1)
		if after := initialAdministratorHashes(t, ctx, db); len(before) != len(after) || before["first-admin@example.test"] != after["first-admin@example.test"] || before["second-admin@example.test"] != after["second-admin@example.test"] {
			t.Fatal("repeated setup changed existing administrator credentials")
		}
	})

	t.Run("email collision with a non-admin aborts the whole set", func(t *testing.T) {
		clearInitialAdministratorState(t, ctx, db)
		if _, err := db.ExecContext(ctx, `INSERT INTO accounts (id,email,display_name,role,status,password_hash,activated_at) VALUES (gen_random_uuid(),'first-admin@example.test','Existing Member','member','active','sentinel-hash',now())`); err != nil {
			t.Fatal(err)
		}
		if provisioned, err := setup(first); err == nil || provisioned {
			t.Fatalf("setup with a conflicting member email = %t, %v; want atomic failure", provisioned, err)
		}
		assertInitialAdministratorCounts(t, ctx, db, 0, 0)
		var name, hash, role string
		if err := db.QueryRowContext(ctx, `SELECT display_name,password_hash,role FROM accounts WHERE email = 'first-admin@example.test'`).Scan(&name, &hash, &role); err != nil {
			t.Fatal(err)
		}
		if name != "Existing Member" || hash != "sentinel-hash" || role != accounts.RoleMember {
			t.Fatal("conflicting member account was changed")
		}
	})

	t.Run("failed set rolls back and can retry", func(t *testing.T) {
		clearInitialAdministratorState(t, ctx, db)
		if _, err := db.ExecContext(ctx, `CREATE FUNCTION reject_second_initial_admin() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.email = 'second-admin@example.test' THEN RAISE EXCEPTION 'injected setup failure'; END IF; RETURN NEW; END $$`); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `CREATE TRIGGER reject_second_initial_admin BEFORE INSERT ON accounts FOR EACH ROW EXECUTE FUNCTION reject_second_initial_admin()`); err != nil {
			t.Fatal(err)
		}
		if provisioned, err := setup(first); err == nil || provisioned {
			t.Fatalf("injected failure = %t, %v; want error and rollback", provisioned, err)
		}
		assertInitialAdministratorCounts(t, ctx, db, 0, 0)
		if _, err := db.ExecContext(ctx, `DROP TRIGGER reject_second_initial_admin ON accounts`); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `DROP FUNCTION reject_second_initial_admin()`); err != nil {
			t.Fatal(err)
		}
		if provisioned, err := setup(first); err != nil || !provisioned {
			t.Fatalf("retry after rollback = %t, %v; want provisioned", provisioned, err)
		}
		assertInitialAdministrators(t, ctx, db, first)
	})

	t.Run("concurrent invocations commit exactly one complete set", func(t *testing.T) {
		clearInitialAdministratorState(t, ctx, db)
		start := make(chan struct{})
		results := make(chan bool, 2)
		errorsFound := make(chan error, 2)
		var wait sync.WaitGroup
		for range 2 {
			wait.Add(1)
			go func() {
				defer wait.Done()
				<-start
				provisioned, err := setup(first)
				results <- provisioned
				errorsFound <- err
			}()
		}
		close(start)
		wait.Wait()
		close(results)
		close(errorsFound)
		provisionedCount := 0
		for provisioned := range results {
			if provisioned {
				provisionedCount++
			}
		}
		for err := range errorsFound {
			if err != nil {
				t.Fatalf("concurrent setup failed: %v", err)
			}
		}
		if provisionedCount != 1 {
			t.Fatalf("successful concurrent setups = %d, want exactly one", provisionedCount)
		}
		assertInitialAdministratorCounts(t, ctx, db, 2, 1)
		assertInitialAdministrators(t, ctx, db, first)
	})

	t.Run("operator command reads configured input and provisions", func(t *testing.T) {
		clearInitialAdministratorState(t, ctx, db)
		type configuredAdministrator struct {
			Email       string `json:"email"`
			DisplayName string `json:"displayName"`
			Password    string `json:"password"`
		}
		fixture := []configuredAdministrator{{Email: "operator-admin@example.test", DisplayName: "Operator Admin", Password: "Example5!"}}
		encoded, err := json.Marshal(fixture)
		if err != nil {
			t.Fatal("cannot encode synthetic administrator fixture")
		}
		t.Setenv("DATABASE_URL", dsn)
		t.Setenv("INITIAL_ADMINISTRATORS", string(encoded))
		provisioned, err := bootstrap.RunInitialAdministratorSetup()
		if err != nil || !provisioned {
			t.Fatalf("operator command setup = %t, %v; want provisioned", provisioned, err)
		}
		assertInitialAdministrators(t, ctx, db, []accounts.InitialAdministratorInput{{Email: fixture[0].Email, DisplayName: fixture[0].DisplayName, Password: fixture[0].Password}})
	})
}

func clearInitialAdministratorState(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	_, _ = db.ExecContext(ctx, `DROP TRIGGER IF EXISTS reject_second_initial_admin ON accounts`)
	_, _ = db.ExecContext(ctx, `DROP FUNCTION IF EXISTS reject_second_initial_admin()`)
	for _, statement := range []string{
		`DELETE FROM auth_bootstrap_states`,
		`DELETE FROM refresh_tokens`,
		`DELETE FROM refresh_grants`,
		`DELETE FROM accounts`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
}

func assertInitialAdministratorCounts(t *testing.T, ctx context.Context, db *sql.DB, accountCount, markerCount int) {
	t.Helper()
	var admins, markers int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM accounts WHERE role = 'admin'`).Scan(&admins); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM auth_bootstrap_states`).Scan(&markers); err != nil {
		t.Fatal(err)
	}
	if admins != accountCount || markers != markerCount {
		t.Fatalf("administrator state has %d accounts and %d markers; want %d and %d", admins, markers, accountCount, markerCount)
	}
}

func initialAdministratorHashes(t *testing.T, ctx context.Context, db *sql.DB) map[string]string {
	t.Helper()
	rows, err := db.QueryContext(ctx, `SELECT email, password_hash FROM accounts WHERE role = 'admin'`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	hashes := make(map[string]string)
	for rows.Next() {
		var email, hash string
		if err := rows.Scan(&email, &hash); err != nil {
			t.Fatal(err)
		}
		hashes[email] = hash
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return hashes
}

func assertInitialAdministrators(t *testing.T, ctx context.Context, db *sql.DB, input []accounts.InitialAdministratorInput) {
	t.Helper()
	rows, err := db.QueryContext(ctx, `SELECT email, display_name, password_hash, role, status, activated_at IS NOT NULL FROM accounts WHERE role = 'admin' ORDER BY email`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for _, expected := range input {
		if !rows.Next() {
			t.Fatalf("missing administrator %s", expected.Email)
		}
		var email, displayName, hash, role, status string
		var activated bool
		if err := rows.Scan(&email, &displayName, &hash, &role, &status, &activated); err != nil {
			t.Fatal(err)
		}
		if email != accounts.CanonicalEmail(expected.Email) || displayName != expected.DisplayName || role != accounts.RoleAdmin || status != accounts.StatusActive || !activated || hash == expected.Password || !accounts.NewPasswords().Verify(ctx, hash, expected.Password) {
			t.Fatalf("administrator %s was not persisted as an active admin with a working password", email)
		}
	}
	if rows.Next() {
		t.Fatal("unexpected extra administrator persisted")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}
