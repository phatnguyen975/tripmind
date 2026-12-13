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

func TestValidatePromotionImages(t *testing.T) {
	t.Run("accepts 0 to 4 valid JPEG, PNG, and WebP images", func(t *testing.T) {
		if got, err := ValidatePromotionImages(nil); err != nil || len(got) != 0 {
			t.Fatalf("empty = (%d, %v); want (0, nil)", len(got), err)
		}
		inputs := []PromotionImageInput{
			{ContentType: "image/jpeg", Data: validJPEG},
			{ContentType: "image/png", Data: validPNG},
			{ContentType: "image/webp", Data: validWebP},
			{ContentType: "application/octet-stream", Data: validJPEG},
		}
		got, err := ValidatePromotionImages(inputs)
		if err != nil {
			t.Fatalf("valid 4 images: %v", err)
		}
		if len(got) != 4 || got[0].Ext != "jpg" || got[1].Ext != "png" || got[2].Ext != "webp" {
			t.Fatalf("unexpected validated images: %+v", got)
		}
	})

	t.Run("rejects more than 4 images", func(t *testing.T) {
		inputs := make([]PromotionImageInput, 5)
		for i := range inputs {
			inputs[i] = PromotionImageInput{ContentType: "image/jpeg", Data: validJPEG}
		}
		_, err := ValidatePromotionImages(inputs)
		if !errors.Is(err, ErrTooManyPromotionImages) {
			t.Fatalf("err = %v; want ErrTooManyPromotionImages", err)
		}
	})

	t.Run("rejects image exceeding 2 MiB", func(t *testing.T) {
		oversized := make([]byte, MaxPromotionImageBytes+1)
		copy(oversized, validPNG)
		_, err := ValidatePromotionImages([]PromotionImageInput{{ContentType: "image/png", Data: oversized}})
		if !errors.Is(err, ErrPromotionImageTooLarge) {
			t.Fatalf("err = %v; want ErrPromotionImageTooLarge", err)
		}
	})

	t.Run("rejects spoofed or unsupported image bytes", func(t *testing.T) {
		cases := []PromotionImageInput{
			{ContentType: "image/jpeg", Data: nil},
			{ContentType: "image/jpeg", Data: []byte("<html>not an image</html>")},
			{ContentType: "image/png", Data: validJPEG},
			{ContentType: "image/gif", Data: []byte("GIF89a\x01\x00\x01\x00\x80\x00\x00\xff\xff\xff\x00\x00\x00!\xf9\x04\x01\x00\x00\x00\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;")},
		}
		for i, tc := range cases {
			_, err := ValidatePromotionImages([]PromotionImageInput{tc})
			if !errors.Is(err, ErrInvalidPromotionImageFormat) {
				t.Fatalf("case %d: err = %v; want ErrInvalidPromotionImageFormat", i, err)
			}
		}
	})
}

func TestPromotionStoreUploadAndCleanup(t *testing.T) {
	t.Run("nil store returns unavailable", func(t *testing.T) {
		var store *PromotionStore
		_, err := store.UploadPromotionImages(context.Background(), uuid.New(), []ValidatedPromotionImage{
			{ContentType: "image/jpeg", Ext: "jpg", Data: validJPEG},
		})
		if !errors.Is(err, ErrPromotionMediaUnavailable) {
			t.Fatalf("err = %v; want ErrPromotionMediaUnavailable", err)
		}
	})

	t.Run("uploads images and cleans up on DeleteObjects", func(t *testing.T) {
		var puts, deletes atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodPut:
				puts.Add(1)
				w.WriteHeader(http.StatusOK)
			case http.MethodDelete:
				deletes.Add(1)
				w.WriteHeader(http.StatusNoContent)
			default:
				w.WriteHeader(http.StatusMethodNotAllowed)
			}
		}))
		defer srv.Close()

		store, err := NewPromotionStore(config.R2Config{
			Endpoint:        srv.URL,
			Bucket:          "tripmind-test",
			AccessKeyID:     "test-key",
			SecretAccessKey: "test-secret",
			PublicBaseURL:   "https://media.example.test",
		})
		if err != nil {
			t.Fatal(err)
		}

		uploaded, err := store.UploadPromotionImages(context.Background(), uuid.New(), []ValidatedPromotionImage{
			{ContentType: "image/jpeg", Ext: "jpg", Data: validJPEG},
			{ContentType: "image/png", Ext: "png", Data: validPNG},
		})
		if err != nil {
			t.Fatalf("UploadPromotionImages: %v", err)
		}
		if len(uploaded) != 2 || puts.Load() != 2 {
			t.Fatalf("uploaded = %d, puts = %d; want 2, 2", len(uploaded), puts.Load())
		}
		if !strings.HasPrefix(uploaded[0].URL, "https://media.example.test/promotions/") {
			t.Fatalf("unexpected url: %s", uploaded[0].URL)
		}

		store.DeleteObjects(context.Background(), []string{uploaded[0].ObjectKey, uploaded[1].ObjectKey})
		if deletes.Load() != 2 {
			t.Fatalf("deletes = %d; want 2", deletes.Load())
		}
	})
}
