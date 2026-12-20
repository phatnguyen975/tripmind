//go:build integration && livecontract

package matchingintegration

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

const contractsDir = "../../../../../docs/contracts"

func TestLiveContracts(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	seedAccounts(t, ctx, db)

	baoID := "00000000-0000-0000-0000-0000000000a6"
	adminID := "00000000-0000-0000-0000-0000000000a7"
	mustExec(t, ctx, db, `UPDATE accounts SET status = 'active', matching_opted_in_at = NULL WHERE id = $1`, linhID)
	mustExec(t, ctx, db, `UPDATE accounts SET status = 'active', matching_opted_in_at = NOW() - INTERVAL '1 hour' WHERE id = $1`, minhID)
	mustExec(t, ctx, db, `UPDATE accounts SET status = 'active', matching_opted_in_at = NULL, interest_tags = '{}' WHERE id = $1`, anID)
	mustExec(t, ctx, db, `INSERT INTO accounts (id, email, display_name, role, status, interest_tags, password_hash, created_at, activated_at) VALUES ($1, 'bao@example.test', 'Bao', 'member', 'active', ARRAY['hiking'], 'hash', NOW(), NOW()) ON CONFLICT (id) DO NOTHING`, baoID)
	mustExec(t, ctx, db, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, created_at, activated_at) VALUES ($1, 'admin@example.test', 'Admin', 'admin', 'active', 'hash', NOW(), NOW()) ON CONFLICT (id) DO NOTHING`, adminID)

	// Stub the matching model endpoint locally over HTTPS so matchingscorer.New
	// can clone http.DefaultTransport (*http.Transport) with the test cert pool.
	modelServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var parsed struct {
			ResponseFormat struct {
				JSONSchema struct {
					Schema struct {
						Required []string `json:"required"`
					} `json:"schema"`
				} `json:"json_schema"`
			} `json:"response_format"`
		}
		_ = json.Unmarshal(body, &parsed)
		scores := make(map[string]int, len(parsed.ResponseFormat.JSONSchema.Schema.Required))
		for i, label := range parsed.ResponseFormat.JSONSchema.Schema.Required {
			scores[label] = 85 - i*5
		}
		content, _ := json.Marshal(scores)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": string(content)}},
			},
		})
	}))
	t.Cleanup(modelServer.Close)

	baseTransport := http.DefaultTransport.(*http.Transport)
	origTLS := baseTransport.TLSClientConfig
	pool := x509.NewCertPool()
	pool.AddCert(modelServer.Certificate())
	baseTransport.TLSClientConfig = &tls.Config{RootCAs: pool}
	t.Cleanup(func() { baseTransport.TLSClientConfig = origTLS })

	randomKey := func() []byte {
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			t.Fatal(err)
		}
		return key
	}
	signingKey := randomKey()
	values := map[string]string{
		"DATABASE_URL":                 dsn,
		"ACCESS_TOKEN_SIGNING_KEY":     base64.StdEncoding.EncodeToString(signingKey),
		"REGISTRATION_REF_SIGNING_KEY": base64.StdEncoding.EncodeToString(randomKey()),
		"ACTIVATION_CODE_DIGEST_KEY":   base64.StdEncoding.EncodeToString(randomKey()),
		"GOOGLE_CLIENT_ID":             "contract-client.apps.googleusercontent.com",
		"EMAIL_PROVIDER":               "mailpit",
		"EMAIL_FROM":                   "TripMind <noreply@example.test>",
		"MAILPIT_SMTP_ADDR":            "127.0.0.1:1",
		"R2_PUBLIC_BASE_URL":           "http://127.0.0.1:1",
		"R2_ENDPOINT":                  "http://127.0.0.1:1",
		"R2_BUCKET":                    "tripmind-contract",
		"R2_ACCESS_KEY_ID":             "contract-key",
		"R2_SECRET_ACCESS_KEY":         "contract-secret",
		"MATCHING_MODEL_ENDPOINT":      modelServer.URL + "/v1/chat/completions",
		"MATCHING_MODEL_ID":            "contract-matching-model",
		"MATCHING_MODEL_API_KEY":       "contract-matching-key",
	}

	handler, closeHandler, err := bootstrap.NewHandler(ctx, func(name string) string { return values[name] }, "http://127.0.0.1:5173")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeHandler)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	tokens := accounts.NewAccessTokens(signingKey)
	issue := func(id string) string {
		tok, err := tokens.Issue(id, 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}

	responses := filepath.Join(t.TempDir(), "responses.jsonl")
	node := exec.CommandContext(ctx, "node", "--test", "--test-reporter=tap", "tests/contract/matching/*.test.mjs")
	node.Dir = contractsDir
	node.Env = append(node.Environ(),
		"MATCHING_API_URL="+server.URL,
		"MATCHING_RESPONSES_FILE="+responses,
		"MATCHING_LINH_TOKEN="+issue(linhID),
		"MATCHING_MINH_TOKEN="+issue(minhID),
		"MATCHING_CHI_TOKEN="+issue(anID),
		"MATCHING_BAO_TOKEN="+issue(baoID),
		"MATCHING_BUSINESS_TOKEN="+issue(businessID),
		"MATCHING_ADMIN_TOKEN="+issue(adminID),
		"MATCHING_LINH_ID="+linhID,
		"MATCHING_MINH_ID="+minhID,
		"MATCHING_BUSINESS_ID="+businessID,
	)
	output, err := node.CombinedOutput()
	if err != nil {
		t.Fatalf("contract tests failed: %v\n%s", err, string(output))
	}
	if !strings.Contains(string(output), "# fail 0") {
		t.Fatalf("expected '# fail 0' in TAP output:\n%s", string(output))
	}
	_ = bytes.TrimSpace(output)
}

type matchingStubTransport struct {
	next http.RoundTripper
}

func (s matchingStubTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if !strings.EqualFold(r.URL.Hostname(), "matching-model.contract.test") {
		return s.next.RoundTrip(r)
	}
	body, _ := io.ReadAll(r.Body)
	var parsed struct {
		ResponseFormat struct {
			JSONSchema struct {
				Schema struct {
					Required []string `json:"required"`
				} `json:"schema"`
			} `json:"json_schema"`
		} `json:"response_format"`
	}
	_ = json.Unmarshal(body, &parsed)
	scores := make(map[string]int, len(parsed.ResponseFormat.JSONSchema.Schema.Required))
	for i, label := range parsed.ResponseFormat.JSONSchema.Schema.Required {
		scores[label] = 85 - i*5
	}
	content, _ := json.Marshal(scores)
	respBody, _ := json.Marshal(map[string]any{
		"choices": []map[string]any{
			{"finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": string(content)}},
		},
	})
	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(respBody)),
		Request:    r,
	}, nil
}
