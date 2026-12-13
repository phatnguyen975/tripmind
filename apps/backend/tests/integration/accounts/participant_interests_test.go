//go:build integration

package accountintegration

import (
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

// FEAT-006-T03.3-AC-01, AC-03: one query returns the tags of active members
// only.
func TestMemberInterestsOfSeveralAccounts(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	const (
		tagged    = "00000000-0000-0000-0000-000000000031"
		untagged  = "00000000-0000-0000-0000-000000000032"
		suspended = "00000000-0000-0000-0000-000000000033"
		admin     = "00000000-0000-0000-0000-000000000034"
		unknown   = "00000000-0000-0000-0000-000000000035"
	)
	for _, account := range []struct{ id, role, status, tags string }{
		{tagged, "member", "active", "{coffee,art}"},
		{untagged, "member", "active", "{}"},
		{suspended, "member", "suspended", "{coffee}"},
		{admin, "admin", "active", "{}"},
	} {
		if _, err := db.ExecContext(ctx, `INSERT INTO accounts
			(id, email, display_name, role, status, password_hash, activated_at, interest_tags)
			VALUES ($1, $1::uuid::text || '@example.test', 'Account', $2, $3, 'hash', now(), $4::text[])`,
			account.id, account.role, account.status, account.tags); err != nil {
			t.Fatal(err)
		}
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	got, err := postgres.AccountInterests{Pool: pool}.ListMemberInterestsByAccounts(ctx,
		[]string{tagged, untagged, suspended, admin, unknown})
	want := map[string][]string{tagged: {"coffee", "art"}, untagged: {}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("interests = %#v, error %v", got, err)
	}
}
