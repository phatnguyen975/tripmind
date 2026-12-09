//go:build integration && livecontract

package accountintegration

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
	"golang.org/x/crypto/argon2"
)

func TestAccountAdministrationLiveMutations(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}

	encoding := base64.RawStdEncoding
	salt := []byte("synthetic-salt12")
	hash := "$argon2id$v=19$m=19456,t=2,p=1$" + encoding.EncodeToString(salt) + "$" +
		encoding.EncodeToString(argon2.IDKey([]byte("contract-fixture"), salt, 2, 19456, 1, 32))

	var memberID, bizID, adminID string
	if err := db.QueryRowContext(ctx, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, interest_tags, activated_at)
		VALUES (gen_random_uuid(), 'live-member@example.test', 'Live Member', 'member', 'active', $1, ARRAY['coffee'], now())
		RETURNING id::text`, hash).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
		VALUES (gen_random_uuid(), 'live-pending-biz@example.test', 'Live Pending Biz', 'business', 'pending_activation', NULL, NULL)
		RETURNING id::text`).Scan(&bizID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
		VALUES (gen_random_uuid(), 'live-admin@example.test', 'Live Admin', 'admin', 'active', $1, now())
		RETURNING id::text`, hash).Scan(&adminID); err != nil {
		t.Fatal(err)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `SET CONSTRAINTS ALL DEFERRED`); err != nil {
		t.Fatal(err)
	}
	var groupID string
	if err := tx.QueryRowContext(ctx, `INSERT INTO travel_groups (id, name, organizer_account_id, created_at)
		VALUES (gen_random_uuid(), 'Cap Group', $1::uuid, now()) RETURNING id::text`, memberID).Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO group_memberships (group_id, account_id, personal_cap_vnd, joined_at)
		VALUES ($1::uuid, $2::uuid, 1500000, now())`, groupID, memberID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	codeFile := filepath.Join(t.TempDir(), "code")
	mail := newLiveContractSMTP(t, codeFile)

	var signingKey, refKey, digestKey [32]byte
	_, _ = rand.Read(signingKey[:])
	_, _ = rand.Read(refKey[:])
	_, _ = rand.Read(digestKey[:])

	values := map[string]string{
		"DATABASE_URL":                 dsn + "&application_name=tripmind-live-admin-mutations",
		"ACCESS_TOKEN_SIGNING_KEY":     base64.StdEncoding.EncodeToString(signingKey[:]),
		"REGISTRATION_REF_SIGNING_KEY": base64.StdEncoding.EncodeToString(refKey[:]),
		"ACTIVATION_CODE_DIGEST_KEY":   base64.StdEncoding.EncodeToString(digestKey[:]),
		"GOOGLE_CLIENT_ID":             "contract-client.apps.googleusercontent.com",
		"EMAIL_PROVIDER":               "mailpit",
		"EMAIL_FROM":                   "TripMind <noreply@example.test>",
		"MAILPIT_SMTP_ADDR":            mail.Address(),
	}
	handler, closeHandler, err := bootstrap.NewHandler(ctx, func(name string) string { return values[name] }, "http://127.0.0.1:5173")
	if err != nil {
		t.Fatal(err)
	}
	defer closeHandler()
	srv := httptest.NewServer(handler)
	defer srv.Close()

	signIn := func(email string) (string, string, int) {
		body, _ := json.Marshal(map[string]string{"email": email, "password": "contract-fixture"})
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/accounts/session", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://127.0.0.1:5173")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out struct {
			AccessToken  string `json:"accessToken"`
			RefreshToken string `json:"refreshToken"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return out.AccessToken, out.RefreshToken, resp.StatusCode
	}

	adminToken, _, code := signIn("live-admin@example.test")
	if code != http.StatusOK {
		t.Fatalf("admin sign-in = %d", code)
	}
	memberToken, memberRefresh, code := signIn("live-member@example.test")
	if code != http.StatusOK {
		t.Fatalf("member sign-in = %d", code)
	}

	doAdmin := func(method, path string, payload any) *http.Response {
		var r *bytes.Reader
		if payload != nil {
			b, _ := json.Marshal(payload)
			r = bytes.NewReader(b)
		} else {
			r = bytes.NewReader(nil)
		}
		req, _ := http.NewRequest(method, srv.URL+path, r)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		req.Header.Set("Origin", "http://127.0.0.1:5173")
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// 1. Suspend active member -> 200, old token & refresh & sign-in rejected
	resp := doAdmin(http.MethodPost, "/admin/accounts/"+memberID+"/suspension", map[string]string{"reason": "Repeated spam reports"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("suspend member = %d", resp.StatusCode)
	}
	resp.Body.Close()

	reqMe, _ := http.NewRequest(http.MethodGet, srv.URL+"/accounts/me/interests", nil)
	reqMe.Header.Set("Authorization", "Bearer "+memberToken)
	if rMe, err := http.DefaultClient.Do(reqMe); err != nil || rMe.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for suspended member token, got %v err=%v", rMe.StatusCode, err)
	}
	if _, _, c := signIn("live-member@example.test"); c == http.StatusOK {
		t.Fatal("expected suspended member sign-in to be rejected")
	}

	// 2. Conflict 409 on double suspend
	resp409 := doAdmin(http.MethodPost, "/admin/accounts/"+memberID+"/suspension", map[string]string{"reason": "Duplicate"})
	if resp409.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on double suspend, got %d", resp409.StatusCode)
	}
	resp409.Body.Close()

	// 3. Reactivate member -> 200, old refresh still unusable, new sign-in works, cap retained
	respReact := doAdmin(http.MethodPost, "/admin/accounts/"+memberID+"/reactivation", map[string]string{"reason": "Appeal approved"})
	if respReact.StatusCode != http.StatusOK {
		t.Fatalf("reactivate member = %d", respReact.StatusCode)
	}
	respReact.Body.Close()

	renewBody, _ := json.Marshal(map[string]string{"refreshToken": memberRefresh})
	reqRenew, _ := http.NewRequest(http.MethodPost, srv.URL+"/accounts/session/renewal", bytes.NewReader(renewBody))
	reqRenew.Header.Set("Content-Type", "application/json")
	reqRenew.Header.Set("Origin", "http://127.0.0.1:5173")
	if rRen, err := http.DefaultClient.Do(reqRenew); err != nil || rRen.StatusCode == http.StatusOK {
		t.Fatalf("expected old refresh grant to stay unusable, got %d err=%v", rRen.StatusCode, err)
	}
	if _, _, c := signIn("live-member@example.test"); c != http.StatusOK {
		t.Fatalf("expected reactivated member sign-in 200, got %d", c)
	}

	// 4. Suspend with email failure -> 200, deliveryState=failed
	mail.RejectRecipient("live-member@example.test")
	respFail := doAdmin(http.MethodPost, "/admin/accounts/"+memberID+"/suspension", map[string]string{"reason": "Terms violation"})
	if respFail.StatusCode != http.StatusOK {
		t.Fatalf("suspend with email failure = %d", respFail.StatusCode)
	}
	var detail struct {
		StatusHistory []struct {
			DeliveryState     string  `json:"deliveryState"`
			DeliveryErrorCode *string `json:"deliveryErrorCode"`
		} `json:"statusHistory"`
	}
	_ = json.NewDecoder(respFail.Body).Decode(&detail)
	respFail.Body.Close()
	if len(detail.StatusHistory) == 0 || detail.StatusHistory[0].DeliveryState != "failed" || detail.StatusHistory[0].DeliveryErrorCode == nil {
		t.Fatalf("expected failed deliveryState with error code, got %+v", detail.StatusHistory)
	}

	// 5. Pending business suspend + reactivate -> pending_activation
	respBizSusp := doAdmin(http.MethodPost, "/admin/accounts/"+bizID+"/suspension", map[string]string{"reason": "Unverified"})
	if respBizSusp.StatusCode != http.StatusOK {
		t.Fatalf("suspend pending biz = %d", respBizSusp.StatusCode)
	}
	respBizSusp.Body.Close()
	respBizReact := doAdmin(http.MethodPost, "/admin/accounts/"+bizID+"/reactivation", map[string]string{})
	if respBizReact.StatusCode != http.StatusOK {
		t.Fatalf("reactivate pending biz = %d", respBizReact.StatusCode)
	}
	var bizDetail struct {
		Status string `json:"status"`
	}
	_ = json.NewDecoder(respBizReact.Body).Decode(&bizDetail)
	respBizReact.Body.Close()
	if bizDetail.Status != "pending_activation" {
		t.Fatalf("expected pending_activation, got %q", bizDetail.Status)
	}

	// 6. Concurrent suspension on newly reactivated member -> one 200, one 409
	respR2 := doAdmin(http.MethodPost, "/admin/accounts/"+memberID+"/reactivation", map[string]string{})
	respR2.Body.Close()
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			r := doAdmin(http.MethodPost, "/admin/accounts/"+memberID+"/suspension", map[string]string{"reason": "Concurrent"})
			codes[idx] = r.StatusCode
			r.Body.Close()
		}(i)
	}
	wg.Wait()
	if !((codes[0] == 200 && codes[1] == 409) || (codes[0] == 409 && codes[1] == 200)) {
		t.Fatalf("expected one 200 and one 409, got %v", codes)
	}

	// 7. Admin cannot modify member's personal cap -> 403, cap stays 1500000
	capBody, _ := json.Marshal(map[string]int64{"personalCapVnd": 500000})
	respCap := doAdmin(http.MethodPut, "/groups/"+groupID+"/my-cap", json.RawMessage(capBody))
	if respCap.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for admin cap modification, got %d", respCap.StatusCode)
	}
	respCap.Body.Close()
	var capVnd int64
	if err := db.QueryRowContext(ctx, `SELECT personal_cap_vnd FROM group_memberships WHERE group_id = $1::uuid AND account_id = $2::uuid`, groupID, memberID).Scan(&capVnd); err != nil || capVnd != 1500000 {
		t.Fatalf("expected cap 1500000, got %d err=%v", capVnd, err)
	}
}
