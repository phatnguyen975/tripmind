//go:build integration && livecontract

package accountintegration

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const liveContractOrigin = "http://127.0.0.1:5173"

type livePendingRegistration struct {
	Outcome           string    `json:"outcome"`
	RegistrationRef   string    `json:"registrationRef"`
	Delivery          string    `json:"delivery"`
	ExpiresAt         time.Time `json:"expiresAt"`
	ResendAvailableAt time.Time `json:"resendAvailableAt"`
}

func runRegistrationHTTPBoundaries(t *testing.T, ctx context.Context, database *sql.DB, baseURL, codeFile string, referenceKey []byte) {
	t.Helper()
	client := &http.Client{Timeout: 10 * time.Second}
	refs := accounts.NewRegistrationReferences(referenceKey)

	t.Run("issuance limits and rolling history through HTTP", func(t *testing.T) {
		const email = "contract-issuance-boundaries@example.test"
		status, headers, body := registrationHTTP(t, client, baseURL, http.MethodPost, "/accounts/registrations", map[string]string{
			"displayName": "Issuance Boundaries", "email": email, "password": "Initial1!Password",
		}, "")
		if status != http.StatusAccepted {
			t.Fatalf("start status=%d body=%s", status, body)
		}
		assertLiveNoStore(t, headers)
		var pending livePendingRegistration
		if err := json.Unmarshal(body, &pending); err != nil || pending.RegistrationRef == "" || pending.Delivery != "queued" {
			t.Fatalf("start response=%s err=%v", body, err)
		}

		status, headers, body = registrationHTTP(t, client, baseURL, http.MethodPost, "/accounts/registrations/resend", map[string]string{
			"registrationRef": pending.RegistrationRef,
		}, "")
		if status != http.StatusTooManyRequests || retryAfter(t, headers) <= 0 {
			t.Fatalf("early resend status=%d Retry-After=%q body=%s", status, headers.Get("Retry-After"), body)
		}
		assertLiveNoStore(t, headers)

		var accountID string
		if err := database.QueryRowContext(ctx, `SELECT id::text FROM accounts WHERE email=$1`, email).Scan(&accountID); err != nil {
			t.Fatal(err)
		}
		generation := time.Now().UTC().Truncate(time.Microsecond).Add(-7 * time.Minute)
		currentCreated := generation.Add(5 * time.Minute)
		currentExpires := currentCreated.Add(10 * time.Minute)
		if _, err := database.ExecContext(ctx, `UPDATE accounts SET registration_started_at=$2 WHERE id=$1`, accountID, generation); err != nil {
			t.Fatal(err)
		}
		if _, err := database.ExecContext(ctx, `UPDATE member_activation_challenges SET created_at=$2,expires_at=$3 WHERE account_id=$1 AND consumed_at IS NULL AND revoked_at IS NULL`, accountID, currentCreated, currentExpires); err != nil {
			t.Fatal(err)
		}
		for _, offset := range []time.Duration{time.Minute, 2 * time.Minute, 3 * time.Minute} {
			created := generation.Add(offset)
			if _, err := database.ExecContext(ctx, `INSERT INTO member_activation_challenges
				(id,account_id,email,code_digest,created_at,expires_at,revoked_at)
				VALUES (gen_random_uuid(),$1,$2,decode(repeat('5a',32),'hex'),$3,$4,now())`, accountID, email, created, created.Add(10*time.Minute)); err != nil {
				t.Fatal(err)
			}
		}
		reference, err := refs.Issue(accountID, generation)
		if err != nil {
			t.Fatalf("issue registration reference for capped generation: %v", err)
		}
		pending.RegistrationRef = reference
		status, headers, body = registrationHTTP(t, client, baseURL, http.MethodPost, "/accounts/registrations/resend", map[string]string{
			"registrationRef": pending.RegistrationRef,
		}, "")
		if status != http.StatusTooManyRequests || retryAfter(t, headers) < 20*60 {
			t.Fatalf("issuance-cap resend status=%d Retry-After=%q body=%s", status, headers.Get("Retry-After"), body)
		}
		assertLiveNoStore(t, headers)

		aged := time.Now().UTC().Truncate(time.Microsecond).Add(-31 * time.Minute)
		if _, err := database.ExecContext(ctx, `UPDATE member_activation_challenges SET created_at=$2,expires_at=$3
			WHERE account_id=$1 AND revoked_at IS NOT NULL AND code_digest=decode(repeat('5a',32),'hex')`, accountID, aged, aged.Add(10*time.Minute)); err != nil {
			t.Fatal(err)
		}
		status, headers, body = registrationHTTP(t, client, baseURL, http.MethodPost, "/accounts/registrations/resend", map[string]string{
			"registrationRef": pending.RegistrationRef,
		}, "")
		if status != http.StatusAccepted {
			t.Fatalf("resend after history aged out status=%d body=%s", status, body)
		}
		assertLiveNoStore(t, headers)
		var replacement livePendingRegistration
		if err := json.Unmarshal(body, &replacement); err != nil || replacement.Delivery != "queued" {
			t.Fatalf("replacement response=%s err=%v", body, err)
		}
		var storedGeneration time.Time
		if err := database.QueryRowContext(ctx, `SELECT registration_started_at FROM accounts WHERE id=$1`, accountID).Scan(&storedGeneration); err != nil {
			t.Fatal(err)
		}
		if !storedGeneration.Equal(generation) {
			t.Fatalf("resend changed registration deadline: %s != %s", storedGeneration, generation)
		}
	})

	t.Run("expired code and expired generation restart through HTTP", func(t *testing.T) {
		const email = "contract-expiry-restart@example.test"
		status, _, body := registrationHTTP(t, client, baseURL, http.MethodPost, "/accounts/registrations", map[string]string{
			"displayName": "Expiry Restart", "email": email, "password": "Initial1!Password",
		}, "")
		if status != http.StatusAccepted {
			t.Fatalf("start status=%d body=%s", status, body)
		}
		var old livePendingRegistration
		if err := json.Unmarshal(body, &old); err != nil {
			t.Fatal(err)
		}
		oldCode := liveContractCodeFromFile(t, codeFile)
		var accountID string
		if err := database.QueryRowContext(ctx, `SELECT id::text FROM accounts WHERE email=$1`, email).Scan(&accountID); err != nil {
			t.Fatal(err)
		}
		expiredAt := time.Now().UTC().Truncate(time.Microsecond)
		if _, err := database.ExecContext(ctx, `UPDATE member_activation_challenges SET expires_at=$2
			WHERE account_id=$1 AND consumed_at IS NULL AND revoked_at IS NULL`, accountID, expiredAt); err != nil {
			t.Fatal(err)
		}
		status, headers, body := registrationHTTP(t, client, baseURL, http.MethodPost, "/accounts/registrations/verification", map[string]string{
			"method": "password", "registrationRef": old.RegistrationRef, "code": oldCode, "password": "Resupplied2!Password",
		}, "")
		assertLiveRejected(t, status, headers, body)
		assertNoRefreshGrants(t, ctx, database, accountID)

		oldGeneration := expiredAt.Add(-accounts.RegistrationLifetime - time.Hour)
		oldChallengeCreated := oldGeneration.Add(time.Minute)
		if _, err := database.ExecContext(ctx, `UPDATE accounts SET registration_started_at=$2 WHERE id=$1`, accountID, oldGeneration); err != nil {
			t.Fatal(err)
		}
		if _, err := database.ExecContext(ctx, `UPDATE member_activation_challenges SET created_at=$2,expires_at=$3,revoked_at=$4
			WHERE account_id=$1`, accountID, oldChallengeCreated, oldChallengeCreated.Add(10*time.Minute), expiredAt); err != nil {
			t.Fatal(err)
		}
		status, headers, body = registrationHTTP(t, client, baseURL, http.MethodPost, "/accounts/registrations", map[string]string{
			"displayName": "Restarted Member", "email": email, "password": "Initial1!Password",
		}, "")
		if status != http.StatusAccepted {
			t.Fatalf("expired generation restart status=%d body=%s", status, body)
		}
		assertLiveNoStore(t, headers)
		var restarted livePendingRegistration
		if err := json.Unmarshal(body, &restarted); err != nil || restarted.RegistrationRef == old.RegistrationRef || restarted.Delivery != "queued" {
			t.Fatalf("restart response=%s err=%v", body, err)
		}
		status, headers, body = registrationHTTP(t, client, baseURL, http.MethodPost, "/accounts/registrations/verification", map[string]string{
			"method": "password", "registrationRef": old.RegistrationRef, "code": oldCode, "password": "Resupplied2!Password",
		}, "")
		assertLiveRejected(t, status, headers, body)
		assertNoRefreshGrants(t, ctx, database, accountID)

		newCode := liveContractCodeFromFile(t, codeFile)
		status, headers, body = registrationHTTP(t, client, baseURL, http.MethodPost, "/accounts/registrations/verification", map[string]string{
			"method": "password", "registrationRef": restarted.RegistrationRef, "code": newCode, "password": "Resupplied2!Password",
		}, "")
		if status != http.StatusOK {
			t.Fatalf("restarted generation verification status=%d body=%s", status, body)
		}
		assertLiveSession(t, headers, body)
		assertRefreshGrantCount(t, ctx, database, accountID, 1)
	})

	t.Run("concurrent start and verify versus resend through HTTP", func(t *testing.T) {
		const email = "contract-concurrent-start@example.test"
		type response struct {
			status  int
			headers http.Header
			body    []byte
			err     error
		}
		start := func() response {
			status, headers, body, err := performRegistrationHTTP(client, baseURL, http.MethodPost, "/accounts/registrations", map[string]string{
				"displayName": "Concurrent Start", "email": email, "password": "Initial1!Password",
			}, "")
			return response{status: status, headers: headers, body: body, err: err}
		}
		gate := make(chan struct{})
		responses := make(chan response, 2)
		var wait sync.WaitGroup
		for range 2 {
			wait.Add(1)
			go func() {
				defer wait.Done()
				<-gate
				responses <- start()
			}()
		}
		close(gate)
		wait.Wait()
		close(responses)
		accepted, conflict := 0, 0
		for result := range responses {
			if result.err != nil {
				t.Fatalf("concurrent start request: %v", result.err)
			}
			switch result.status {
			case http.StatusAccepted:
				accepted++
			case http.StatusConflict:
				conflict++
			default:
				t.Fatalf("concurrent start status=%d body=%s", result.status, result.body)
			}
		}
		if accepted != 1 || conflict != 1 {
			t.Fatalf("concurrent start outcomes accepted=%d conflict=%d", accepted, conflict)
		}
		var accountID string
		if err := database.QueryRowContext(ctx, `SELECT id::text FROM accounts WHERE email=$1`, email).Scan(&accountID); err != nil {
			t.Fatal(err)
		}
		var challenges int
		if err := database.QueryRowContext(ctx, `SELECT count(*) FROM member_activation_challenges WHERE account_id=$1`, accountID).Scan(&challenges); err != nil || challenges != 1 {
			t.Fatalf("concurrent start challenges=%d err=%v", challenges, err)
		}

		const raceEmail = "contract-concurrent-activation@example.test"
		status, _, body := registrationHTTP(t, client, baseURL, http.MethodPost, "/accounts/registrations", map[string]string{
			"displayName": "Concurrent Activation", "email": raceEmail, "password": "Initial1!Password",
		}, "")
		if status != http.StatusAccepted {
			t.Fatalf("race registration status=%d body=%s", status, body)
		}
		var pending livePendingRegistration
		if err := json.Unmarshal(body, &pending); err != nil {
			t.Fatal(err)
		}
		code := liveContractCodeFromFile(t, codeFile)
		if err := database.QueryRowContext(ctx, `SELECT id::text FROM accounts WHERE email=$1`, raceEmail).Scan(&accountID); err != nil {
			t.Fatal(err)
		}
		generation := time.Now().UTC().Truncate(time.Microsecond).Add(-5 * time.Minute)
		challengeCreated := generation.Add(2 * time.Minute)
		if _, err := database.ExecContext(ctx, `UPDATE accounts SET registration_started_at=$2 WHERE id=$1`, accountID, generation); err != nil {
			t.Fatal(err)
		}
		if _, err := database.ExecContext(ctx, `UPDATE member_activation_challenges SET created_at=$2,expires_at=$3
			WHERE account_id=$1 AND consumed_at IS NULL AND revoked_at IS NULL`, accountID, challengeCreated, challengeCreated.Add(10*time.Minute)); err != nil {
			t.Fatal(err)
		}
		reference, err := refs.Issue(accountID, generation)
		if err != nil {
			t.Fatalf("issue registration reference for competing operations: %v", err)
		}
		pending.RegistrationRef = reference

		gate = make(chan struct{})
		verifyResult := make(chan response, 1)
		resendResult := make(chan response, 1)
		wait.Add(2)
		go func() {
			defer wait.Done()
			<-gate
			status, headers, body, err := performRegistrationHTTP(client, baseURL, http.MethodPost, "/accounts/registrations/verification", map[string]string{
				"method": "password", "registrationRef": pending.RegistrationRef, "code": code, "password": "Resupplied2!Password",
			}, "")
			verifyResult <- response{status: status, headers: headers, body: body, err: err}
		}()
		go func() {
			defer wait.Done()
			<-gate
			status, headers, body, err := performRegistrationHTTP(client, baseURL, http.MethodPost, "/accounts/registrations/resend", map[string]string{
				"registrationRef": pending.RegistrationRef,
			}, "")
			resendResult <- response{status: status, headers: headers, body: body, err: err}
		}()
		close(gate)
		wait.Wait()
		verified, resent := <-verifyResult, <-resendResult
		if verified.err != nil || resent.err != nil {
			t.Fatalf("verify/resend request errors verify=%v resend=%v", verified.err, resent.err)
		}
		switch {
		case verified.status == http.StatusOK && resent.status == http.StatusUnprocessableEntity:
			assertLiveSession(t, verified.headers, verified.body)
		case verified.status == http.StatusUnprocessableEntity && resent.status == http.StatusAccepted:
			var replacement livePendingRegistration
			if err := json.Unmarshal(resent.body, &replacement); err != nil || replacement.Delivery != "queued" {
				t.Fatalf("competing resend response=%s err=%v", resent.body, err)
			}
			newCode := liveContractCodeFromFile(t, codeFile)
			status, headers, body := registrationHTTP(t, client, baseURL, http.MethodPost, "/accounts/registrations/verification", map[string]string{
				"method": "password", "registrationRef": pending.RegistrationRef, "code": newCode, "password": "Resupplied2!Password",
			}, "")
			if status != http.StatusOK {
				t.Fatalf("verification with replacement code status=%d body=%s", status, body)
			}
			assertLiveSession(t, headers, body)
		default:
			t.Fatalf("verify/resend outcomes verify=%d (%s) resend=%d (%s)", verified.status, verified.body, resent.status, resent.body)
		}
		if err := database.QueryRowContext(ctx, `SELECT id::text FROM accounts WHERE email=$1`, raceEmail).Scan(&accountID); err != nil {
			t.Fatal(err)
		}
		assertRefreshGrantCount(t, ctx, database, accountID, 1)
		var state string
		if err := database.QueryRowContext(ctx, `SELECT status FROM accounts WHERE id=$1`, accountID).Scan(&state); err != nil || state != "active" {
			t.Fatalf("concurrent activation state=%q err=%v", state, err)
		}
	})
}

