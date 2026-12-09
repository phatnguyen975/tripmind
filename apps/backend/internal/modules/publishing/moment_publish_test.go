package publishing

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	lan       = "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81"
	validKey  = "7f3c9a2e-5b1d-4e8f-a6c4-2d9b0e7f1a35"
	otherDoc  = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Bún bò Huế"}]}]}`
	breakfast = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Bánh mì at dawn in District 1"}]}]}`
)

var lanActor = Actor{AccountID: lan, Role: "member", Status: "active"}

// momentStoreStub records calls and returns what the test sets.
type momentStoreStub struct {
	found      bool
	bound      BoundMoment
	findErr    error
	published  BoundMoment
	created    bool
	publishErr error

	finds     []string
	publishes []NewMoment
}

func (s *momentStoreStub) FindMomentByKey(_ context.Context, author, key string) (BoundMoment, bool, error) {
	s.finds = append(s.finds, author+"/"+key)
	return s.bound, s.found, s.findErr
}

func (s *momentStoreStub) PublishMoment(_ context.Context, moment NewMoment) (BoundMoment, bool, error) {
	s.publishes = append(s.publishes, moment)
	return s.published, s.created, s.publishErr
}

func digestOfDocument(t *testing.T, document string) [32]byte {
	t.Helper()
	accepted, errs := ValidateMomentContent([]byte(document))
	if len(errs) != 0 {
		t.Fatalf("test document rejected: %+v", errs)
	}
	return accepted.Digest
}

func visiblePost(id string) *Post {
	return &Post{ID: id, Kind: KindMoment, Revision: 1, Author: Author{DisplayName: "Lan"}}
}

func publisher(store *momentStoreStub) MomentPublisher {
	now := time.Date(2026, 12, 9, 9, 0, 0, 123456789, time.FixedZone("ICT", 7*3600))
	return MomentPublisher{Store: store, Now: func() time.Time { return now }}
}

func TestPublishPublishesANewMoment(t *testing.T) {
	store := &momentStoreStub{created: true, published: BoundMoment{Post: visiblePost("post-1")}}
	outcome, err := publisher(store).Publish(context.Background(), lanActor, PublishRequest{Key: validKey, Document: []byte(breakfast)})
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Replayed || outcome.Post.ID != "post-1" {
		t.Fatalf("outcome = %+v, want the new moment, not a replay", outcome)
	}
	if len(store.publishes) != 1 {
		t.Fatalf("publishes = %d, want 1", len(store.publishes))
	}
	got := store.publishes[0]
	want := NewMoment{
		AuthorID: lan, CreateKey: validKey, Digest: digestOfDocument(t, breakfast), Content: []byte(breakfast),
		At: time.Date(2026, 12, 9, 2, 0, 0, 123456000, time.UTC),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("published = %+v, want %+v", got, want)
	}
	if got.At.Location() != time.UTC {
		t.Fatalf("time zone = %v, want UTC", got.At.Location())
	}
}

func TestPublishRefusesAccountsThatAreNotActiveMembersBeforeAnythingElse(t *testing.T) {
	for name, actor := range map[string]Actor{
		"pending":    {AccountID: lan, Role: "member", Status: "pending_activation"},
		"suspended":  {AccountID: lan, Role: "member", Status: "suspended"},
		"business":   {AccountID: lan, Role: "business", Status: "active"},
		"admin":      {AccountID: lan, Role: "admin", Status: "active"},
		"no account": {Role: "member", Status: "active"},
	} {
		t.Run(name, func(t *testing.T) {
			store := &momentStoreStub{}
			// A malformed key and invalid content must not be reported first.
			_, err := publisher(store).Publish(context.Background(), actor, PublishRequest{Key: "short", Document: []byte(`{`)})
			if !errors.Is(err, ErrAccessDenied) {
				t.Fatalf("error = %v, want ErrAccessDenied", err)
			}
			if len(store.finds)+len(store.publishes) != 0 {
				t.Fatal("the store was used for an ineligible account")
			}
		})
	}
}

func TestPublishRefusesAMalformedKeyBeforeTheStoreIsUsed(t *testing.T) {
	for _, key := range []string{"", "short", strings.Repeat("k", 129), "has spaces in the key 1234", "has/slash/in/the/key/1234"} {
		store := &momentStoreStub{}
		_, err := publisher(store).Publish(context.Background(), lanActor, PublishRequest{Key: key, Document: []byte(breakfast)})
		if !errors.Is(err, ErrInvalidIdempotencyKey) {
			t.Errorf("key %q: error = %v, want ErrInvalidIdempotencyKey", key, err)
		}
		if len(store.finds)+len(store.publishes) != 0 {
			t.Errorf("key %q: the store was used", key)
		}
	}
}

