package config

import (
	"os"
	"strings"
	"testing"
)

func TestLoadConfigurationPrecedence(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, key := range []string{"PORT", "GIN_MODE"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}

	check := func(want ServerConfig) {
		t.Helper()
		get, err := Environment()
		if err != nil {
			t.Fatal(err)
		}
		got, err := get.Server()
		if err != nil || got != want {
			t.Fatalf("Server() = %+v, %v; want %+v", got, err, want)
		}
	}

	check(ServerConfig{Port: 8080, GinMode: "release"})
	if err := os.WriteFile(".env", []byte("PORT=9000\nGIN_MODE=test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	check(ServerConfig{Port: 9000, GinMode: "test"})

	t.Setenv("PORT", "10000")
	check(ServerConfig{Port: 10000, GinMode: "test"})

	t.Setenv("GIN_MODE", "release")
	check(ServerConfig{Port: 10000, GinMode: "release"})

	t.Setenv("PORT", "")
	check(ServerConfig{Port: 8080, GinMode: "release"})
}

func TestLoadServerValidation(t *testing.T) {
	for _, tt := range []struct {
		name, port, mode string
		want             ServerConfig
		errorKey         string
	}{
		{name: "minimum port", port: "1", mode: "debug", want: ServerConfig{Port: 1, GinMode: "debug"}},
		{name: "maximum port", port: "65535", mode: "release", want: ServerConfig{Port: 65535, GinMode: "release"}},
		{name: "zero port", port: "0", errorKey: "PORT"},
		{name: "negative port", port: "-1", errorKey: "PORT"},
		{name: "port above range", port: "65536", errorKey: "PORT"},
		{name: "non-numeric port", port: "http", errorKey: "PORT"},
		{name: "unsupported mode", mode: "verbose", errorKey: "GIN_MODE"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			values := map[string]string{"PORT": tt.port, "GIN_MODE": tt.mode}
			got, err := Settings(func(key string) string { return values[key] }).Server()
			if tt.errorKey != "" {
				if err == nil || !strings.Contains(err.Error(), tt.errorKey) {
					t.Fatalf("expected %s validation error, got %v", tt.errorKey, err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("Server() = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}