func registrationHTTP(t *testing.T, client *http.Client, baseURL, method, path string, payload any, cookie string) (int, http.Header, []byte) {
	t.Helper()
	status, headers, body, err := performRegistrationHTTP(client, baseURL, method, path, payload, cookie)
	if err != nil {
		t.Fatal(err)
	}
	return status, headers, body
}

func performRegistrationHTTP(client *http.Client, baseURL, method, path string, payload any, cookie string) (int, http.Header, []byte, error) {
	var requestBody []byte
	if payload != nil {
		var err error
		requestBody, err = json.Marshal(payload)
		if err != nil {
			return 0, nil, nil, err
		}
	}
	request, err := http.NewRequest(method, baseURL+path, bytes.NewReader(requestBody))
	if err != nil {
		return 0, nil, nil, err
	}
	request.Header.Set("Origin", liveContractOrigin)
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		request.Header.Set("Cookie", cookie)
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, nil, nil, err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return 0, nil, nil, err
	}
	return response.StatusCode, response.Header.Clone(), body, nil
}

func liveContractCodeFromFile(t *testing.T, path string) string {
	t.Helper()
	value, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read test-owned OTP capture: %v", err)
	}
	code := strings.TrimSpace(string(value))
	if len(code) != 6 {
		t.Fatalf("captured OTP has invalid length %d", len(code))
	}
	for _, digit := range code {
		if digit < '0' || digit > '9' {
			t.Fatalf("captured OTP is not decimal")
		}
	}
	return code
}

