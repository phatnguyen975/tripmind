// Package places owns public discovery of checked places: resolving the active
// checked release and reading values from it. It knows nothing about HTTP or
// PostgreSQL; storage is reached through the ports declared here.
package places

import (
	"context"
	"errors"
	"fmt"
)

// ErrUnavailable reports that no checked release is active, so places cannot
// be served. It differs from a search that matches nothing.
var ErrUnavailable = errors.New("no checked release is active")

// Release identifies the checked release one response is built from.
type Release struct {
	ID      string
	Version string
}

// ReleaseStore resolves the active checked release.
type ReleaseStore interface {
	// ActiveRelease returns the active release, or ErrUnavailable when none
	// has ever been published or none is currently active.
	ActiveRelease(ctx context.Context) (Release, error)
}

// ResolveActiveRelease resolves the active release for one request. An
// operation calls it once and scopes every later read by the returned release,
// so one response never mixes releases. Place details reuse it.
func ResolveActiveRelease(ctx context.Context, store ReleaseStore) (Release, error) {
	release, err := store.ActiveRelease(ctx)
	if err != nil {
		if errors.Is(err, ErrUnavailable) {
			return Release{}, ErrUnavailable
		}
		return Release{}, fmt.Errorf("resolve active release: %w", err)
	}
	if release.ID == "" || release.Version == "" {
		return Release{}, ErrUnavailable
	}
	return release, nil
}
