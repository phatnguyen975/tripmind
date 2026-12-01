//go:build integration && livecontract

package integration

import (
	"crypto/rand"
	"encoding/base64"
	"flag"
	"net/http/httptest"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"golang.org/x/crypto/argon2"
)

var runPostman = flag.Bool("postman", false, "run the isolated Postman session scenario")

func TestLiveContracts(t *testing.T) {
	ctx, db, migrations, dsn := accountMigrationHarness(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	encoding := base64.RawStdEncoding
	salt := []byte("synthetic-salt12")
	hash := "$argon2id$v=19$m=19456,t=2,p=1$" + encoding.EncodeToString(salt) + "$" +
		encoding.EncodeToString(argon2.IDKey([]byte("contract-fixture"), salt, 2, 19456, 1, 32))
	if _, err := db.ExecContext(ctx, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
		VALUES (gen_random_uuid(), 'contract-member@example.test', 'Contract Member', 'member', 'active', $1, now())`, hash); err != nil {
		t.Fatalf("prepare synthetic contract fixture: %v", err)
	}

	var signingKey [32]byte
	rand.Read(signingKey[:])
	var referenceKey [32]byte
	rand.Read(referenceKey[:])
	var digestKey [32]byte
	rand.Read(digestKey[:])
	values := map[string]string{
		"DATABASE_URL":                 dsn + "&application_name=tripmind-live-contracts",
		"ACCESS_TOKEN_SIGNING_KEY":     base64.StdEncoding.EncodeToString(signingKey[:]),
		"REGISTRATION_REF_SIGNING_KEY": base64.StdEncoding.EncodeToString(referenceKey[:]),
		"ACTIVATION_CODE_DIGEST_KEY":   base64.StdEncoding.EncodeToString(digestKey[:]),
		"EMAIL_PROVIDER":               "mailpit",
		"EMAIL_FROM":                   "TripMind <noreply@example.test>",
		"MAILPIT_SMTP_ADDR":            "127.0.0.1:11025",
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
	contracts.Dir = "../../../../docs/contracts"
	contracts.Env = append(contracts.Environ(), "API_BASE_URL="+baseURL)
	output, err := contracts.CombinedOutput()
	if err != nil {
		t.Fatalf("live contracts: %v\n%s", err, output)
	}
	t.Log(strings.TrimSpace(string(output)))
}
