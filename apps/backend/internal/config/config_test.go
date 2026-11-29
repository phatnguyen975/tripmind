package config

import "testing"

func TestLoadUsesDevelopmentDefaults(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("GIN_MODE", "")

	got, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.Port != 8080 {
		t.Errorf("Port = %d, want 8080", got.Port)
	}
	if got.GinMode != "debug" {
		t.Errorf("GinMode = %q, want debug", got.GinMode)
	}
}

func TestLoadRejectsInvalidPort(t *testing.T) {
	t.Setenv("PORT", "70000")
	t.Setenv("GIN_MODE", "debug")

	if _, err := Load(); err == nil {
		t.Fatal("Load() accepted an out-of-range port")
	}
}

func TestLoadUsesDeploymentSettings(t *testing.T) {
	t.Setenv("PORT", "10000")
	t.Setenv("GIN_MODE", "release")

	got, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := ServerConfig{Port: 10000, GinMode: "release"}
	if got != want {
		t.Errorf("Load() = %+v, want %+v", got, want)
	}
}

func TestLoadRejectsUnsupportedGinMode(t *testing.T) {
	t.Setenv("PORT", "8080")
	t.Setenv("GIN_MODE", "verbose")

	if _, err := Load(); err == nil {
		t.Fatal("Load() accepted an unsupported Gin mode")
	}
}
