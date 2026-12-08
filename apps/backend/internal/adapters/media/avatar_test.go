package media

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
)

var (
	validPNG  = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0x00, 0x00, 0x00, 0x0d}
	validJPEG = []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01}
	validWebP = []byte{'R', 'I', 'F', 'F', 0x24, 0x00, 0x00, 0x00, 'W', 'E', 'B', 'P', 'V', 'P', '8', ' '}
)

func TestValidateBusinessAvatar(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		contentType string
		data        []byte
		wantMIME    string
		wantExt     string
		wantErr     error
	}{
		{name: "png", contentType: "image/png", data: validPNG, wantMIME: "image/png", wantExt: "png"},
		{name: "jpeg", contentType: "image/jpeg", data: validJPEG, wantMIME: "image/jpeg", wantExt: "jpg"},
		{name: "webp", contentType: "image/webp", data: validWebP, wantMIME: "image/webp", wantExt: "webp"},
		{name: "svg rejected", contentType: "image/svg+xml", data: []byte("<svg></svg>"), wantErr: ErrInvalidAvatarFormat},
		{name: "mime mismatch rejected", contentType: "image/jpeg", data: validPNG, wantErr: ErrInvalidAvatarFormat},
		{name: "oversized rejected", contentType: "image/png", data: make([]byte, MaxBusinessAvatarBytes+1), wantErr: ErrAvatarTooLarge},
		{name: "empty rejected", contentType: "image/png", data: nil, wantErr: ErrInvalidAvatarFormat},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			mime, ext, err := ValidateBusinessAvatar(tc.contentType, tc.data)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got err %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if mime != tc.wantMIME || ext != tc.wantExt {
				t.Fatalf("got (%s, %s), want (%s, %s)", mime, ext, tc.wantMIME, tc.wantExt)
			}
		})
	}
}

func TestAvatarStoreUploadAndDelete(t *testing.T) {
	t.Parallel()

	var putCalled atomic.Int32
	var deleteCalled atomic.Int32
	var lastMethod string
	var lastPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastMethod = r.Method
		lastPath = r.URL.Path
		switch r.Method {
		case http.MethodPut:
			putCalled.Add(1)
			w.WriteHeader(http.StatusOK)
		case http.MethodDelete:
			deleteCalled.Add(1)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	store, err := NewAvatarStore(config.R2Config{
		Endpoint:        srv.URL,
		Bucket:          "tripmind-media",
		AccessKeyID:     "test-key",
		SecretAccessKey: "test-secret",
		PublicBaseURL:   "https://media.example.test",
	})
	if err != nil {
		t.Fatalf("NewAvatarStore: %v", err)
	}

	accountID := uuid.MustParse("7f3c8e91-4b2a-4d1c-9e52-8a6b3d4c5e10")
	publicURL, objectKey, err := store.UploadBusinessAvatar(context.Background(), accountID, "image/png", validPNG)
	if err != nil {
		t.Fatalf("UploadBusinessAvatar: %v", err)
	}
	if putCalled.Load() != 1 || lastMethod != http.MethodPut {
		t.Fatalf("expected 1 PUT call, got %d (%s)", putCalled.Load(), lastMethod)
	}
	if !strings.HasPrefix(objectKey, "avatars/"+accountID.String()+"-") || !strings.HasSuffix(objectKey, ".png") {
		t.Fatalf("unexpected objectKey: %s", objectKey)
	}
	if publicURL != "https://media.example.test/"+objectKey {
		t.Fatalf("unexpected publicURL: %s", publicURL)
	}
	if !strings.Contains(lastPath, objectKey) {
		t.Fatalf("expected request path %s to contain %s", lastPath, objectKey)
	}

	if err := store.DeleteObject(context.Background(), objectKey); err != nil {
		t.Fatalf("DeleteObject: %v", err)
	}
	if deleteCalled.Load() != 1 {
		t.Fatalf("expected 1 DELETE call, got %d", deleteCalled.Load())
	}
}

func TestAvatarStoreUploadUnavailableOnServerError(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	store, err := NewAvatarStore(config.R2Config{
		Endpoint:        srv.URL,
		Bucket:          "tripmind-media",
		AccessKeyID:     "test-key",
		SecretAccessKey: "test-secret",
		PublicBaseURL:   "https://media.example.test",
	})
	if err != nil {
		t.Fatalf("NewAvatarStore: %v", err)
	}

	_, _, err = store.UploadBusinessAvatar(context.Background(), uuid.New(), "image/png", validPNG)
	if !errors.Is(err, ErrAvatarUploadUnavailable) {
		t.Fatalf("got err %v, want ErrAvatarUploadUnavailable", err)
	}
}
