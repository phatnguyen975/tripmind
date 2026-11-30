package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvironmentUsesWorkingDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	backend := filepath.Join("apps", "backend")
	if err := os.MkdirAll(backend, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		filepath.Join(backend, "go.mod"): "module example.test/backend\n",
		filepath.Join(backend, ".env"):   "TRIPMIND_TEST_FILE=nested\n",
		".env":                           "TRIPMIND_TEST_FILE='local value'\nTRIPMIND_TEST_OVERRIDE=file\n",
	} {
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("TRIPMIND_TEST_OVERRIDE", "process")
	get, err := Environment()
	if err != nil {
		t.Fatal(err)
	}
	if get("TRIPMIND_TEST_FILE") != "local value" || get("TRIPMIND_TEST_OVERRIDE") != "process" {
		t.Fatal("expected working-directory dotenv values with process overrides")
	}
	if _, ok := os.LookupEnv("TRIPMIND_TEST_FILE"); ok {
		t.Fatal("dotenv leaked into process environment")
	}
}

func TestEnvironmentWithoutLocalFile(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("TRIPMIND_TEST_OVERRIDE", "process")
	get, err := Environment()
	if err != nil || get("TRIPMIND_TEST_OVERRIDE") != "process" {
		t.Fatalf("expected process configuration without a local file, got %v", err)
	}
}

func TestEnvironmentHidesInvalidFileContents(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".env", []byte("DATABASE_URL='sample-private-value"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Environment(); err == nil || !strings.Contains(err.Error(), "cannot read .env") ||
		strings.Contains(err.Error(), "sample-private-value") {
		t.Fatal("expected a sanitized dotenv parsing error")
	}
}

func TestEnvironmentRejectsUnreadableLocalFile(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir(".env", 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := Environment(); err == nil || !strings.Contains(err.Error(), "cannot read .env") {
		t.Fatal("expected an error when .env is a directory")
	}
}
