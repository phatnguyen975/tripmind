package media

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	smithyhttp "github.com/aws/smithy-go/transport/http"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

const maxBytes = 20 * 1024 * 1024

var client = &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 || req.URL.Scheme != "https" {
		return http.ErrUseLastResponse
	}
	return nil
}}

func Fetch(ctx context.Context, dir string, entries []dataimport.StoredImage) error {
	var failures []error
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(failures, err)...)
		}
		if !licensed(entry.Source.License) {
			continue
		}
		if err := fetch(ctx, dir, entry); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", entry.Key, err))
			var limited *rateLimitError
			if errors.As(err, &limited) {
				break
			}
		}
	}
	return errors.Join(failures...)
}

func fetch(ctx context.Context, dir string, entry dataimport.StoredImage) error {
	file := filepath.Join(dir, filepath.FromSlash(entry.Key))
	if _, err := localImage(dir, entry); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	link, err := sourceURL(ctx, entry.Source.Page)
	if err != nil {
		return err
	}
	body, err := readSource(ctx, client, link)
	if err != nil {
		return err
	}
	if _, err := imageType(body); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".image-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(body)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Link(tmp.Name(), file)
}

func sourceURL(ctx context.Context, page string) (string, error) {
	u, err := url.Parse(page)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return "", errors.New("expected a supported HTTPS image source")
	}
	switch u.Hostname() {
	case "commons.wikimedia.org":
		title, ok := strings.CutPrefix(u.Path, "/wiki/File:")
		if !ok || title == "" || strings.Contains(title, "/") {
			return "", errors.New("expected a Commons file page")
		}
		title = strings.ReplaceAll(title, " ", "_")
		hash := fmt.Sprintf("%x", md5.Sum([]byte(title)))
		return "https://upload.wikimedia.org/wikipedia/commons/" + hash[:1] + "/" + hash[:2] + "/" + url.PathEscape(title), nil
	case "www.flickr.com", "flickr.com":
		raw, err := readSource(ctx, client, "https://www.flickr.com/services/oembed/?format=json&url="+url.QueryEscape(page))
		if err != nil {
			return "", err
		}
		var photo struct{ URL string }
		if err := json.Unmarshal(raw, &photo); err != nil {
			return "", errors.New("invalid Flickr response")
		}
		u, err := url.Parse(photo.URL)
		if err != nil || u.Scheme != "https" || !strings.HasSuffix(u.Hostname(), ".staticflickr.com") {
			return "", errors.New("missing Flickr image URL")
		}
		return u.String(), nil
	default:
		return "", errors.New("source does not identify an individual downloadable image")
	}
}

func licensed(value string) bool {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "PUBLIC DOMAIN", "CC0", "CC0 1.0", "CC BY 2.0", "CC BY 2.5", "CC BY 3.0", "CC BY 4.0",
		"CC BY-SA 2.0", "CC BY-SA 2.5", "CC BY-SA 3.0", "CC BY-SA 4.0":
		return true
	default:
		return false
	}
}

// Eligible returns images whose source declares a supported publication license.
func Eligible(entries []dataimport.StoredImage) []dataimport.StoredImage {
	selected := make([]dataimport.StoredImage, 0, len(entries))
	for _, entry := range entries {
		if licensed(entry.Source.License) {
			selected = append(selected, entry)
		}
	}
	return selected
}

func localImage(dir string, image dataimport.StoredImage) ([]byte, error) {
	f, err := os.Open(filepath.Join(dir, filepath.FromSlash(image.Key)))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	body, err := readLimited(f)
	if err != nil {
		return nil, err
	}
	_, err = imageType(body)
	return body, err
}

func readLimited(r io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxBytes {
		return nil, errors.New("response exceeds size limit")
	}
	return body, nil
}

func imageType(body []byte) (string, error) {
	kind := http.DetectContentType(body)
	switch kind {
	case "image/jpeg", "image/png", "image/webp":
		return kind, nil
	default:
		return "", errors.New("expected JPEG, PNG or WebP bytes")
	}
}

