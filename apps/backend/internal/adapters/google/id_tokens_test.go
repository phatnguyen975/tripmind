package google

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testClientID = "test-client.apps.googleusercontent.com"

type testSigner struct {
	key *rsa.PrivateKey
	kid string
}

func newTestSigner(t *testing.T, kid string) testSigner {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return testSigner{key: key, kid: kid}
}

func (s testSigner) jwk() map[string]any {
	return map[string]any{
		"kty": "RSA", "use": "sig", "alg": "RS256", "kid": s.kid,
		"n": base64.RawURLEncoding.EncodeToString(s.key.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(s.key.E)).Bytes()),
	}
}

func (s testSigner) token(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = s.kid
	raw, err := token.SignedString(s.key)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func jwksServer(t *testing.T, counter *atomic.Int32, keys func() []map[string]any) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if counter != nil {
			counter.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys()})
	}))
	t.Cleanup(server.Close)
	return server
}

func testClaims(now time.Time, nonce string) jwt.MapClaims {
	return jwt.MapClaims{
		"iss": "https://accounts.google.com", "aud": testClientID, "sub": "google-subject",
		"exp": now.Add(5 * time.Minute).Unix(), "iat": now.Unix(), "nonce": nonce,
	}
}

func nonceDigest(nonce string) [32]byte {
	return sha256.Sum256([]byte(nonce))
}

func TestIDTokenVerifierAcceptsVerifiedIdentity(t *testing.T) {
	now := time.Date(2030, 6, 7, 8, 9, 10, 0, time.UTC)
	signer := newTestSigner(t, "key-1")
	server := jwksServer(t, nil, func() []map[string]any { return []map[string]any{signer.jwk()} })
	verifier := NewIDTokenVerifier(testClientID, server.URL, server.Client())

	const nonce = "synthetic-nonce"
	claims := testClaims(now, nonce)
	claims["name"] = "Linh Google"
	claims["email"] = "Linh@Example.Test"
	claims["email_verified"] = true
	claims["picture"] = "https://lh3.googleusercontent.com/avatar"
	identity, err := verifier.Verify(context.Background(), signer.token(t, claims), nonceDigest(nonce), now)
	if err != nil {
		t.Fatalf("verify valid token: %v", err)
	}
	if identity.Subject != "google-subject" || identity.Name != "Linh Google" || !identity.EmailVerified ||
		identity.Email != "Linh@Example.Test" || identity.PictureURL == nil ||
		*identity.PictureURL != "https://lh3.googleusercontent.com/avatar" {
		t.Fatalf("verified identity = %#v", identity)
	}
}

func TestIDTokenVerifierDistinguishesUnverifiedEmail(t *testing.T) {
	now := time.Date(2030, 6, 7, 8, 9, 10, 0, time.UTC)
	signer := newTestSigner(t, "key-1")
	server := jwksServer(t, nil, func() []map[string]any { return []map[string]any{signer.jwk()} })
	verifier := NewIDTokenVerifier(testClientID, server.URL, server.Client())

	for _, tc := range []struct {
		name          string
		email         any
		emailVerified any
	}{
		{"missing email", nil, true},
		{"missing verification", "linh@example.test", nil},
		{"unverified email", "linh@example.test", false},
		{"non-boolean verification", "linh@example.test", "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := testClaims(now, "nonce")
			if tc.email != nil {
				claims["email"] = tc.email
			}
			if tc.emailVerified != nil {
				claims["email_verified"] = tc.emailVerified
			}
			identity, err := verifier.Verify(context.Background(), signer.token(t, claims), nonceDigest("nonce"), now)
			if err != nil {
				t.Fatalf("verify token: %v", err)
			}
			if identity.EmailVerified || identity.Email != "" {
				t.Fatalf("unverified identity = %#v", identity)
			}
		})
	}
}

func TestIDTokenVerifierIgnoresUnsafePictures(t *testing.T) {
	now := time.Date(2030, 6, 7, 8, 9, 10, 0, time.UTC)
	signer := newTestSigner(t, "key-1")
	server := jwksServer(t, nil, func() []map[string]any { return []map[string]any{signer.jwk()} })
	verifier := NewIDTokenVerifier(testClientID, server.URL, server.Client())

	for _, picture := range []string{
		"http://lh3.googleusercontent.com/avatar",
		"https://user:secret@lh3.googleusercontent.com/avatar",
		"https:///avatar",
		"not-a-url",
		"https://lh3.googleusercontent.com/" + strings.Repeat("a", 2100),
	} {
		claims := testClaims(now, "nonce")
		claims["picture"] = picture
		identity, err := verifier.Verify(context.Background(), signer.token(t, claims), nonceDigest("nonce"), now)
		if err != nil {
			t.Fatalf("verify token with unsafe picture: %v", err)
		}
		if identity.PictureURL != nil {
			t.Fatalf("unsafe picture accepted: %q", *identity.PictureURL)
		}
	}
}

