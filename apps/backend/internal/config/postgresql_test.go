package config

import (
	"strings"
	"testing"
)

func TestPostgreSQL(t *testing.T) {
	for _, tt := range []struct{ name, dsn, message string }{
		{"missing", "", "DATABASE_URL is required"},
		{"whitespace", " ", "DATABASE_URL is required"},
		{"invalid", "postgres://user:sample-secret@localhost:bad/db", "DATABASE_URL is invalid"},
		{"valid", "postgres://user@localhost:5432/db?sslmode=disable", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			get := Settings(func(key string) string {
				if key == "DATABASE_URL" {
					return tt.dsn
				}
				return ""
			})
			got, err := get.PostgreSQL()
			if tt.message == "" {
				if err != nil || got.DSN != tt.dsn {
					t.Fatal("expected the configured DSN")
				}
			} else if err == nil || err.Error() != tt.message || strings.Contains(err.Error(), "sample-secret") {
				t.Fatal("expected a sanitized configuration error")
			}
		})
	}
}