func assertLiveNoStore(t *testing.T, headers http.Header) {
	t.Helper()
	if headers.Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control=%q, want no-store", headers.Get("Cache-Control"))
	}
}

func assertLiveRejected(t *testing.T, status int, headers http.Header, body []byte) {
	t.Helper()
	if status != http.StatusUnprocessableEntity || headers.Get("Content-Type") != "application/problem+json" || headers.Get("Set-Cookie") != "" {
		t.Fatalf("rejected response status=%d headers=%v body=%s", status, headers, body)
	}
	assertLiveNoStore(t, headers)
	var problem struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(body, &problem); err != nil || problem.Type != "urn:tripmind:problem:verification-rejected" {
		t.Fatalf("rejection problem=%s err=%v", body, err)
	}
}

func assertLiveSession(t *testing.T, headers http.Header, body []byte) {
	t.Helper()
	if headers != nil {
		assertLiveNoStore(t, headers)
		if !strings.HasPrefix(headers.Get("Content-Type"), "application/json") || !strings.Contains(headers.Get("Set-Cookie"), "HttpOnly") {
			t.Fatalf("session headers=%v", headers)
		}
	}
	var session struct {
		Outcome     string `json:"outcome"`
		AccessToken string `json:"accessToken"`
		Account     struct {
			Role string `json:"role"`
		} `json:"account"`
	}
	if err := json.Unmarshal(body, &session); err != nil || session.Outcome != "signedIn" || session.AccessToken == "" || session.Account.Role != "member" {
		t.Fatalf("session response=%s err=%v", body, err)
	}
}