func TestPublishRejectsInvalidContentAndBindsNothing(t *testing.T) {
	store := &momentStoreStub{}
	_, err := publisher(store).Publish(context.Background(), lanActor, PublishRequest{Key: validKey, Document: []byte(`{"type":"doc","content":[{"type":"image"}]}`)})
	var invalid *InvalidContentError
	if !errors.As(err, &invalid) {
		t.Fatalf("error = %v, want InvalidContentError", err)
	}
	if want := []FieldError{{Pointer: "/content/content/0", Code: CodeInvalid}}; !reflect.DeepEqual(invalid.Fields, want) {
		t.Fatalf("fields = %+v, want %+v", invalid.Fields, want)
	}
	if len(store.publishes) != 0 {
		t.Fatal("a rejected request reached the store's write")
	}
}

func TestPublishReplaysAnAcceptedMomentAsItIsNow(t *testing.T) {
	store := &momentStoreStub{found: true, bound: BoundMoment{Digest: digestOfDocument(t, breakfast), Post: visiblePost("post-1")}}
	// The same content with its keys in another order is the same request.
	reordered := `{"content":[{"content":[{"text":"Bánh mì at dawn in District 1","type":"text"}],"type":"paragraph"}],"type":"doc"}`
	outcome, err := publisher(store).Publish(context.Background(), lanActor, PublishRequest{Key: validKey, Document: []byte(reordered)})
	if err != nil {
		t.Fatal(err)
	}
	if !outcome.Replayed || outcome.Post.ID != "post-1" {
		t.Fatalf("outcome = %+v, want a replay of post-1", outcome)
	}
	if len(store.publishes) != 0 {
		t.Fatal("a replay wrote to the store")
	}
	if want := []string{lan + "/" + validKey}; !reflect.DeepEqual(store.finds, want) {
		t.Fatalf("lookups = %v, want %v: the key is scoped to the actor", store.finds, want)
	}
}

func TestPublishReplayOfAMomentThatIsNoLongerVisibleIsNotFound(t *testing.T) {
	store := &momentStoreStub{found: true, bound: BoundMoment{Digest: digestOfDocument(t, breakfast)}}
	_, err := publisher(store).Publish(context.Background(), lanActor, PublishRequest{Key: validKey, Document: []byte(breakfast)})
	if !errors.Is(err, ErrPostNotFound) {
		t.Fatalf("error = %v, want ErrPostNotFound", err)
	}
	if len(store.publishes) != 0 {
		t.Fatal("a replay created a moment")
	}
}

