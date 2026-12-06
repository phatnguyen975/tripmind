//go:build integration && livecontract

package groupintegration

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"flag"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

var runPostman = flag.Bool("postman", false, "run the isolated Travel Groups Postman scenario")

const (
	liveContractWebOrigin = "http://127.0.0.1:5173"
	liveContractPassword  = "contract-fixture"
)

// liveContractAccounts are the synthetic accounts the Travel Groups
// collection signs in as. Bao never joins the group.
var liveContractAccounts = []struct{ email, name, role string }{
	{"linh@groups.example.test", "Linh", "member"},
	{"minh@groups.example.test", "Minh", "member"},
	{"an@groups.example.test", "An", "member"},
	{"bao@groups.example.test", "Bao", "member"},
	{"admin@groups.example.test", "Groups Admin", "admin"},
}

// TestLiveContracts runs the Travel Groups Postman collection over HTTP
// against the production handler, backed by disposable PostgreSQL 18.
func TestLiveContracts(t *testing.T) {
	if !*runPostman {
		t.Skip("pass -args -postman to run the Travel Groups Postman scenario")
	}
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	seedLiveContractAccounts(t, db)

	values := map[string]string{
		"DATABASE_URL":                 dsn + "&application_name=tripmind-groups-live-contracts",
		"ACCESS_TOKEN_SIGNING_KEY":     randomLiveContractKey(t),
		"REGISTRATION_REF_SIGNING_KEY": randomLiveContractKey(t),
		"ACTIVATION_CODE_DIGEST_KEY":   randomLiveContractKey(t),
		"GOOGLE_CLIENT_ID":             "contract-client.apps.googleusercontent.com",
		"EMAIL_PROVIDER":               "mailpit",
		"EMAIL_FROM":                   "TripMind <noreply@example.test>",
		"MAILPIT_SMTP_ADDR":            "127.0.0.1:1",
	}
	handler, closeHandler, err := bootstrap.NewHandler(ctx, func(name string) string {
		return values[name]
	}, liveContractWebOrigin)
	if err != nil {
		t.Fatal(err)
	}
	defer closeHandler()
	server := httptest.NewServer(handler)
	defer server.Close()
	control := httptest.NewServer(liveContractControl(t, db))
	defer control.Close()

	var connected bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT FROM pg_stat_activity WHERE application_name = 'tripmind-groups-live-contracts'
	)`).Scan(&connected); err != nil || !connected {
		t.Fatalf("server pool is not connected to the disposable database: %v", err)
	}

	npm := "npm"
	if runtime.GOOS == "windows" {
		npm = "npm.cmd"
	}
	collection := exec.CommandContext(ctx, npm, "exec", "--no", "--", "postman", "collection", "run",
		"tests/api/groups/travel-groups.postman_collection.json",
		"--env-var", "baseUrl="+server.URL,
		"--env-var", "controlUrl="+control.URL,
		"--env-var", "webOrigin="+liveContractWebOrigin,
		"--env-var", "password="+liveContractPassword)
	collection.Dir = "../../../../../docs/contracts"
	output, err := collection.CombinedOutput()
	if err != nil {
		t.Fatalf("travel groups collection: %v\n%s", err, output)
	}
	t.Log(strings.TrimSpace(string(output)))
}

func seedLiveContractAccounts(t *testing.T, db *sql.DB) {
	t.Helper()
	salt := []byte("synthetic-salt12")
	encoding := base64.RawStdEncoding
	hash := "$argon2id$v=19$m=19456,t=2,p=1$" + encoding.EncodeToString(salt) + "$" +
		encoding.EncodeToString(argon2.IDKey([]byte(liveContractPassword), salt, 2, 19456, 1, 32))
	for _, account := range liveContractAccounts {
		if _, err := db.Exec(`INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
			VALUES (gen_random_uuid(), $1, $2, $3, 'active', $4, now())`,
			account.email, account.name, account.role, hash); err != nil {
			t.Fatalf("seed %s: %v", account.email, err)
		}
	}
}

// liveContractControl lets the collection suspend and reactivate a synthetic
// account between requests. It serves only this disposable test database.
func liveContractControl(t *testing.T, db *sql.DB) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /accounts/status", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Email  string `json:"email"`
			Status string `json:"status"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil ||
			(req.Status != "active" && req.Status != "suspended") {
			http.Error(w, "email and status active or suspended required", http.StatusBadRequest)
			return
		}
		result, err := db.ExecContext(r.Context(),
			`UPDATE accounts SET status = $2 WHERE email = $1 AND status <> 'pending_activation'`,
			req.Email, req.Status)
		if err != nil {
			t.Errorf("set account status: %v", err)
			http.Error(w, "update failed", http.StatusInternalServerError)
			return
		}
		if n, _ := result.RowsAffected(); n != 1 {
			http.Error(w, "no activated account with that email", http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}

func randomLiveContractKey(t *testing.T) string {
	t.Helper()
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatalf("generate synthetic key: %v", err)
	}
	return base64.StdEncoding.EncodeToString(key[:])
}