func assertNoRefreshGrants(t *testing.T, ctx context.Context, database *sql.DB, accountID string) {
	t.Helper()
	var grants int
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM refresh_grants WHERE account_id=$1`, accountID).Scan(&grants); err != nil || grants != 0 {
		t.Fatalf("refresh grants=%d err=%v", grants, err)
	}
}

func assertRefreshGrantCount(t *testing.T, ctx context.Context, database *sql.DB, accountID string, expected int) {
	t.Helper()
	var grants int
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM refresh_grants WHERE account_id=$1`, accountID).Scan(&grants); err != nil || grants != expected {
		t.Fatalf("refresh grants=%d, want %d, err=%v", grants, expected, err)
	}
}

func assertRegistrationJourneyPersistence(t *testing.T, ctx context.Context, database *sql.DB) {
	t.Helper()
	var accountID, status string
	var password sql.NullString
	if err := database.QueryRowContext(ctx, `SELECT id::text,status,password_hash FROM accounts WHERE email='contract-registration@example.test'`).Scan(&accountID, &status, &password); err != nil {
		t.Fatal(err)
	}
	var consumed, revoked, failures, grants, revokedGrants int
	if err := database.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE consumed_at IS NOT NULL),
		count(*) FILTER (WHERE revoked_at IS NOT NULL),COALESCE(sum(failed_attempts),0)::integer
		FROM member_activation_challenges WHERE account_id=$1`, accountID).Scan(&consumed, &revoked, &failures); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT count(*),count(*) FILTER (WHERE revoked_at IS NOT NULL)
		FROM refresh_grants WHERE account_id=$1`, accountID).Scan(&grants, &revokedGrants); err != nil {
		t.Fatal(err)
	}
	if status != "active" || !password.Valid || consumed != 1 || revoked != 1 || failures != 1 || grants != 2 || revokedGrants != 1 {
		t.Fatalf("registration journey persistence status=%s password=%t consumed=%d revoked=%d failures=%d grants=%d revokedGrants=%d",
			status, password.Valid, consumed, revoked, failures, grants, revokedGrants)
	}

	if err := database.QueryRowContext(ctx, `SELECT id::text,status,password_hash FROM accounts WHERE email='contract-failure-budget@example.test'`).Scan(&accountID, &status, &password); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT sum(failed_attempts)::integer,count(*) FILTER (WHERE consumed_at IS NOT NULL)
		FROM member_activation_challenges WHERE account_id=$1`, accountID).Scan(&failures, &consumed); err != nil {
		t.Fatal(err)
	}
	var rejectedGrants int
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM refresh_grants WHERE account_id=$1`, accountID).Scan(&rejectedGrants); err != nil {
		t.Fatal(err)
	}
	if status != "pending_activation" || password.Valid || failures != 5 || consumed != 0 || rejectedGrants != 0 {
		t.Fatalf("failure-budget persistence status=%s password=%t failures=%d consumed=%d grants=%d",
			status, password.Valid, failures, consumed, rejectedGrants)
	}
}

func retryAfter(t *testing.T, headers http.Header) int {
	t.Helper()
	var seconds int
	if _, err := fmt.Sscan(headers.Get("Retry-After"), &seconds); err != nil {
		return 0
	}
	return seconds
}
