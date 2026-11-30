package media

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

func TestCommonsURL(t *testing.T) {
	got, err := sourceURL(t.Context(), "https://commons.wikimedia.org/wiki/File:War_Remnants_Museum.jpg")
	if err != nil || !strings.HasPrefix(got, "https://upload.wikimedia.org/wikipedia/commons/") || !strings.HasSuffix(got, "/War_Remnants_Museum.jpg") {
		t.Fatalf("unexpected URL %q, %v", got, err)
	}
	for _, page := range []string{"http://commons.wikimedia.org/wiki/File:Example.jpg", "https://commons.wikimedia.org/wiki/Category:Example", "https://example.test/"} {
		if _, err := sourceURL(t.Context(), page); err == nil {
			t.Fatalf("accepted %s", page)
		}
	}
}

func TestVerifyRequiresMatchingPublishedBytes(t *testing.T) {
	file := []byte{0xff, 0xd8, 0xff}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bucket/photo.jpg" {
			http.NotFound(w, r)
			return
		}
		if _, err := w.Write(file); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	dir := t.TempDir()
	cfg := config.R2Config{Endpoint: server.URL, PublicBaseURL: server.URL + "/bucket"}
	images := []dataimport.StoredImage{{Key: "photo.jpg", Source: dataimport.Image{License: "CC BY-SA 4.0"}}}
	if !LocalPreview(cfg) {
		t.Fatal("loopback endpoints should support preview")
	}
	if _, err := Verify(t.Context(), cfg, dir, images, false); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing local image error, got %v", err)
	}
	path := filepath.Join(dir, "photo.jpg")
	if err := os.WriteFile(path, append(append([]byte{}, file...), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(t.Context(), cfg, dir, images, false); err == nil || !strings.Contains(err.Error(), "differs") {
		t.Fatalf("expected a content mismatch, got %v", err)
	}
	if err := os.WriteFile(path, file, 0o600); err != nil {
		t.Fatal(err)
	}
	verified, err := Verify(t.Context(), cfg, dir, images, false)
	if err != nil || len(verified) != 1 || len(verified[0].SHA256) != 64 {
		t.Fatalf("expected one verified image, got %v", err)
	}
	images[0].Source.License = "CC BY NC 4.0"
	if _, err := Verify(t.Context(), cfg, dir, images, false); err == nil || !strings.Contains(err.Error(), "rights") {
		t.Fatalf("expected an unapproved license error, got %v", err)
	}
}

func TestImageRead(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/limit" {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		if _, err := w.Write([]byte{0xff, 0xd8, 0xff}); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	body, err := readURL(t.Context(), server.Client(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if kind, err := imageType(body); err != nil || kind != "image/jpeg" {
		t.Fatalf("%q %v", kind, err)
	}
	if _, err := imageType([]byte("<html>")); err == nil {
		t.Fatal("accepted HTML")
	}
	if _, err := readURL(t.Context(), server.Client(), server.URL+"/limit"); err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatal("expected a rate-limit error")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := readURL(ctx, server.Client(), server.URL); err == nil {
		t.Fatal("accepted a canceled request")
	}
}

func TestReadSourceRetriesOnce(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusTooManyRequests} {
		attempts := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			attempts++
			w.Header().Set("Retry-After", "0")
			if attempts == 1 {
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			w.WriteHeader(status)
		}))
		_, err := readSource(t.Context(), server.Client(), server.URL)
		server.Close()
		if (err != nil) != (status == http.StatusTooManyRequests) || attempts != 2 {
			t.Fatalf("status %d: attempts=%d err=%v", status, attempts, err)
		}
	}
}
