//go:build integration

package publishingintegration

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

// guardedWrites are the adapter's writes that act for a member, each as Lan on
// her moment. They are called on the adapter directly, below the access check
// and the operation, so only the in-transaction guard can refuse them.
func guardedWrites(store postgres.Publishing, moment string) map[string]func(ctx context.Context) error {
	at := time.Date(2026, 12, 9, 4, 0, 0, 0, time.UTC)
	return map[string]func(ctx context.Context) error{
		"publish": func(ctx context.Context) error {
			_, created, err := store.PublishMoment(ctx, publishing.NewMoment{
				AuthorID: lanID, CreateKey: "guarded-publish-key-0001", Digest: sha256.Sum256([]byte("guarded")),
				Content: []byte(updatedContent), At: at,
			})
			if created {
				return errors.New("the moment was created")
			}
			return err
		},
		"edit": func(ctx context.Context) error {
			_, applied, err := store.EditMoment(ctx, publishing.NewRevision{
				PostID: moment, EditorID: lanID, Revision: 2, Content: []byte(updatedContent), At: at,
			})
			if applied {
				return errors.New("the edit was applied")
			}
			return err
		},
		"withdraw": func(ctx context.Context) error {
			applied, err := store.WithdrawMoment(ctx, moment, lanID)
			if applied {
				return errors.New("the withdrawal was applied")
			}
			return err
		},
	}
}

// A member who is suspended, or is not a member, is refused by the write itself
// whatever checked access before it: nothing is created or changed.
func TestTheAdapterRefusesWritesByAccountsThatAreNotActiveMembers(t *testing.T) {
	s := newServer(t)
	moment := s.lanMomentWithData()
	store := postgres.Publishing{Pool: s.pool}
	at := time.Date(2026, 12, 9, 4, 0, 0, 0, time.UTC)

	check := func(t *testing.T, name string, run func() error) {
		t.Helper()
		posts, rows := s.count(`SELECT count(*) FROM posts`), s.rowsOf(moment)
		if err := run(); !errors.Is(err, publishing.ErrAccessDenied) {
			t.Fatalf("%s: error = %v, want ErrAccessDenied", name, err)
		}
		if got := s.count(`SELECT count(*) FROM posts`); got != posts {
			t.Fatalf("%s: posts = %d, want %d", name, got, posts)
		}
		if got := s.rowsOf(moment); got != rows {
			t.Fatalf("%s: the moment changed:\n%s\nwas\n%s", name, got, rows)
		}
	}

	t.Run("accounts that are not active members", func(t *testing.T) {
		for name, account := range map[string]string{"business": bitesID, "administrator": anID, "pending": pendingID, "suspended": suspendedID} {
			check(t, name+" publishes", func() error {
				_, created, err := store.PublishMoment(t.Context(), publishing.NewMoment{
					AuthorID: account, CreateKey: "guarded-publish-key-0002", Digest: sha256.Sum256([]byte("guarded")),
					Content: []byte(updatedContent), At: at,
				})
				if created {
					t.Errorf("%s: the moment was created", name)
				}
				return err
			})
			check(t, name+" edits", func() error {
				_, applied, err := store.EditMoment(t.Context(), publishing.NewRevision{
					PostID: moment, EditorID: account, Revision: 2, Content: []byte(updatedContent), At: at,
				})
				if applied {
					t.Errorf("%s: the edit was applied", name)
				}
				return err
			})
		}
	})

	// Lan is suspended last: it ends her earlier sessions.
	t.Run("a member suspended through FEAT-010", func(t *testing.T) {
		s.suspend(lanID)
		for name, write := range guardedWrites(store, moment) {
			check(t, name, func() error { return write(t.Context()) })
		}
	})
}

// A suspension that is already writing the member's account row when the write
// starts is waited for, and the write then sees the member suspended: it takes
// the row FOR SHARE, so a suspension cannot interleave with it.
func TestASuspensionThatCommitsWhileTheWriteWaitsRefusesTheWrite(t *testing.T) {
	for _, name := range []string{"publish", "edit", "withdraw"} {
		t.Run(name, func(t *testing.T) {
			s := newServer(t)
			moment := s.lanMomentWithData()
			write := guardedWrites(postgres.Publishing{Pool: s.pool}, moment)[name]
			posts, rows := s.count(`SELECT count(*) FROM posts`), s.rowsOf(moment)

			suspension, err := s.db.BeginTx(t.Context(), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = suspension.Rollback() }()
			if _, err := suspension.ExecContext(t.Context(), `UPDATE accounts SET status = 'suspended' WHERE id = $1`, lanID); err != nil {
				t.Fatal(err)
			}

			result := make(chan error, 1)
			go func() { result <- write(t.Context()) }()

			// The write must be waiting for the account row before the
			// suspension commits, or the test proves nothing.
			deadline := time.Now().Add(10 * time.Second)
			for s.count(`SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND query ILIKE '%FOR SHARE%'`) == 0 {
				select {
				case err := <-result:
					t.Fatalf("the write finished before the suspension committed: %v", err)
				default:
				}
				if time.Now().After(deadline) {
					t.Fatal("the write never waited for the account row")
				}
				time.Sleep(20 * time.Millisecond)
			}
			if err := suspension.Commit(); err != nil {
				t.Fatal(err)
			}

			select {
			case err := <-result:
				if !errors.Is(err, publishing.ErrAccessDenied) {
					t.Fatalf("error = %v, want ErrAccessDenied", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("the write did not finish after the suspension committed")
			}
			if got := s.count(`SELECT count(*) FROM posts`); got != posts {
				t.Fatalf("posts = %d, want %d", got, posts)
			}
			if got := s.rowsOf(moment); got != rows {
				t.Fatalf("the moment changed:\n%s\nwas\n%s", got, rows)
			}
		})
	}
}
