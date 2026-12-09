//go:build integration && livecontract

package accountintegration

import (
	"crypto/rand"
	"encoding/base64"
	"flag"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
	"golang.org/x/crypto/argon2"
)

var runPostman = flag.Bool("postman", false, "run the isolated Postman session scenario")

func TestLiveContracts(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	encoding := base64.RawStdEncoding
	salt := []byte("synthetic-salt12")
	hash := "$argon2id$v=19$m=19456,t=2,p=1$" + encoding.EncodeToString(salt) + "$" +
		encoding.EncodeToString(argon2.IDKey([]byte("contract-fixture"), salt, 2, 19456, 1, 32))
	if _, err := db.ExecContext(ctx, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, interest_tags, activated_at)
		VALUES (gen_random_uuid(), 'contract-member@example.test', 'Contract Member', 'member', 'active', $1, ARRAY['coffee', 'museums'], now()),
		       (gen_random_uuid(), 'recovery-member@example.test', 'Recovery Member', 'member', 'active', $1, '{}', now()),
		       (gen_random_uuid(), 'contract-admin@example.test', 'Contract Admin', 'admin', 'active', $1, '{}', now()),
		       (gen_random_uuid(), 'contract-admin-2@example.test', 'Contract Admin Two', 'admin', 'active', $1, '{}', now()),
		       (gen_random_uuid(), 'contract-acct-business@example.test', 'Contract Business', 'business', 'active', $1, '{}', now()),
		       (gen_random_uuid(), 'contract-pending-biz@example.test', 'Saigon Craft Pending', 'business', 'pending_activation', NULL, '{}', NULL),
		       (gen_random_uuid(), 'contract-suspended-member@example.test', 'Suspended Member', 'member', 'suspended', $1, '{}', now())`, hash); err != nil {
		t.Fatalf("prepare synthetic contract fixture: %v", err)
	}
	codeFile := filepath.Join(t.TempDir(), "registration-code")
	recoveryFile := filepath.Join(t.TempDir(), "password-recovery-email")
	mail := newLiveContractSMTP(t, codeFile)
	mail.CaptureRecoveryAt(recoveryFile)
	if !*runPostman {
		mail.RejectRecipient("contract-registration@example.test")
	}

	var signingKey [32]byte
	if _, err := rand.Read(signingKey[:]); err != nil {
		t.Fatalf("generate synthetic access-token key: %v", err)
	}
	var referenceKey [32]byte
	if _, err := rand.Read(referenceKey[:]); err != nil {
		t.Fatalf("generate synthetic registration-reference key: %v", err)
	}
	var digestKey [32]byte
	if _, err := rand.Read(digestKey[:]); err != nil {
		t.Fatalf("generate synthetic activation-code key: %v", err)
	}
	values := map[string]string{
		"DATABASE_URL":                 dsn + "&application_name=tripmind-live-contracts",
		"ACCESS_TOKEN_SIGNING_KEY":     base64.StdEncoding.EncodeToString(signingKey[:]),
		"REGISTRATION_REF_SIGNING_KEY": base64.StdEncoding.EncodeToString(referenceKey[:]),
		"ACTIVATION_CODE_DIGEST_KEY":   base64.StdEncoding.EncodeToString(digestKey[:]),
		"GOOGLE_CLIENT_ID":             "contract-client.apps.googleusercontent.com",
		"EMAIL_PROVIDER":               "mailpit",
		"EMAIL_FROM":                   "TripMind <noreply@example.test>",
		"MAILPIT_SMTP_ADDR":            mail.Address(),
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
	baseURL := server.URL
	sessionHandler, closeSessionHandler, err := bootstrap.NewHandler(ctx, func(name string) string {
		return values[name]
	}, "http://127.0.0.1:5173")
	if err != nil {
		t.Fatalf("compose session contract server: %v", err)
	}
	defer closeSessionHandler()
	sessionServer := httptest.NewServer(sessionHandler)
	defer sessionServer.Close()
	var connected bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT FROM pg_stat_activity WHERE application_name = 'tripmind-live-contracts'
	)`).Scan(&connected); err != nil || !connected {
		t.Fatalf("server pool is not connected to the disposable database: %v", err)
	}

	npm := "npm"
	if runtime.GOOS == "windows" {
		npm = "npm.cmd"
	}
	args := []string{"run", "contract:test"}
	if *runPostman {
		args = []string{"exec", "--no", "--", "postman", "collection", "run",
			"tests/api/accounts/password-session.postman_collection.json", "--env-var", "baseUrl=" + baseURL}
	}
	contracts := exec.CommandContext(ctx, npm, args...)
	contracts.Dir = "../../../../../docs/contracts"
	contracts.Env = append(contracts.Environ(), "API_BASE_URL="+baseURL, "PASSWORD_SESSION_API_URL="+sessionServer.URL,
		"REGISTRATION_CODE_FILE="+codeFile, "PASSWORD_RECOVERY_EMAIL_FILE="+recoveryFile)
	output, err := contracts.CombinedOutput()
	if err != nil {
		t.Fatalf("live contracts: %v\n%s", err, output)
	}
	t.Log(strings.TrimSpace(string(output)))
	if !*runPostman {
		assertLivePasswordRecoveryLink(t, recoveryFile)
	}
	if !*runPostman {
		assertRegistrationJourneyPersistence(t, ctx, db)
	}
	boundaryHandler, closeBoundary, err := bootstrap.NewHandler(ctx, func(name string) string {
		return values[name]
	}, "http://127.0.0.1:5173")
	if err != nil {
		t.Fatalf("compose boundary HTTP server: %v", err)
	}
	defer closeBoundary()
	boundaryServer := httptest.NewServer(boundaryHandler)
	defer boundaryServer.Close()
	runRegistrationHTTPBoundaries(t, ctx, db, boundaryServer.URL, codeFile, referenceKey[:])
}

func assertLivePasswordRecoveryLink(t *testing.T, path string) {
	t.Helper()
	message, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("capture password recovery email: %v", err)
	}
	link := regexp.MustCompile(`http://127\.0\.0\.1:5173/reset-password\?token=([A-Za-z0-9_-]{43})`)
	if !link.Match(message) {
		t.Fatalf("recovery email did not contain the expected web reset route: %s", message)
	}
}