func TestPublishReusedKeyWithDifferentContentIsAConflictBeforeContentIsChecked(t *testing.T) {
	for name, document := range map[string]string{
		"different valid content": otherDoc,
		"invalid content":         `{"type":"doc","content":[{"type":"image"}]}`,
		"empty content":           `{"type":"doc","content":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			store := &momentStoreStub{found: true, bound: BoundMoment{Digest: digestOfDocument(t, breakfast), Post: visiblePost("post-1")}}
			_, err := publisher(store).Publish(context.Background(), lanActor, PublishRequest{Key: validKey, Document: []byte(document)})
			if !errors.Is(err, ErrIdempotencyKeyReused) {
				t.Fatalf("error = %v, want ErrIdempotencyKeyReused", err)
			}
			if len(store.publishes) != 0 {
				t.Fatal("a conflicting request wrote to the store")
			}
		})
	}
}

func TestPublishResolvesALostRaceByTheMomentThatWon(t *testing.T) {
	t.Run("same content replays", func(t *testing.T) {
		store := &momentStoreStub{published: BoundMoment{Digest: digestOfDocument(t, breakfast), Post: visiblePost("post-1")}}
		outcome, err := publisher(store).Publish(context.Background(), lanActor, PublishRequest{Key: validKey, Document: []byte(breakfast)})
		if err != nil || !outcome.Replayed || outcome.Post.ID != "post-1" {
			t.Fatalf("outcome = %+v, err = %v, want a replay of the winner", outcome, err)
		}
	})
	t.Run("different content conflicts", func(t *testing.T) {
		store := &momentStoreStub{published: BoundMoment{Digest: digestOfDocument(t, otherDoc), Post: visiblePost("post-1")}}
		_, err := publisher(store).Publish(context.Background(), lanActor, PublishRequest{Key: validKey, Document: []byte(breakfast)})
		if !errors.Is(err, ErrIdempotencyKeyReused) {
			t.Fatalf("error = %v, want ErrIdempotencyKeyReused", err)
		}
	})
	t.Run("a winner already withdrawn is not found", func(t *testing.T) {
		store := &momentStoreStub{published: BoundMoment{Digest: digestOfDocument(t, breakfast)}}
		_, err := publisher(store).Publish(context.Background(), lanActor, PublishRequest{Key: validKey, Document: []byte(breakfast)})
		if !errors.Is(err, ErrPostNotFound) {
			t.Fatalf("error = %v, want ErrPostNotFound", err)
		}
	})
}

func TestPublishPassesStoreFailuresThrough(t *testing.T) {
	boom := errors.New("database unavailable")
	for name, store := range map[string]*momentStoreStub{
		"lookup":  {findErr: boom},
		"publish": {publishErr: boom},
	} {
		if _, err := publisher(store).Publish(context.Background(), lanActor, PublishRequest{Key: validKey, Document: []byte(breakfast)}); !errors.Is(err, boom) {
			t.Errorf("%s: error = %v, want the store's failure", name, err)
		}
	}
	store := &momentStoreStub{publishErr: ErrAccessDenied}
	if _, err := publisher(store).Publish(context.Background(), lanActor, PublishRequest{Key: validKey, Document: []byte(breakfast)}); !errors.Is(err, ErrAccessDenied) {
		t.Errorf("an account suspended during the request: error = %v, want ErrAccessDenied", err)
	}
}

func TestValidIdempotencyKey(t *testing.T) {
	for key, want := range map[string]bool{
		validKey:                   true,
		strings.Repeat("a", 16):    true,
		strings.Repeat("A_-9", 32): true,
		strings.Repeat("a", 15):    false,
		strings.Repeat("a", 129):   false,
		"":                         false,
		"abcdefghijklmnop\n":       false,
		"abcdefghijklmnó1234":      false,
	} {
		if got := ValidIdempotencyKey(key); got != want {
			t.Errorf("ValidIdempotencyKey(%q) = %t, want %t", key, got, want)
		}
	}
}

// A request whose body the transport layer rejected is still checked against
// its key first: a bound key is a conflict, an unbound one is an invalid
// request, and neither reaches the store's write.
func TestPublishChecksTheKeyBeforeARejectedBody(t *testing.T) {
	rejected := PublishRequest{Key: validKey, BodyRejected: true}
	t.Run("a bound key conflicts", func(t *testing.T) {
		store := &momentStoreStub{found: true, bound: BoundMoment{Digest: digestOfDocument(t, breakfast), Post: visiblePost("post-1")}}
		_, err := publisher(store).Publish(context.Background(), lanActor, rejected)
		if !errors.Is(err, ErrIdempotencyKeyReused) {
			t.Fatalf("error = %v, want ErrIdempotencyKeyReused", err)
		}
		if len(store.publishes) != 0 {
			t.Fatal("a rejected body wrote to the store")
		}
	})
	t.Run("an unbound key is an invalid request", func(t *testing.T) {
		store := &momentStoreStub{}
		_, err := publisher(store).Publish(context.Background(), lanActor, rejected)
		if !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("error = %v, want ErrInvalidRequest", err)
		}
		if len(store.publishes) != 0 {
			t.Fatal("a rejected body wrote to the store")
		}
	})
	t.Run("a valid document does not rescue a rejected body", func(t *testing.T) {
		store := &momentStoreStub{created: true, published: BoundMoment{Post: visiblePost("post-1")}}
		_, err := publisher(store).Publish(context.Background(), lanActor, PublishRequest{Key: validKey, Document: []byte(breakfast), BodyRejected: true})
		if !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("error = %v, want ErrInvalidRequest", err)
		}
		if len(store.publishes) != 0 {
			t.Fatal("a rejected body wrote to the store")
		}
	})
	t.Run("access and the key's shape still come first", func(t *testing.T) {
		store := &momentStoreStub{}
		pending := Actor{AccountID: lan, Role: "member", Status: "pending_activation"}
		if _, err := publisher(store).Publish(context.Background(), pending, rejected); !errors.Is(err, ErrAccessDenied) {
			t.Errorf("error = %v, want ErrAccessDenied", err)
		}
		if _, err := publisher(store).Publish(context.Background(), lanActor, PublishRequest{Key: "short", BodyRejected: true}); !errors.Is(err, ErrInvalidIdempotencyKey) {
			t.Errorf("error = %v, want ErrInvalidIdempotencyKey", err)
		}
	})
}
