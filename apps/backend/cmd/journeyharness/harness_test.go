package main

import (
	"context"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"net/smtp"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/google"
)

func TestSMTPCaptureExtractsLatestCodeAndRecoveryLink(t *testing.T) {
	capture, err := startSMTPCapture()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = capture.Close() }()

	if err := smtp.SendMail(capture.Address(), nil, "noreply@example.test", []string{"linh@example.test"},
		[]byte("Subject: Verify\r\n\r\nYour TripMind verification code is: 042198\r\n")); err != nil {
		t.Fatal(err)
	}
	if err := smtp.SendMail(capture.Address(), nil, "noreply@example.test", []string{"linh@example.test"},
		[]byte("Subject: Reset\r\n\r\nOpen https://app.example.test/reset-password?token=abc_123-XYZ to reset.\r\n")); err != nil {
		t.Fatal(err)
	}

	got := capture.Latest("linh@example.test")
	if got.Code != "042198" {
		t.Fatalf("captured code = %q, want 042198", got.Code)
	}
	if got.RecoveryLink != "https://app.example.test/reset-password?token=abc_123-XYZ" {
		t.Fatalf("captured recovery link = %q", got.RecoveryLink)
	}
	if got.MessageCount != 2 {
		t.Fatalf("message count = %d, want 2", got.MessageCount)
	}
	if got.LastBody == "" {
		t.Fatal("expected non-empty LastBody")
	}

	if err := smtp.SendMail(capture.Address(), nil, "noreply@example.test", []string{"suspended@example.test"},
		[]byte("Subject: Account suspended\r\n\r\nReason: Repeated spam reports\r\n")); err != nil {
		t.Fatal(err)
	}
	suspended := capture.Latest("suspended@example.test")
	if suspended.MessageCount != 1 {
		t.Fatalf("suspended message count = %d, want 1", suspended.MessageCount)
	}
	if suspended.LastBody == "" {
		t.Fatal("expected suspended LastBody to be recorded")
	}
}

func TestGoogleStubSignsTokensAcceptedByIDTokenVerifier(t *testing.T) {
	const clientID = "journey-google-client.apps.googleusercontent.com"
	stub, err := newGoogleStub(clientID)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(stub.JWKSHandler())
	defer server.Close()

	verifier := google.NewIDTokenVerifier(clientID, server.URL+"/certs", &http.Client{Timeout: 2 * time.Second})
	now := time.Now().UTC()
	nonce := "test-nonce-123"
	nonceDigest := sha256.Sum256([]byte(nonce))

	token, err := stub.SignToken(signTokenRequest{
		Profile: "verified",
		Nonce:   nonce,
		Subject: "google-sub-1",
		Email:   "linh@gmail.com",
		Name:    "Linh",
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := verifier.Verify(context.Background(), token, nonceDigest, now)
	if err != nil {
		t.Fatalf("verify verified token: %v", err)
	}
	if identity.Subject != "google-sub-1" || !identity.EmailVerified || !identity.EmailAuthoritative || identity.PictureURL == nil {
		t.Fatalf("unexpected verified identity: %#v", identity)
	}

	noPicToken, err := stub.SignToken(signTokenRequest{
		Profile: "no-picture",
		Nonce:   nonce,
		Subject: "google-sub-2",
		Email:   "nopic@gmail.com",
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	noPicIdentity, err := verifier.Verify(context.Background(), noPicToken, nonceDigest, now)
	if err != nil || noPicIdentity.PictureURL != nil || !noPicIdentity.EmailVerified {
		t.Fatalf("unexpected no-picture identity: %#v, err=%v", noPicIdentity, err)
	}

	noEmailToken, err := stub.SignToken(signTokenRequest{
		Profile: "no-email",
		Nonce:   nonce,
		Subject: "google-sub-3",
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	noEmailIdentity, err := verifier.Verify(context.Background(), noEmailToken, nonceDigest, now)
	if err != nil || noEmailIdentity.EmailVerified || noEmailIdentity.Email != "" {
		t.Fatalf("unexpected no-email identity: %#v, err=%v", noEmailIdentity, err)
	}

	unverifiedToken, err := stub.SignToken(signTokenRequest{
		Profile: "unverified",
		Nonce:   nonce,
		Subject: "google-sub-4",
		Email:   "bad@gmail.com",
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.Verify(context.Background(), unverifiedToken, nonceDigest, now); err == nil {
		t.Fatal("expected unverified token to be rejected by IDTokenVerifier")
	}
}

func TestLogsRouteReturnsOnlyEntriesAfterCursor(t *testing.T) {
	logs, err := newLogBuffer("")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerSystemControlRoutes(mux, logs)
	get := func(target string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		return rec
	}

	_, _ = logs.Write([]byte("before\n"))
	cursor := get("/logs").Header().Get("X-Log-Offset")
	if cursor != "7" {
		t.Fatalf("X-Log-Offset = %q, want 7", cursor)
	}
	_, _ = logs.Write([]byte("after\n"))

	rec := get("/logs?since=" + cursor)
	if rec.Body.String() != "after\n" || rec.Header().Get("X-Log-Offset") != "13" {
		t.Fatalf("since %s = %q (offset %s)", cursor, rec.Body.String(), rec.Header().Get("X-Log-Offset"))
	}
	if body := get("/logs?since=999").Body.String(); body != "" {
		t.Fatalf("since past end = %q, want empty", body)
	}
	if code := get("/logs?since=-1").Code; code != http.StatusBadRequest {
		t.Fatalf("negative since status = %d, want 400", code)
	}
}

func TestMediaStubServesImagesAndTogglesFailures(t *testing.T) {
	stub := newMediaStub()
	server := httptest.NewServer(stub.Handler())
	defer server.Close()

	resp, err := http.Get(server.URL + "/hcm-r1/places/p002/0.jpg")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("default media status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "image/png" {
		t.Fatalf("Content-Type = %q, want image/png", ct)
	}

	stub.SetFailure("hcm-r1/places/p002/0.jpg", http.StatusNotFound)
	failResp, err := http.Get(server.URL + "/hcm-r1/places/p002/0.jpg")
	if err != nil {
		t.Fatal(err)
	}
	_ = failResp.Body.Close()
	if failResp.StatusCode != http.StatusNotFound {
		t.Fatalf("failed media status = %d, want 404", failResp.StatusCode)
	}

	stub.ClearFailures()
	okResp, err := http.Get(server.URL + "/hcm-r1/places/p002/0.jpg")
	if err != nil {
		t.Fatal(err)
	}
	_ = okResp.Body.Close()
	if okResp.StatusCode != http.StatusOK {
		t.Fatalf("restored media status = %d, want 200", okResp.StatusCode)
	}
}
