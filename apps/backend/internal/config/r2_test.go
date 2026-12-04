package config

import (
	"maps"
	"strings"
	"testing"
)

func TestR2(t *testing.T) {
	base := map[string]string{
		"R2_ENDPOINT":          "https://storage.example.test",
		"R2_BUCKET":            "media",
		"R2_ACCESS_KEY_ID":     "example-key",
		"R2_SECRET_ACCESS_KEY": "example-secret",
	}
	for _, tt := range []struct {
		name      string
		upload    bool
		overrides map[string]string
		errorKey  string
	}{
		{name: "missing", errorKey: "R2_ENDPOINT"},
		{name: "public only", overrides: map[string]string{"R2_PUBLIC_BASE_URL": "https://media.example.test"}},
		{name: "upload only", upload: true},
		{name: "local MinIO", upload: true, overrides: map[string]string{"R2_ENDPOINT": "http://127.0.0.1:9000", "R2_PUBLIC_BASE_URL": "http://127.0.0.1:9000/media"}},
		{name: "missing bucket", upload: true, overrides: map[string]string{"R2_BUCKET": ""}, errorKey: "R2_BUCKET"},
		{name: "missing access key", upload: true, overrides: map[string]string{"R2_ACCESS_KEY_ID": ""}, errorKey: "R2_ACCESS_KEY_ID"},
		{name: "missing secret", upload: true, overrides: map[string]string{"R2_SECRET_ACCESS_KEY": " "}, errorKey: "R2_SECRET_ACCESS_KEY"},
		{name: "remote HTTP", upload: true, overrides: map[string]string{"R2_ENDPOINT": "http://storage.example.test"}, errorKey: "R2_ENDPOINT"},
		{name: "endpoint path", upload: true, overrides: map[string]string{"R2_ENDPOINT": "http://127.0.0.1:9000/media"}, errorKey: "R2_ENDPOINT"},
		{name: "public path", overrides: map[string]string{"R2_PUBLIC_BASE_URL": "https://media.example.test/media"}, errorKey: "R2_PUBLIC_BASE_URL"},
		{name: "URL credentials", overrides: map[string]string{"R2_PUBLIC_BASE_URL": "https://user:example-secret@media.example.test"}, errorKey: "R2_PUBLIC_BASE_URL"},
		{name: "invalid URL", overrides: map[string]string{"R2_PUBLIC_BASE_URL": "://"}, errorKey: "R2_PUBLIC_BASE_URL"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			values := make(map[string]string)
			if tt.upload {
				maps.Copy(values, base)
			}
			maps.Copy(values, tt.overrides)
			got, err := Settings(func(key string) string { return values[key] }).R2()
			if tt.errorKey != "" {
				if err == nil || !strings.Contains(err.Error(), tt.errorKey) || strings.Contains(err.Error(), "example-secret") {
					t.Fatal("expected a sanitized configuration error")
				}
				return
			}
			want := R2Config{Endpoint: values["R2_ENDPOINT"], Bucket: values["R2_BUCKET"], AccessKeyID: values["R2_ACCESS_KEY_ID"], SecretAccessKey: values["R2_SECRET_ACCESS_KEY"], PublicBaseURL: values["R2_PUBLIC_BASE_URL"]}
			if err != nil || got != want {
				t.Fatal("expected the configured R2 settings")
			}
		})
	}
}

func TestPublicMediaBaseURL(t *testing.T) {
	for _, tt := range []struct {
		name     string
		values   map[string]string
		want     string
		errorKey string
	}{
		{name: "unset", values: map[string]string{}},
		{name: "unset beside importer settings", values: map[string]string{
			"R2_ENDPOINT": "https://storage.example.test", "R2_BUCKET": "media",
		}},
		{name: "HTTPS origin", values: map[string]string{"R2_PUBLIC_BASE_URL": "https://media.example.test"}, want: "https://media.example.test"},
		{name: "local bucket path", values: map[string]string{"R2_PUBLIC_BASE_URL": "http://127.0.0.1:9000/media"}, want: "http://127.0.0.1:9000/media"},
		{name: "ignores incomplete importer settings", values: map[string]string{
			"R2_PUBLIC_BASE_URL": "https://media.example.test", "R2_ENDPOINT": "https://storage.example.test",
		}, want: "https://media.example.test"},
		{name: "blank", values: map[string]string{"R2_PUBLIC_BASE_URL": " "}, errorKey: "R2_PUBLIC_BASE_URL"},
		{name: "remote HTTP", values: map[string]string{"R2_PUBLIC_BASE_URL": "http://media.example.test"}, errorKey: "R2_PUBLIC_BASE_URL"},
		{name: "remote path", values: map[string]string{"R2_PUBLIC_BASE_URL": "https://media.example.test/media"}, errorKey: "R2_PUBLIC_BASE_URL"},
		{name: "query", values: map[string]string{"R2_PUBLIC_BASE_URL": "https://media.example.test?x=1"}, errorKey: "R2_PUBLIC_BASE_URL"},
		{name: "URL credentials", values: map[string]string{"R2_PUBLIC_BASE_URL": "https://user:example-secret@media.example.test"}, errorKey: "R2_PUBLIC_BASE_URL"},
		{name: "invalid URL", values: map[string]string{"R2_PUBLIC_BASE_URL": "://"}, errorKey: "R2_PUBLIC_BASE_URL"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Settings(func(key string) string { return tt.values[key] }).PublicMediaBaseURL()
			if tt.errorKey != "" {
				if err == nil || !strings.Contains(err.Error(), tt.errorKey) || strings.Contains(err.Error(), "example-secret") {
					t.Fatalf("error = %v, want a sanitized error naming %s", err, tt.errorKey)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("PublicMediaBaseURL() = (%q, %v), want (%q, nil)", got, err, tt.want)
			}
		})
	}
}
