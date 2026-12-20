package config

import (
	"maps"
	"strings"
	"testing"
)

func TestTelemetryConfiguration(t *testing.T) {
	const secret = "glc_canary-secret"
	for _, tt := range []struct {
		name, endpoint, headers, errorKey string
		want                              TelemetryConfig
	}{
		{name: "unset endpoint disables export"},
		{name: "headers alone do not enable export", headers: "Authorization=Basic%20" + secret},
		{name: "https endpoint with headers", endpoint: "https://otlp.example.test/otlp",
			headers: "Authorization=Basic%20" + secret + ", X-Scope=tripmind",
			want: TelemetryConfig{Endpoint: "https://otlp.example.test/otlp",
				Headers: map[string]string{"Authorization": "Basic " + secret, "X-Scope": "tripmind"}}},
		{name: "plain http endpoint", endpoint: "http://otlp.example.test/otlp", headers: "a=b", errorKey: "OTEL_EXPORTER_OTLP_ENDPOINT"},
		{name: "endpoint without host", endpoint: "https:///otlp", headers: "a=b", errorKey: "OTEL_EXPORTER_OTLP_ENDPOINT"},
		{name: "malformed endpoint", endpoint: "https://[bad", headers: "a=b", errorKey: "OTEL_EXPORTER_OTLP_ENDPOINT"},
		{name: "endpoint with credentials", endpoint: "https://user:" + secret + "@otlp.example.test", headers: "a=b", errorKey: "OTEL_EXPORTER_OTLP_ENDPOINT"},
		{name: "endpoint with query", endpoint: "https://otlp.example.test/otlp?token=" + secret, headers: "a=b", errorKey: "OTEL_EXPORTER_OTLP_ENDPOINT"},
		{name: "missing headers", endpoint: "https://otlp.example.test", errorKey: "OTEL_EXPORTER_OTLP_HEADERS"},
		{name: "header without separator", endpoint: "https://otlp.example.test", headers: "Authorization " + secret, errorKey: "OTEL_EXPORTER_OTLP_HEADERS"},
		{name: "header without key", endpoint: "https://otlp.example.test", headers: "=" + secret, errorKey: "OTEL_EXPORTER_OTLP_HEADERS"},
		{name: "header with bad escape", endpoint: "https://otlp.example.test", headers: "Authorization=" + secret + "%zz", errorKey: "OTEL_EXPORTER_OTLP_HEADERS"},
		{name: "header with line break", endpoint: "https://otlp.example.test", headers: "Authorization=" + secret + "%0D%0AX: y", errorKey: "OTEL_EXPORTER_OTLP_HEADERS"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			values := map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": tt.endpoint, "OTEL_EXPORTER_OTLP_HEADERS": tt.headers}
			got, err := Settings(func(key string) string { return values[key] }).Telemetry()
			if tt.errorKey != "" {
				if err == nil || !strings.Contains(err.Error(), tt.errorKey) {
					t.Fatalf("error = %v, want one naming %s", err, tt.errorKey)
				}
				if strings.Contains(err.Error(), secret) || (tt.endpoint != "" && strings.Contains(err.Error(), tt.endpoint)) {
					t.Fatalf("error %q prints the setting value", err)
				}
				return
			}
			if err != nil || got.Endpoint != tt.want.Endpoint || !maps.Equal(got.Headers, tt.want.Headers) {
				t.Fatalf("Telemetry() = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}
