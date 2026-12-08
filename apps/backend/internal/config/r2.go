package config

import (
	"errors"
	"net"
	"net/url"
	"strings"
)

type R2Config struct {
	Endpoint, Bucket, AccessKeyID, SecretAccessKey, PublicBaseURL string
}

func (get Settings) R2() (R2Config, error) {
	cfg := R2Config{
		Endpoint:        get("R2_ENDPOINT"),
		Bucket:          get("R2_BUCKET"),
		AccessKeyID:     get("R2_ACCESS_KEY_ID"),
		SecretAccessKey: get("R2_SECRET_ACCESS_KEY"),
		PublicBaseURL:   get("R2_PUBLIC_BASE_URL"),
	}
	if cfg.Endpoint != "" || cfg.Bucket != "" || cfg.AccessKeyID != "" || cfg.SecretAccessKey != "" {
		if !validR2URL(cfg.Endpoint, false) {
			return R2Config{}, errors.New("R2_ENDPOINT must be an HTTPS origin or a loopback HTTP origin")
		}
		if strings.TrimSpace(cfg.Bucket) == "" || strings.TrimSpace(cfg.AccessKeyID) == "" || strings.TrimSpace(cfg.SecretAccessKey) == "" {
			return R2Config{}, errors.New("R2_BUCKET, R2_ACCESS_KEY_ID and R2_SECRET_ACCESS_KEY are required for object storage access")
		}
	}
	if cfg.PublicBaseURL != "" && !validR2URL(cfg.PublicBaseURL, true) {
		return R2Config{}, errors.New("R2_PUBLIC_BASE_URL must be an HTTPS origin or a loopback HTTP bucket URL")
	}
	if cfg.Endpoint == "" && cfg.PublicBaseURL == "" {
		return R2Config{}, errors.New("R2_ENDPOINT or R2_PUBLIC_BASE_URL is required")
	}
	return cfg, nil
}

func validR2URL(value string, allowLocalPath bool) bool {
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" || u.User != nil || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	origin := u.Path == "" || u.Path == "/"
	return u.Scheme == "https" && origin ||
		u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback() && (origin || allowLocalPath)
}

// PublicMediaBaseURL returns the public origin that serves published place
// images. It validates only R2_PUBLIC_BASE_URL, so a server that reads media
// does not need the upload credentials the planning-data importer uses. An
// empty value means place discovery is not configured and returns "" without
// an error.
func (get Settings) PublicMediaBaseURL() (string, error) {
	value := get("R2_PUBLIC_BASE_URL")
	if value == "" {
		return "", nil
	}
	if !validR2URL(value, true) {
		return "", errors.New("R2_PUBLIC_BASE_URL must be an HTTPS origin or a loopback HTTP bucket URL")
	}
	return value, nil
}

// OptionalR2Upload returns R2 configuration when all five R2 settings are
// provided for server-side media uploads (such as business avatars). When no
// upload settings are provided, it returns enabled=false without an error;
// partial or invalid configuration fails startup.
func (get Settings) OptionalR2Upload() (R2Config, bool, error) {
	cfg := R2Config{
		Endpoint:        get("R2_ENDPOINT"),
		Bucket:          get("R2_BUCKET"),
		AccessKeyID:     get("R2_ACCESS_KEY_ID"),
		SecretAccessKey: get("R2_SECRET_ACCESS_KEY"),
		PublicBaseURL:   get("R2_PUBLIC_BASE_URL"),
	}
	if cfg.Endpoint == "" && cfg.Bucket == "" && cfg.AccessKeyID == "" && cfg.SecretAccessKey == "" {
		return R2Config{}, false, nil
	}
	if !validR2URL(cfg.Endpoint, false) {
		return R2Config{}, false, errors.New("R2_ENDPOINT must be an HTTPS origin or a loopback HTTP origin")
	}
	if strings.TrimSpace(cfg.Bucket) == "" || strings.TrimSpace(cfg.AccessKeyID) == "" || strings.TrimSpace(cfg.SecretAccessKey) == "" {
		return R2Config{}, false, errors.New("R2_BUCKET, R2_ACCESS_KEY_ID and R2_SECRET_ACCESS_KEY are required for object storage access")
	}
	if !validR2URL(cfg.PublicBaseURL, true) {
		return R2Config{}, false, errors.New("R2_PUBLIC_BASE_URL must be an HTTPS origin or a loopback HTTP bucket URL")
	}
	return cfg, true, nil
}
