package publishing

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"
)

// feedStoreStub records calls and returns what the test sets.
type feedStoreStub struct {
	posts []Post
	err   error

	calls []feedCall
}

type feedCall struct {
	viewer string
	after  *FeedPosition
	limit  int
}

func (s *feedStoreStub) ListVisiblePosts(_ context.Context, viewer string, after *FeedPosition, limit int) ([]Post, error) {
	s.calls = append(s.calls, feedCall{viewer, after, limit})
	return s.posts, s.err
}

// feedPosts are n posts in feed order, one minute apart, newest first.
func feedPosts(n int) []Post {
	newest := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	posts := make([]Post, n)
	for i := range posts {
		posts[i] = Post{
			ID:          fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1),
			Kind:        KindMoment,
			PublishedAt: newest.Add(-time.Duration(i) * time.Minute),
		}
	}
	return posts
}

func ids(posts []Post) []string {
	out := make([]string, len(posts))
	for i, post := range posts {
		out[i] = post.ID
	}
	return out
}

func TestFeedListReturnsAPageAndAsksForOneMore(t *testing.T) {
	store := &feedStoreStub{posts: feedPosts(4)}
	page, err := FeedReader{Store: store}.List(context.Background(), &Actor{AccountID: minh, Role: "member", Status: "active"}, FeedQuery{Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	// The extra post says another page follows and is not returned.
	if want := ids(feedPosts(3)); !reflect.DeepEqual(ids(page.Items), want) {
		t.Fatalf("items = %v, want %v", ids(page.Items), want)
	}
	last := feedPosts(3)[2]
	if want := EncodeFeedCursor(FeedPosition{PublishedAt: last.PublishedAt, PostID: last.ID}); page.NextCursor != want {
		t.Fatalf("nextCursor = %q, want the cursor of the last returned post %q", page.NextCursor, want)
	}
	if want := []feedCall{{minh, nil, 4}}; !reflect.DeepEqual(store.calls, want) {
		t.Fatalf("store calls = %+v, want %+v", store.calls, want)
	}
}

func TestFeedListHasNoCursorOnTheLastPage(t *testing.T) {
	for name, n := range map[string]int{"fewer than the limit": 2, "exactly the limit": 3} {
		t.Run(name, func(t *testing.T) {
			page, err := FeedReader{Store: &feedStoreStub{posts: feedPosts(n)}}.List(context.Background(), nil, FeedQuery{Limit: 3})
			if err != nil {
				t.Fatal(err)
			}
			if len(page.Items) != n || page.NextCursor != "" {
				t.Fatalf("page = %d items, cursor %q; want %d items and no cursor", len(page.Items), page.NextCursor, n)
			}
		})
	}
}

func TestFeedListOfAnEmptyFeedIsAnEmptyPage(t *testing.T) {
	page, err := FeedReader{Store: &feedStoreStub{}}.List(context.Background(), nil, FeedQuery{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if page.Items == nil || len(page.Items) != 0 || page.NextCursor != "" {
		t.Fatalf("page = %+v, want an empty, non-nil list and no cursor", page)
	}
}

// A signed-out reader reaches the store without a viewer; a cursor becomes the
// position the store starts after.
func TestFeedListPassesNoViewerAndTheDecodedPosition(t *testing.T) {
	position := FeedPosition{PublishedAt: time.Date(2026, 12, 9, 2, 0, 0, 123456000, time.UTC), PostID: postID}
	store := &feedStoreStub{}
	if _, err := (FeedReader{Store: store}).List(context.Background(), nil, FeedQuery{Limit: 10, Cursor: EncodeFeedCursor(position)}); err != nil {
		t.Fatal(err)
	}
	want := []feedCall{{"", &position, 11}}
	if len(store.calls) != 1 || store.calls[0].viewer != "" || store.calls[0].limit != 11 ||
		store.calls[0].after == nil || !store.calls[0].after.PublishedAt.Equal(position.PublishedAt) || store.calls[0].after.PostID != postID {
		t.Fatalf("store calls = %+v, want %+v", store.calls, want)
	}
}

func TestFeedListRejectsABadQueryBeforeTheStore(t *testing.T) {
	for name, query := range map[string]FeedQuery{
		"limit zero":         {Limit: 0},
		"negative limit":     {Limit: -1},
		"limit over the max": {Limit: MaxFeedLimit + 1},
		"malformed cursor":   {Limit: 10, Cursor: "not-a-cursor"},
		"another list":       {Limit: 10, Cursor: cursorOf(`{"l":"comments","t":"2026-12-09T02:00:00Z","p":"` + postID + `"}`)},
	} {
		t.Run(name, func(t *testing.T) {
			store := &feedStoreStub{posts: feedPosts(2)}
			_, err := FeedReader{Store: store}.List(context.Background(), nil, query)
			if !errors.Is(err, ErrInvalidFeedQuery) {
				t.Fatalf("error = %v, want ErrInvalidFeedQuery", err)
			}
			if len(store.calls) != 0 {
				t.Fatal("the store was asked for an invalid query")
			}
		})
	}
}

func TestFeedListAcceptsTheLimitBounds(t *testing.T) {
	for _, limit := range []int{MinFeedLimit, DefaultFeedLimit, MaxFeedLimit} {
		store := &feedStoreStub{}
		if _, err := (FeedReader{Store: store}).List(context.Background(), nil, FeedQuery{Limit: limit}); err != nil {
			t.Fatalf("limit %d: %v", limit, err)
		}
		if len(store.calls) != 1 || store.calls[0].limit != limit+1 {
			t.Fatalf("limit %d: store calls = %+v, want one call for %d", limit, store.calls, limit+1)
		}
	}
}

func TestFeedListPassesStoreFailuresThrough(t *testing.T) {
	boom := errors.New("connection refused")
	_, err := FeedReader{Store: &feedStoreStub{err: boom}}.List(context.Background(), nil, FeedQuery{Limit: 10})
	if !errors.Is(err, boom) || errors.Is(err, ErrInvalidFeedQuery) {
		t.Fatalf("error = %v, want the store failure", err)
	}
}

func TestFeedListWithoutAStoreFails(t *testing.T) {
	_, err := FeedReader{}.List(context.Background(), nil, FeedQuery{Limit: 10})
	if !errors.Is(err, errStoreNotConfigured) {
		t.Fatalf("error = %v, want errStoreNotConfigured", err)
	}
}
