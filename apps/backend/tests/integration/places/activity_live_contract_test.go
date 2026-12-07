//go:build integration && livecontract

package placesintegration

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap/importer"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func TestLivePlaceActivityPostman(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}

	base := loadRepositoryRelease(t)
	review := t.TempDir()
	writeReviews(t, review, base)
	r, err := dataimport.LoadChecked(checkedRoot, "hcm-r1", review+"/price-evidence.json", review+"/holiday-hours.json")
	if err != nil {
		t.Fatalf("load hcm-r1: %v", err)
	}
	if err := importer.Publish(ctx, config.PostgreSQLConfig{DSN: dsn}, nil, &r, dataimport.ImageEntries(r.Version, r.Places)); err != nil {
		t.Fatalf("publish hcm-r1: %v", err)
	}

	seedActivityAccounts(t, db)

	mediaServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer mediaServer.Close()

	values := map[string]string{
		"DATABASE_URL":                 dsn,
		"R2_PUBLIC_BASE_URL":           mediaServer.URL,
		"ACCESS_TOKEN_SIGNING_KEY":     randomActivityKey(t),
		"REGISTRATION_REF_SIGNING_KEY": randomActivityKey(t),
		"ACTIVATION_CODE_DIGEST_KEY":   randomActivityKey(t),
		"GOOGLE_CLIENT_ID":             "contract-client.apps.googleusercontent.com",
		"EMAIL_PROVIDER":               "mailpit",
		"MAILPIT_SMTP_ADDR":            "127.0.0.1:1025",
		"EMAIL_FROM":                   "TripMind <noreply@example.test>",
	}
	handler, closeHandler, err := bootstrap.NewHandler(ctx, func(name string) string {
		return values[name]
	}, "http://127.0.0.1:5173")
	if err != nil {
		t.Fatal(err)
	}
	defer closeHandler()

	server := httptest.NewServer(handler)
	defer server.Close()

	npm := "npm"
	if runtime.GOOS == "windows" {
		npm = "npm.cmd"
	}
	cmd := exec.CommandContext(ctx, npm, "exec", "--no", "--", "postman", "collection", "run",
		"tests/api/places/place-activity.postman_collection.json", "--env-var", "baseUrl="+server.URL)
	cmd.Dir = "../../../../../docs/contracts"
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("postman collection run failed: %v\n%s", err, output)
	}
	t.Log(strings.TrimSpace(string(output)))
}

func seedActivityAccounts(t *testing.T, db *sql.DB) {
	t.Helper()
	salt := []byte("0123456789abcdef")
	hash := argon2.IDKey([]byte("contract-fixture"), salt, 2, 19456, 1, 32)
	phc := "$argon2id$v=19$m=19456,t=2,p=1$" +
		base64.RawStdEncoding.EncodeToString(salt) + "$" +
		base64.RawStdEncoding.EncodeToString(hash)

	for _, a := range []struct{ id, email, name, role string }{
		{"11111111-1111-4111-8111-111111111101", "linh@activity.example.test", "Linh", "member"},
		{"11111111-1111-4111-8111-111111111102", "biz@activity.example.test", "Biz", "business"},
		{"11111111-1111-4111-8111-111111111103", "admin@activity.example.test", "Admin", "admin"},
	} {
		if _, err := db.Exec(`
			INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
			VALUES ($1, $2, $3, $4, 'active', $5, NOW())
		`, a.id, a.email, a.name, a.role, phc); err != nil {
			t.Fatalf("seed account %s: %v", a.email, err)
		}
	}
}

func randomActivityKey(t *testing.T) string {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b)
}