func TestIDTokenVerifierRejectsInvalidProof(t *testing.T) {
	now := time.Date(2030, 6, 7, 8, 9, 10, 0, time.UTC)
	signer := newTestSigner(t, "key-1")
	other := newTestSigner(t, "key-2")
	server := jwksServer(t, nil, func() []map[string]any { return []map[string]any{signer.jwk()} })
	verifier := NewIDTokenVerifier(testClientID, server.URL, server.Client())
	valid := func() jwt.MapClaims { return testClaims(now, "nonce") }

	for _, tc := range []struct {
		name   string
		token  func() string
		digest [32]byte
	}{
		{"wrong audience", func() string {
			claims := valid()
			claims["aud"] = "other-client"
			return signer.token(t, claims)
		}, nonceDigest("nonce")},
		{"wrong issuer", func() string {
			claims := valid()
			claims["iss"] = "https://issuer.example.test"
			return signer.token(t, claims)
		}, nonceDigest("nonce")},
		{"expired", func() string {
			claims := valid()
			claims["exp"] = now.Add(-time.Minute).Unix()
			claims["iat"] = now.Add(-time.Hour).Unix()
			return signer.token(t, claims)
		}, nonceDigest("nonce")},
		{"missing subject", func() string {
			claims := valid()
			delete(claims, "sub")
			return signer.token(t, claims)
		}, nonceDigest("nonce")},
		{"missing nonce", func() string {
			claims := valid()
			delete(claims, "nonce")
			return signer.token(t, claims)
		}, nonceDigest("nonce")},
		{"nonce mismatch", func() string { return signer.token(t, valid()) }, nonceDigest("other-nonce")},
		{"unknown signing key", func() string { return other.token(t, valid()) }, nonceDigest("nonce")},
		{"malformed token", func() string { return "not-a-jwt" }, nonceDigest("nonce")},
		{"oversized token", func() string {
			claims := valid()
			claims["email"] = string(make([]byte, 9000))
			return signer.token(t, claims)
		}, nonceDigest("nonce")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := verifier.Verify(context.Background(), tc.token(), tc.digest, now); !errors.Is(err, ErrInvalidIDToken) {
				t.Fatalf("verify error = %v, want rejected proof", err)
			}
		})
	}
}

func TestIDTokenVerifierRefreshesCertificatesForNewKey(t *testing.T) {
	now := time.Date(2030, 6, 7, 8, 9, 10, 0, time.UTC)
	first := newTestSigner(t, "key-1")
	second := newTestSigner(t, "key-2")
	var calls atomic.Int32
	current := first
	server := jwksServer(t, &calls, func() []map[string]any {
		return []map[string]any{current.jwk()}
	})
	verifier := NewIDTokenVerifier(testClientID, server.URL, server.Client())

	if _, err := verifier.Verify(context.Background(), first.token(t, testClaims(now, "nonce")), nonceDigest("nonce"), now); err != nil {
		t.Fatalf("verify first key: %v", err)
	}
	current = second
	if _, err := verifier.Verify(context.Background(), second.token(t, testClaims(now, "nonce")), nonceDigest("nonce"), now); err != nil {
		t.Fatalf("verify rotated key: %v", err)
	}
	if calls.Load() < 2 {
		t.Fatalf("certificate fetches = %d, want a refresh for the rotated key", calls.Load())
	}
}

func TestIDTokenVerifierFailsClosedWhenCertificatesAreUnavailable(t *testing.T) {
	now := time.Date(2030, 6, 7, 8, 9, 10, 0, time.UTC)
	signer := newTestSigner(t, "key-1")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)
	verifier := NewIDTokenVerifier(testClientID, server.URL, server.Client())
	if _, err := verifier.Verify(context.Background(), signer.token(t, testClaims(now, "nonce")), nonceDigest("nonce"), now); !errors.Is(err, ErrInvalidIDToken) {
		t.Fatalf("verify without certificates error = %v, want rejected proof", err)
	}
}

func TestIDTokenVerifierAcceptsBothGoogleIssuers(t *testing.T) {
	now := time.Date(2030, 6, 7, 8, 9, 10, 0, time.UTC)
	signer := newTestSigner(t, "key-1")
	server := jwksServer(t, nil, func() []map[string]any { return []map[string]any{signer.jwk()} })
	verifier := NewIDTokenVerifier(testClientID, server.URL, server.Client())
	for _, issuer := range []string{"accounts.google.com", "https://accounts.google.com"} {
		claims := testClaims(now, "nonce")
		claims["iss"] = issuer
		if _, err := verifier.Verify(context.Background(), signer.token(t, claims), nonceDigest("nonce"), now); err != nil {
			t.Fatalf("issuer %q rejected: %v", issuer, err)
		}
	}
}
