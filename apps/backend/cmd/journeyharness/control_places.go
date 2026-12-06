package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap/importer"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

// 1x1 transparent PNG.
var pngPixel, _ = base64.StdEncoding.DecodeString(
	"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=",
)

type mediaStub struct {
	mu       sync.RWMutex
	failures map[string]int
}

func newMediaStub() *mediaStub {
	return &mediaStub{failures: make(map[string]int)}
}

func (m *mediaStub) SetFailure(objectKey string, status int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := strings.TrimPrefix(objectKey, "/")
	if status <= 0 {
		delete(m.failures, key)
		return
	}
	m.failures[key] = status
}

func (m *mediaStub) ClearFailures() {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.failures)
}

func (m *mediaStub) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/")
		m.mu.RLock()
		status, fail := m.failures[key]
		m.mu.RUnlock()
		if fail {
			w.WriteHeader(status)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=60")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(pngPixel)
	})
}

func seedHcmR1(ctx context.Context, dsn string) error {
	checkedRoot := filepath.Join("..", "..", "data", "checked-data")
	reviewDir, err := os.MkdirTemp("", "tripmind-journey-review-*")
	if err != nil {
		return fmt.Errorf("create temp review dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(reviewDir) }()

	if err := writeSyntheticReviewFiles(checkedRoot, "hcm-r1", reviewDir); err != nil {
		return err
	}

	r, err := dataimport.LoadChecked(
		checkedRoot,
		"hcm-r1",
		filepath.Join(reviewDir, "price-evidence.json"),
		filepath.Join(reviewDir, "holiday-hours.json"),
	)
	if err != nil {
		return fmt.Errorf("load hcm-r1: %w", err)
	}
	if err := r.CheckHolidayDates(nil); err != nil {
		return fmt.Errorf("check hcm-r1 holiday dates: %w", err)
	}
	if err := importer.Publish(ctx, config.PostgreSQLConfig{DSN: dsn}, nil, &r, dataimport.ImageEntries(r.Version, r.Places)); err != nil {
		return fmt.Errorf("publish hcm-r1: %w", err)
	}
	return nil
}

func writeSyntheticReviewFiles(checkedRoot, version, dir string) error {
	raw, err := os.ReadFile(filepath.Join(checkedRoot, "hcm-r1", "menu_items.json"))
	if err != nil {
		return fmt.Errorf("read menu_items.json: %w", err)
	}
	var items []struct {
		ID string `json:"item_id"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return fmt.Errorf("parse menu_items.json: %w", err)
	}
	type evidence struct {
		SourceFile string `json:"source_file"`
		SourceID   string `json:"source_id"`
		Reason     string `json:"reason"`
	}
	type optionReview struct {
		ItemID   string   `json:"item_id"`
		Effect   string   `json:"visit_price_effect"`
		Evidence evidence `json:"evidence"`
	}
	options := make([]optionReview, 0, len(items))
	for _, item := range items {
		options = append(options, optionReview{
			ItemID: item.ID,
			Effect: "unresolved",
			Evidence: evidence{
				SourceFile: "menu_items.json",
				SourceID:   item.ID,
				Reason:     "Derived for the journey harness",
			},
		})
	}
	pe, err := json.Marshal(map[string]any{
		"version":        version,
		"default_visits": []any{},
		"options":        options,
	})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "price-evidence.json"), pe, 0o600); err != nil {
		return fmt.Errorf("write price-evidence.json: %w", err)
	}
	hh, err := json.Marshal(map[string]any{
		"version":   version,
		"overrides": []any{},
	})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "holiday-hours.json"), hh, 0o600); err != nil {
		return fmt.Errorf("write holiday-hours.json: %w", err)
	}
	return nil
}

func activateHcmR2(ctx context.Context, pool *pgxpool.Pool, dsn string) error {
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM checked_releases WHERE version = 'hcm-r2')`).Scan(&exists); err != nil {
		return err
	}
	if exists {
		tx, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `UPDATE checked_releases SET is_active = false WHERE is_active`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE checked_releases SET is_active = true WHERE version = 'hcm-r2'`); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}

	checkedRoot := filepath.Join("..", "..", "data", "checked-data")
	reviewDir, err := os.MkdirTemp("", "tripmind-journey-r2-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(reviewDir) }()
	if err := writeSyntheticReviewFiles(checkedRoot, "hcm-r1", reviewDir); err != nil {
		return err
	}
	r, err := dataimport.LoadChecked(
		checkedRoot,
		"hcm-r1",
		filepath.Join(reviewDir, "price-evidence.json"),
		filepath.Join(reviewDir, "holiday-hours.json"),
	)
	if err != nil {
		return err
	}
	r.Version = "hcm-r2"
	return importer.Publish(ctx, config.PostgreSQLConfig{DSN: dsn}, nil, &r, dataimport.ImageEntries(r.Version, r.Places))
}

func registerPlaceControlRoutes(mux *http.ServeMux, pool *pgxpool.Pool, dsn string, media *mediaStub) {
	mux.HandleFunc("POST /places/restore-hcm-r1", func(w http.ResponseWriter, r *http.Request) {
		media.ClearFailures()
		tx, err := pool.Begin(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer func() { _ = tx.Rollback(r.Context()) }()
		if _, err := tx.Exec(r.Context(), `UPDATE checked_releases SET is_active = false WHERE is_active`); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if _, err := tx.Exec(r.Context(), `UPDATE checked_releases SET is_active = true WHERE version = 'hcm-r1'`); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /places/activate-hcm-r2", func(w http.ResponseWriter, r *http.Request) {
		if err := activateHcmR2(r.Context(), pool, dsn); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /places/deactivate-releases", func(w http.ResponseWriter, r *http.Request) {
		if _, err := pool.Exec(r.Context(), `UPDATE checked_releases SET is_active = false`); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /places/media-failure", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ObjectKey string `json:"objectKey"`
			Status    int    `json:"status"`
			Clear     bool   `json:"clear"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if req.Clear {
			media.ClearFailures()
		} else {
			media.SetFailure(req.ObjectKey, req.Status)
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