type rateLimitError struct{ retryAfter string }

func (e *rateLimitError) Error() string {
	return "image source returned HTTP 429; retry later"
}

func readSource(ctx context.Context, c *http.Client, address string) ([]byte, error) {
	body, err := readURL(ctx, c, address)
	var limited *rateLimitError
	if !errors.As(err, &limited) {
		return body, err
	}
	delay := retryDelay(limited.retryAfter, time.Now())
	if delay > 30*time.Second {
		return nil, err
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return readURL(ctx, c, address)
	}
}

func retryDelay(value string, now time.Time) time.Duration {
	if seconds, err := strconv.ParseUint(value, 10, 32); err == nil {
		return time.Duration(seconds) * time.Second
	}
	if until, err := http.ParseTime(value); err == nil {
		return max(0, until.Sub(now))
	}
	return 5 * time.Second
}

func readURL(ctx context.Context, c *http.Client, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, errors.New("invalid image request")
	}
	req.Header.Set("User-Agent", "TripMind Data Import (https://github.com/phatnguyen975/tripmind)")
	response, err := c.Do(req)
	if err != nil {
		return nil, errors.New("image request failed")
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode == http.StatusTooManyRequests {
		return nil, &rateLimitError{retryAfter: response.Header.Get("Retry-After")}
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("image request returned HTTP %d", response.StatusCode)
	}
	return readLimited(response.Body)
}

func Verify(ctx context.Context, c config.R2Config, dir string, entries []dataimport.StoredImage, upload bool) ([]dataimport.StoredImage, error) {
	base, err := url.Parse(c.PublicBaseURL)
	if err != nil || base.Hostname() == "" {
		return nil, errors.New("R2_PUBLIC_BASE_URL is required")
	}
	if upload && c.Endpoint == "" {
		return nil, errors.New("R2_ENDPOINT and bucket credentials are required")
	}
	var store *s3.Client
	if upload {
		store = s3.New(s3.Options{
			BaseEndpoint: aws.String(c.Endpoint), Region: "auto", UsePathStyle: true,
			Credentials:                credentials.NewStaticCredentialsProvider(c.AccessKeyID, c.SecretAccessKey, ""),
			RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		})
	}
	for _, e := range entries {
		if !licensed(e.Source.License) {
			return nil, fmt.Errorf("%s: publication rights are not established", e.Key)
		}
		if _, err := localImage(dir, e); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Key, err)
		}
	}
	verified := make([]dataimport.StoredImage, 0, len(entries))
	for _, e := range entries {
		body, err := localImage(dir, e)
		if err != nil {
			return nil, err
		}
		if upload {
			kind, _ := imageType(body)
			_, err = store.PutObject(ctx, &s3.PutObjectInput{
				Bucket: aws.String(c.Bucket), Key: aws.String(e.Key),
				Body: bytes.NewReader(body), ContentType: aws.String(kind), IfNoneMatch: aws.String("*"),
			})
			var status *smithyhttp.ResponseError
			if err != nil && (!errors.As(err, &status) || status.HTTPStatusCode() != http.StatusPreconditionFailed) {
				return nil, fmt.Errorf("cannot publish %s", e.Key)
			}
		}
		published, err := readURL(ctx, client, base.JoinPath(e.Key).String())
		if err != nil {
			return nil, fmt.Errorf("verify %s: %w", e.Key, err)
		}
		hash := sha256.Sum256(body)
		if sha256.Sum256(published) != hash {
			return nil, fmt.Errorf("object %s differs from the local image", e.Key)
		}
		e.SHA256 = fmt.Sprintf("%x", hash)
		verified = append(verified, e)
	}
	return verified, nil
}

func LocalPreview(c config.R2Config) bool {
	endpoint, e := url.Parse(c.Endpoint)
	public, p := url.Parse(c.PublicBaseURL)
	return e == nil && p == nil && net.ParseIP(endpoint.Hostname()).IsLoopback() && net.ParseIP(public.Hostname()).IsLoopback()
}
