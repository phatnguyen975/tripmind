//go:build integration

package accountintegration

import (
	"errors"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

func (f *googleSignInFixture) linkProof(t *testing.T, subject, accountID string, at time.Time) string {
	t.Helper()
	token, err := f.references.Issue(accounts.GoogleLinkContinuationPurpose, subject, accountID, nil, at.Add(accounts.GoogleContinuationLifetime))
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestGoogleLinkAttachesIdentityAndAllowsLaterSignIn(t *testing.T) {
	f := newGoogleSignInFixture(t)
	const owner = "00000000-0000-0000-0000-000000000081"
	if _, err := f.store.Pool.Exec(f.ctx, `INSERT INTO accounts
		(id, email, display_name, role, status, password_hash, activated_at)
		VALUES ($1, 'link-owner@example.test', 'Link Owner', 'member', 'active', 'hash', $2)`, owner, f.now); err != nil {
		t.Fatal(err)
	}
	actor := accounts.Authority{AccountID: owner, Role: accounts.RoleMember, Status: accounts.StatusActive}
	linker := accounts.GoogleLink{Store: f.store, Continuations: f.references}

	if err := linker.Link(f.ctx, actor, f.linkProof(t, "subject-link", owner, f.now), f.now); err != nil {
		t.Fatalf("link identity: %v", err)
	}
	if err := linker.Link(f.ctx, actor, f.linkProof(t, "subject-link", owner, f.now.Add(time.Second)), f.now.Add(time.Second)); err != nil {
		t.Fatalf("repeat link: %v", err)
	}
	var linkedAccount string
	if err := f.store.Pool.QueryRow(f.ctx, `SELECT account_id::text FROM account_identities WHERE provider_subject = 'subject-link'`).Scan(&linkedAccount); err != nil || linkedAccount != owner {
		t.Fatalf("linked identity = %q, err = %v", linkedAccount, err)
	}

	f.attempt(t, "attempt-linked", "nonce-linked", "token-linked", accounts.GoogleProof{
		Subject: "subject-link", Name: "Renamed", Email: "different@example.test", EmailVerified: true,
	})
	result, err := f.exchange("attempt-linked", "token-linked")
	if err != nil || result.Outcome != accounts.GoogleOutcomeSignedIn || result.Session == nil ||
		result.Session.Account.ID != owner || result.Session.Account.Email != "link-owner@example.test" {
		t.Fatalf("sign-in after link = %#v, %v", result, err)
	}
}

func TestGoogleLinkRejectsConflictingOwnership(t *testing.T) {
	f := newGoogleSignInFixture(t)
	const first = "00000000-0000-0000-0000-000000000082"
	const second = "00000000-0000-0000-0000-000000000083"
	const pending = "00000000-0000-0000-0000-000000000084"
	if _, err := f.store.Pool.Exec(f.ctx, `INSERT INTO accounts
		(id, email, display_name, role, status, password_hash, activated_at)
		VALUES ($1, 'first-link@example.test', 'First', 'member', 'active', 'hash', $3),
		       ($2, 'second-link@example.test', 'Second', 'member', 'active', 'hash', $3)`, first, second, f.now); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Pool.Exec(f.ctx, `INSERT INTO accounts
		(id, email, display_name, role, status, registration_started_at)
		VALUES ($1, 'pending-link@example.test', 'Pending', 'member', 'pending_activation', $2)`, pending, f.now); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Pool.Exec(f.ctx, `INSERT INTO account_identities
		(provider_key, provider_subject, account_id, linked_at)
		VALUES ('google', 'subject-owned', $1, $3), ('google', 'subject-pending', $2, $3)`, first, pending, f.now); err != nil {
		t.Fatal(err)
	}
	linker := accounts.GoogleLink{Store: f.store, Continuations: f.references}
	actorFirst := accounts.Authority{AccountID: first, Role: accounts.RoleMember, Status: accounts.StatusActive}
	actorSecond := accounts.Authority{AccountID: second, Role: accounts.RoleMember, Status: accounts.StatusActive}

	if err := linker.Link(f.ctx, actorSecond, f.linkProof(t, "subject-owned", second, f.now), f.now); !errors.Is(err, accounts.ErrGoogleLinkConflict) {
		t.Fatalf("identity owned by another member error = %v", err)
	}
	if err := linker.Link(f.ctx, actorFirst, f.linkProof(t, "subject-second", first, f.now), f.now); !errors.Is(err, accounts.ErrGoogleLinkConflict) {
		t.Fatalf("second identity for member error = %v", err)
	}
	if err := linker.Link(f.ctx, actorSecond, f.linkProof(t, "subject-pending", second, f.now), f.now); !errors.Is(err, accounts.ErrGoogleLinkConflict) {
		t.Fatalf("identity reserved for pending registration error = %v", err)
	}
	var owner string
	if err := f.store.Pool.QueryRow(f.ctx, `SELECT account_id::text FROM account_identities WHERE provider_subject = 'subject-owned'`).Scan(&owner); err != nil || owner != first {
		t.Fatalf("original owner = %q, err = %v", owner, err)
	}
	var count int
	if err := f.store.Pool.QueryRow(f.ctx, `SELECT count(*) FROM account_identities WHERE account_id = $1`, second).Scan(&count); err != nil || count != 0 {
		t.Fatalf("second member identities = %d, err = %v", count, err)
	}
}

func TestGoogleLinkDeniesInvalidProofAndIneligibleAccount(t *testing.T) {
	f := newGoogleSignInFixture(t)
	const owner = "00000000-0000-0000-0000-000000000085"
	const other = "00000000-0000-0000-0000-000000000086"
	const suspended = "00000000-0000-0000-0000-000000000087"
	if _, err := f.store.Pool.Exec(f.ctx, `INSERT INTO accounts
		(id, email, display_name, role, status, password_hash, activated_at)
		VALUES ($1, 'proof-link@example.test', 'Proof', 'member', 'active', 'hash', $4),
		       ($2, 'other-link@example.test', 'Other', 'member', 'active', 'hash', $4),
		       ($3, 'suspended-link@example.test', 'Suspended', 'member', 'suspended', 'hash', $4)`, owner, other, suspended, f.now); err != nil {
		t.Fatal(err)
	}
	linker := accounts.GoogleLink{Store: f.store, Continuations: f.references}
	actor := accounts.Authority{AccountID: owner, Role: accounts.RoleMember, Status: accounts.StatusActive}

	for _, proof := range []string{
		f.linkProof(t, "subject-link", other, f.now),
		f.linkProof(t, "subject-link", owner, f.now.Add(-10*time.Minute)),
	} {
		if err := linker.Link(f.ctx, actor, proof, f.now); !errors.Is(err, accounts.ErrGoogleLinkRejected) {
			t.Fatalf("invalid proof error = %v", err)
		}
	}
	for _, authority := range []accounts.Authority{
		{AccountID: suspended, Role: accounts.RoleMember, Status: accounts.StatusSuspended},
		{AccountID: owner, Role: accounts.RoleBusiness, Status: accounts.StatusActive},
	} {
		if err := linker.Link(f.ctx, authority, f.linkProof(t, "subject-link", authority.AccountID, f.now), f.now); !errors.Is(err, accounts.ErrGoogleAccessDenied) {
			t.Fatalf("ineligible %#v error = %v", authority, err)
		}
	}
	unknown := accounts.Authority{AccountID: "00000000-0000-0000-0000-000000000088", Role: accounts.RoleMember, Status: accounts.StatusActive}
	if err := linker.Link(f.ctx, unknown, f.linkProof(t, "subject-link", unknown.AccountID, f.now), f.now); !errors.Is(err, accounts.ErrGoogleLinkRejected) {
		t.Fatalf("unknown account error = %v", err)
	}
	var links int
	if err := f.store.Pool.QueryRow(f.ctx, `SELECT count(*) FROM account_identities WHERE provider_subject = 'subject-link'`).Scan(&links); err != nil || links != 0 {
		t.Fatalf("identity links = %d, err = %v", links, err)
	}
}
