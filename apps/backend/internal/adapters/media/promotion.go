package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
)

const (
	MaxPromotionImages     = 4
	MaxPromotionImageBytes = 2 * 1024 * 1024
)

var (
	ErrTooManyPromotionImages      = errors.New("at most 4 promotional images are allowed")
	ErrPromotionImageTooLarge      = errors.New("promotional image exceeds 2 MiB limit")
	ErrInvalidPromotionImageFormat = errors.New("invalid promotional image format")
	ErrPromotionMediaUnavailable   = errors.New("promotional media storage is temporarily unavailable")
)

type PromotionImageInput struct {
	ContentType string
	Data        []byte
}

type ValidatedPromotionImage struct {
	ContentType string
	Ext         string
	Data        []byte
}

type UploadedPromotionImage struct {
	ImageID   uuid.UUID
	URL       string
	ObjectKey string
}

// ValidatePromotionImages checks the 0..4 count, 2 MiB size limit, magic bytes,
// and MIME type of promotional images.
func ValidatePromotionImages(inputs []PromotionImageInput) ([]ValidatedPromotionImage, error) {
	if len(inputs) > MaxPromotionImages {
		return nil, ErrTooManyPromotionImages
	}
	validated := make([]ValidatedPromotionImage, 0, len(inputs))
	for _, in := range inputs {
		if len(in.Data) > MaxPromotionImageBytes {
			return nil, ErrPromotionImageTooLarge
		}
		if len(in.Data) == 0 {
			return nil, ErrInvalidPromotionImageFormat
		}
		detected := http.DetectContentType(in.Data)
		ext, ok := allowedAvatarMIMEs[detected]
		if !ok {
			return nil, ErrInvalidPromotionImageFormat
		}
		if trimmed := strings.TrimSpace(strings.Split(in.ContentType, ";")[0]); trimmed != "" && trimmed != "application/octet-stream" {
			if !strings.EqualFold(trimmed, detected) {
				return nil, ErrInvalidPromotionImageFormat
			}
		}
		validated = append(validated, ValidatedPromotionImage{
			ContentType: detected,
			Ext:         ext,
			Data:        in.Data,
		})
	}
	return validated, nil
}

// PromotionStore uploads and deletes promotional image objects in Cloudflare R2.
type PromotionStore struct {
	client     *s3.Client
	bucket     string
	publicBase *url.URL
}

// NewPromotionStore constructs an R2-backed PromotionStore from validated R2 config.
func NewPromotionStore(cfg config.R2Config) (*PromotionStore, error) {
	base, err := url.Parse(cfg.PublicBaseURL)
	if err != nil || base.Hostname() == "" {
		return nil, errors.New("R2_PUBLIC_BASE_URL is required")
	}
	if cfg.Endpoint == "" || cfg.Bucket == "" || cfg.AccessKeyID == "" || cfg.SecretAccessKey == "" {
		return nil, errors.New("R2_ENDPOINT and bucket credentials are required")
	}
	s3Client := s3.New(s3.Options{
		BaseEndpoint:               aws.String(cfg.Endpoint),
		Region:                     "auto",
		UsePathStyle:               true,
		Credentials:                credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
	})
	return &PromotionStore{
		client:     s3Client,
		bucket:     cfg.Bucket,
		publicBase: base,
	}, nil
}

// UploadPromotionImages uploads validated images to R2 outside a DB transaction.
// If any upload fails, already-uploaded objects from this call are cleaned up best-effort.
func (s *PromotionStore) UploadPromotionImages(ctx context.Context, postID uuid.UUID, images []ValidatedPromotionImage) ([]UploadedPromotionImage, error) {
	if len(images) == 0 {
		return nil, nil
	}
	if s == nil {
		return nil, ErrPromotionMediaUnavailable
	}
	uploaded := make([]UploadedPromotionImage, 0, len(images))
	keys := make([]string, 0, len(images))
	for _, img := range images {
		imageID := uuid.New()
		objectKey := fmt.Sprintf("promotions/%s/%s.%s", postID.String(), imageID.String(), img.Ext)
		_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
			Bucket:      aws.String(s.bucket),
			Key:         aws.String(objectKey),
			Body:        bytes.NewReader(img.Data),
			ContentType: aws.String(img.ContentType),
		})
		if err != nil {
			s.DeleteObjects(ctx, keys)
			return nil, fmt.Errorf("%w: %v", ErrPromotionMediaUnavailable, err)
		}
		keys = append(keys, objectKey)
		uploaded = append(uploaded, UploadedPromotionImage{
			ImageID:   imageID,
			URL:       s.publicBase.JoinPath(objectKey).String(),
			ObjectKey: objectKey,
		})
	}
	return uploaded, nil
}

// DeleteObjects removes uploaded objects on a best-effort basis.
func (s *PromotionStore) DeleteObjects(ctx context.Context, objectKeys []string) {
	if s == nil {
		return
	}
	for _, key := range objectKeys {
		if strings.TrimSpace(key) == "" {
			continue
		}
		_, _ = s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
			Bucket: aws.String(s.bucket),
			Key:    aws.String(key),
		})
	}
}
