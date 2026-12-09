package publishing_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

type stubCommentStore struct {
	visibleFn   func(ctx context.Context, postID string) (bool, error)
	addFn       func(ctx context.Context, comment publishing.NewComment) (publishing.BoundComment, bool, error)
	findByKeyFn func(ctx context.Context, authorID, key string) (publishing.BoundComment, bool, error)
}

func (s stubCommentStore) IsPostVisible(ctx context.Context, postID string) (bool, error) {
	if s.visibleFn == nil {
		return true, nil
	}
	return s.visibleFn(ctx, postID)
}

func (s stubCommentStore) AddComment(ctx context.Context, comment publishing.NewComment) (publishing.BoundComment, bool, error) {
	return s.addFn(ctx, comment)
}

func (s stubCommentStore) FindCommentByKey(ctx context.Context, authorID, key string) (publishing.BoundComment, bool, error) {
	if s.findByKeyFn == nil {
		return publishing.BoundComment{}, false, nil
	}
	return s.findByKeyFn(ctx, authorID, key)
}

func TestCommentAdderAdd(t *testing.T) {
	t.Parallel()

	const (
		validPostID = "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"
		validKey    = "comment-key-123456"
	)
	fixedNow := time.Date(2026, 12, 9, 3, 30, 0, 0, time.UTC)

	t.Run("trims outer whitespace, keeps inner line breaks, and accepts 1 and 1000 runes", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name string
			in   string
			want string
		}{
			{"trimmed with inner newline", "  Line 1\nLine 2  ", "Line 1\nLine 2"},
			{"1 rune", "a", "a"},
			{"1000 Vietnamese runes", strings.Repeat("á", 1000), strings.Repeat("á", 1000)},
			{"markup kept inert", "<script>alert(1)</script>", "<script>alert(1)</script>"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				adder := publishing.CommentAdder{
					Now: func() time.Time { return fixedNow },
					Store: stubCommentStore{
						addFn: func(_ context.Context, c publishing.NewComment) (publishing.BoundComment, bool, error) {
							if c.Text != tc.want {
								t.Fatalf("stored text = %q, want %q", c.Text, tc.want)
							}
							wantDigest := sha256.Sum256([]byte(validPostID + "\x00" + tc.want))
							if c.Digest != wantDigest {
								t.Fatalf("digest mismatch")
							}
							return publishing.BoundComment{
								Digest: c.Digest,
								Comment: &publishing.Comment{
									ID:        "c-1",
									Text:      c.Text,
									Author:    publishing.Author{DisplayName: "Minh"},
									CreatedAt: fixedNow,
									Viewer:    &publishing.CommentViewer{CanDelete: true},
								},
							}, true, nil
						},
					},
				}
				out, err := adder.Add(context.Background(), publishing.Actor{AccountID: "acc-1", Role: "business", Status: "active"}, publishing.AddCommentRequest{
					PostID:      validPostID,
					CreateKey:   validKey,
					Text:        tc.in,
					TextPresent: true,
				})
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if !out.Created || out.Comment.Text != tc.want {
					t.Fatalf("unexpected outcome: %+v", out)
				}
			})
		}
	})

	t.Run("rejects empty, whitespace-only, and >1000 runes", func(t *testing.T) {
		t.Parallel()
		adder := publishing.CommentAdder{
			Now:   func() time.Time { return fixedNow },
			Store: stubCommentStore{},
		}
		for _, tc := range []struct {
			name string
			req  publishing.AddCommentRequest
			code string
		}{
			{"missing", publishing.AddCommentRequest{PostID: validPostID, CreateKey: validKey, TextPresent: false}, "required"},
			{"whitespace", publishing.AddCommentRequest{PostID: validPostID, CreateKey: validKey, Text: "   \n\t  ", TextPresent: true}, "required"},
			{"1001 runes", publishing.AddCommentRequest{PostID: validPostID, CreateKey: validKey, Text: strings.Repeat("á", 1001), TextPresent: true}, "tooLong"},
			{"wrong type", publishing.AddCommentRequest{PostID: validPostID, CreateKey: validKey, TextWrongType: true}, "invalid"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				_, err := adder.Add(context.Background(), publishing.Actor{AccountID: "acc-1", Role: "member", Status: "active"}, tc.req)
				var inv *publishing.InvalidContentError
				if !errors.As(err, &inv) || len(inv.Fields) == 0 || inv.Fields[0].Code != tc.code || inv.Fields[0].Pointer != "/text" {
					t.Fatalf("got %v, want InvalidContentError with code %q on /text", err, tc.code)
				}
			})
		}
	})
}

func TestCommentAdderReplayAndConflict(t *testing.T) {
	t.Parallel()
	const (
		validPostID = "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"
		validKey    = "comment-key-123456"
	)
	digest := sha256.Sum256([]byte(validPostID + "\x00" + "Hello"))

	t.Run("replay returns 200 (Created=false) even with outer whitespace", func(t *testing.T) {
		t.Parallel()
		adder := publishing.CommentAdder{
			Store: stubCommentStore{
				findByKeyFn: func(_ context.Context, _, _ string) (publishing.BoundComment, bool, error) {
					return publishing.BoundComment{
						Digest:  digest,
						Comment: &publishing.Comment{ID: "c-1", Text: "Hello"},
					}, true, nil
				},
			},
		}
		out, err := adder.Add(context.Background(), publishing.Actor{AccountID: "acc-1", Role: "member", Status: "active"}, publishing.AddCommentRequest{
			PostID: validPostID, CreateKey: validKey, Text: "  Hello  ", TextPresent: true,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out.Created || out.Comment.ID != "c-1" {
			t.Fatalf("unexpected outcome: %+v", out)
		}
	})

	t.Run("reused key with invalid text returns ErrIdempotencyKeyReused", func(t *testing.T) {
		t.Parallel()
		adder := publishing.CommentAdder{
			Store: stubCommentStore{
				findByKeyFn: func(_ context.Context, _, _ string) (publishing.BoundComment, bool, error) {
					return publishing.BoundComment{Digest: digest}, true, nil
				},
			},
		}
		_, err := adder.Add(context.Background(), publishing.Actor{AccountID: "acc-1", Role: "member", Status: "active"}, publishing.AddCommentRequest{
			PostID: validPostID, CreateKey: validKey, Text: "", TextPresent: true,
		})
		if !errors.Is(err, publishing.ErrIdempotencyKeyReused) {
			t.Fatalf("got %v, want ErrIdempotencyKeyReused", err)
		}
	})

	t.Run("replay of deleted or hidden comment returns ErrPostNotFound", func(t *testing.T) {
		t.Parallel()
		adder := publishing.CommentAdder{
			Store: stubCommentStore{
				findByKeyFn: func(_ context.Context, _, _ string) (publishing.BoundComment, bool, error) {
					return publishing.BoundComment{Digest: digest, Comment: nil}, true, nil
				},
			},
		}
		_, err := adder.Add(context.Background(), publishing.Actor{AccountID: "acc-1", Role: "member", Status: "active"}, publishing.AddCommentRequest{
			PostID: validPostID, CreateKey: validKey, Text: "Hello", TextPresent: true,
		})
		if !errors.Is(err, publishing.ErrPostNotFound) {
			t.Fatalf("got %v, want ErrPostNotFound", err)
		}
	})
}
