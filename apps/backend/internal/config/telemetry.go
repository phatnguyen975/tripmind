package config

import (
	"errors"
	"net/url"
	"strings"
)

// TelemetryConfig holds the protected OTLP/HTTP export settings. An empty
// Endpoint means telemetry is not exported.
type TelemetryConfig struct {
	Endpoint string
	Headers  map[string]string
}

// Telemetry validates OTEL_EXPORTER_OTLP_ENDPOINT and OTEL_EXPORTER_OTLP_HEADERS.
// Errors name the setting but never its value, which may carry credentials.
func (get Settings) Telemetry() (TelemetryConfig, error) {
	endpoint := strings.TrimSpace(get("OTEL_EXPORTER_OTLP_ENDPOINT"))
	if endpoint == "" {
		return TelemetryConfig{}, nil
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" {
		return TelemetryConfig{}, errors.New("OTEL_EXPORTER_OTLP_ENDPOINT must be an HTTPS URL without credentials or query")
	}
	headers, ok := parseOTLPHeaders(get("OTEL_EXPORTER_OTLP_HEADERS"))
	if !ok {
		return TelemetryConfig{}, errors.New("OTEL_EXPORTER_OTLP_HEADERS must be comma-separated key=value pairs when OTEL_EXPORTER_OTLP_ENDPOINT is set")
	}
	return TelemetryConfig{Endpoint: strings.TrimSuffix(endpoint, "/"), Headers: headers}, nil
}

// parseOTLPHeaders reads the OpenTelemetry header list: comma-separated
// key=value pairs with percent-encoded values.
func parseOTLPHeaders(raw string) (map[string]string, bool) {
	if strings.TrimSpace(raw) == "" {
		return nil, false
	}
	headers := map[string]string{}
	for pair := range strings.SplitSeq(raw, ",") {
		key, value, found := strings.Cut(pair, "=")
		key = strings.TrimSpace(key)
		if !found || key == "" || strings.ContainsAny(key, " \t\r\n:") {
			return nil, false
		}
		decoded, err := url.PathUnescape(strings.TrimSpace(value))
		if err != nil || strings.ContainsAny(decoded, "\r\n\x00") {
			return nil, false
		}
		headers[key] = decoded
	}
	return headers, true
}
