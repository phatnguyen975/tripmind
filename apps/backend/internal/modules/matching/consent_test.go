package matching_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

type fakeConsentStore struct {
	state       matching.ConsentState
	err         error
	optInCalls  int
	optOutCalls int
}

func (f *fakeConsentStore) ReadConsent(_ context.Context, _ string) (matching.AccountConsentRecord, error) {
	if f.err != nil {
		return matching.AccountConsentRecord{}, f.err
	}
	return matching.AccountConsentRecord{
		Role:         "member",
		Status:       "active",
		OptedInAt:    f.state.OptedInAt,
		HasInterests: f.state.HasInterests,
	}, nil
}

func (f *fakeConsentStore) OptIn(_ context.Context, _ string) (matching.ConsentState, error) {
	f.optInCalls++
	if f.err != nil {
		return matching.ConsentState{}, f.err
	}
	if !f.state.HasInterests && !f.state.OptedIn {
		return matching.ConsentState{}, matching.ErrInterestsRequired
	}
	if !f.state.OptedIn {
		now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		f.state.OptedIn = true
		f.state.OptedInAt = &now
	}
	return f.state, nil
}

func (f *fakeConsentStore) OptOut(_ context.Context, _ string) (matching.ConsentState, error) {
	f.optOutCalls++
	if f.err != nil {
		return matching.ConsentState{}, f.err
	}
	f.state.OptedIn = false
	f.state.OptedInAt = nil
	return f.state, nil
}

func TestConsentService(t *testing.T) {
	t.Run("read consent returns current state", func(t *testing.T) {
		store := &fakeConsentStore{state: matching.ConsentState{HasInterests: true}}
		svc := matching.ConsentService{Store: store}
		got, err := svc.Get(context.Background(), matching.Actor{AccountID: "m1", Role: "member", Status: "active"})
		if err != nil {
			t.Fatalf("Get failed: %v", err)
		}
		if got.OptedIn || got.OptedInAt != nil || !got.HasInterests {
			t.Fatalf("unexpected consent state: %+v", got)
		}
	})

	t.Run("opt-in rejects non-member or suspended actor without touching store", func(t *testing.T) {
		for _, actor := range []matching.Actor{
			{AccountID: "b1", Role: "business", Status: "active"},
			{AccountID: "a1", Role: "admin", Status: "active"},
			{AccountID: "m1", Role: "member", Status: "suspended"},
			{AccountID: "m2", Role: "member", Status: "pending_activation"},
		} {
			store := &fakeConsentStore{state: matching.ConsentState{HasInterests: true}}
			svc := matching.ConsentService{Store: store}
			if _, err := svc.OptIn(context.Background(), actor); !errors.Is(err, matching.ErrAccessDenied) {
				t.Fatalf("actor %+v: got err %v; want ErrAccessDenied", actor, err)
			}
			if store.optInCalls != 0 {
				t.Fatalf("expected 0 store calls for %+v", actor)
			}
		}
	})

	t.Run("opt-in without interests returns ErrInterestsRequired", func(t *testing.T) {
		store := &fakeConsentStore{state: matching.ConsentState{HasInterests: false}}
		svc := matching.ConsentService{Store: store}
		if _, err := svc.OptIn(context.Background(), matching.Actor{AccountID: "m1", Role: "member", Status: "active"}); !errors.Is(err, matching.ErrInterestsRequired) {
			t.Fatalf("got err %v; want ErrInterestsRequired", err)
		}
	})

	t.Run("opt-in and opt-out are idempotent and preserve original optedInAt", func(t *testing.T) {
		store := &fakeConsentStore{state: matching.ConsentState{HasInterests: true}}
		svc := matching.ConsentService{Store: store}
		actor := matching.Actor{AccountID: "m1", Role: "member", Status: "active"}

		first, err := svc.OptIn(context.Background(), actor)
		if err != nil {
			t.Fatalf("first OptIn failed: %v", err)
		}
		second, err := svc.OptIn(context.Background(), actor)
		if err != nil {
			t.Fatalf("second OptIn failed: %v", err)
		}
		if !second.OptedIn || second.OptedInAt == nil || !second.OptedInAt.Equal(*first.OptedInAt) {
			t.Fatalf("repeated OptIn did not preserve optedInAt: first=%+v second=%+v", first, second)
		}

		out1, err := svc.OptOut(context.Background(), actor)
		if err != nil {
			t.Fatalf("first OptOut failed: %v", err)
		}
		out2, err := svc.OptOut(context.Background(), actor)
		if err != nil {
			t.Fatalf("second OptOut failed: %v", err)
		}
		if out1.OptedIn || out1.OptedInAt != nil || out2.OptedIn || out2.OptedInAt != nil {
			t.Fatalf("unexpected OptOut states: out1=%+v out2=%+v", out1, out2)
		}
	})
}
