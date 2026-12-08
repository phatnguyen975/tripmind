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

const MaxBusinessAvatarBytes = 2 * 1024 * 1024

var (
	ErrInvalidAvatarFormat     = errors.New("invalid avatar image format")
	ErrAvatarTooLarge          = errors.New("avatar image exceeds 2 MiB limit")
	ErrAvatarUploadUnavailable = errors.New("avatar storage is temporarily unavailable")
)

var allowedAvatarMIMEs = map[string]string{
	"image/jpeg": "jpg",
	"image/png":  "png",
	"image/webp": "webp",
}

// ValidateBusinessAvatar checks the 2 MiB size limit, magic bytes, and MIME
// type of an optional business avatar image.
func ValidateBusinessAvatar(contentType string, data []byte) (string, string, error) {
	if len(data) > MaxBusinessAvatarBytes {
		return "", "", ErrAvatarTooLarge
	}
	if len(data) == 0 {
		return "", "", ErrInvalidAvatarFormat
	}
	detected := http.DetectContentType(data)
	ext, ok := allowedAvatarMIMEs[detected]
	if !ok {
		return "", "", ErrInvalidAvatarFormat
	}
	if trimmed := strings.TrimSpace(strings.Split(contentType, ";")[0]); trimmed != "" && trimmed != "application/octet-stream" {
		if !strings.EqualFold(trimmed, detected) {
			return "", "", ErrInvalidAvatarFormat
		}
	}
	return detected, ext, nil
}

// AvatarStore uploads and deletes business avatar objects in Cloudflare R2.
type AvatarStore struct {
	client     *s3.Client
	bucket     string
	publicBase *url.URL
}

// NewAvatarStore constructs an R2-backed AvatarStore from validated R2 config.
func NewAvatarStore(cfg config.R2Config) (*AvatarStore, error) {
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
	return &AvatarStore{
		client:     s3Client,
		bucket:     cfg.Bucket,
		publicBase: base,
	}, nil
}

// UploadBusinessAvatar validates and uploads an avatar image, returning its
// public HTTPS URL and object key.
func (s *AvatarStore) UploadBusinessAvatar(ctx context.Context, accountID uuid.UUID, contentType string, data []byte) (string, string, error) {
	if s == nil {
		return "", "", ErrAvatarUploadUnavailable
	}
	mimeType, ext, err := ValidateBusinessAvatar(contentType, data)
	if err != nil {
		return "", "", err
	}
	objectKey := fmt.Sprintf("avatars/%s-%s.%s", accountID.String(), uuid.NewString(), ext)
	_, err = s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(objectKey),
		Body:        bytes.NewReader(data),
		ContentType: aws.String(mimeType),
	})
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrAvatarUploadUnavailable, err)
	}
	return s.publicBase.JoinPath(objectKey).String(), objectKey, nil
}

// DeleteObject removes an uploaded avatar object (used for best-effort orphan cleanup).
func (s *AvatarStore) DeleteObject(ctx context.Context, objectKey string) error {
	if s == nil || strings.TrimSpace(objectKey) == "" {
		return nil
	}
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(objectKey),
	})
	return err
}
