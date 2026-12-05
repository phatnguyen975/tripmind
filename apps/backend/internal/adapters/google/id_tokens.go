// Package google verifies Google Identity Services ID tokens.
package google

import (
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	maxTokenLength           = 8192
	maxKeysResponse          = 1 << 20
	maxPictureURL            = 2048
	jwksHTTPTimeout          = 5 * time.Second
	clockLeeway              = 30 * time.Second
	defaultJWKSCacheLifetime = 5 * time.Minute
)

var ErrInvalidIDToken = errors.New("invalid google id token")

// Identity is the verified Google identity used by account operations. Email
// is populated only when Google verifies it; EmailAuthoritative indicates that
// Google is authoritative for current control of that address.
type Identity struct {
	Subject            string
	Name               string
	Email              string
	EmailVerified      bool
	EmailAuthoritative bool
	PictureURL         *string
}

// IDTokenVerifier validates Google ID tokens against a cached certificate set.
// It is safe for concurrent use.
type IDTokenVerifier struct {
	clientID string
	jwksURL  string
	client   *http.Client

	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	expiresAt time.Time
}

func NewIDTokenVerifier(clientID, jwksURL string, client *http.Client) *IDTokenVerifier {
	if client == nil {
		client = &http.Client{Timeout: jwksHTTPTimeout}
	}
	return &IDTokenVerifier{clientID: clientID, jwksURL: jwksURL, client: client}
}

func (v *IDTokenVerifier) Verify(ctx context.Context, raw string, nonce [32]byte, now time.Time) (Identity, error) {
	if len(raw) == 0 || len(raw) > maxTokenLength || v.clientID == "" || v.jwksURL == "" {
		return Identity{}, ErrInvalidIDToken
	}
	claims := &idTokenClaims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(token *jwt.Token) (any, error) {
		return v.signingKey(ctx, token, now)
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithAudience(v.clientID),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithLeeway(clockLeeway),
		jwt.WithTimeFunc(func() time.Time { return now }),
	)
	if err != nil || !token.Valid || !googleIssuer(claims.Issuer) ||
		claims.Subject == "" || !nonceMatches(claims.Nonce, nonce) ||
		(claims.AuthorizedParty != "" && claims.AuthorizedParty != v.clientID) ||
		(len(claims.Audience) > 1 && claims.AuthorizedParty == "") {
		return Identity{}, ErrInvalidIDToken
	}

	identity := Identity{Subject: claims.Subject, Name: claims.Name, PictureURL: safePicture(claims.Picture)}
	if email, ok := claims.Email.(string); ok && claims.EmailVerified == true {
		identity.Email = email
		identity.EmailVerified = email != ""
		identity.EmailAuthoritative = email != "" && googleControlsEmail(email, claims.HostedDomain)
	}
	return identity, nil
}

func googleControlsEmail(email, hostedDomain string) bool {
	if strings.TrimSpace(hostedDomain) != "" {
		return true
	}
	_, domain, ok := strings.Cut(email, "@")
	return ok && strings.EqualFold(domain, "gmail.com")
}

func googleIssuer(issuer string) bool {
	return issuer == "accounts.google.com" || issuer == "https://accounts.google.com"
}

func nonceMatches(nonce string, expected [32]byte) bool {
	if nonce == "" {
		return false
	}
	digest := sha256.Sum256([]byte(nonce))
	return subtle.ConstantTimeCompare(digest[:], expected[:]) == 1
}

func safePicture(raw string) *string {
	if raw == "" || len(raw) > maxPictureURL || strings.ContainsAny(raw, " \t\r\n") {
		return nil
	}
	picture, err := url.Parse(raw)
	if err != nil || picture.Scheme != "https" || picture.Hostname() == "" || picture.User != nil {
		return nil
	}
	return &raw
}

type idTokenClaims struct {
	jwt.RegisteredClaims
	AuthorizedParty string `json:"azp"`
	Nonce           string `json:"nonce"`
	Email           any    `json:"email"`
	EmailVerified   any    `json:"email_verified"`
	HostedDomain    string `json:"hd"`
	Name            string `json:"name"`
	Picture         string `json:"picture"`
}

func (v *IDTokenVerifier) signingKey(ctx context.Context, token *jwt.Token, now time.Time) (*rsa.PublicKey, error) {
	kid, _ := token.Header["kid"].(string)
	if kid == "" {
		return nil, ErrInvalidIDToken
	}
	if key := v.cachedKey(kid, now); key != nil {
		return key, nil
	}
	key, err := v.refresh(ctx, now, kid)
	if err != nil {
		return nil, ErrInvalidIDToken
	}
	if key != nil {
		return key, nil
	}
	return nil, ErrInvalidIDToken
}

func (v *IDTokenVerifier) cachedKey(kid string, now time.Time) *rsa.PublicKey {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.keys == nil || !now.Before(v.expiresAt) {
		return nil
	}
	return v.keys[kid]
}

func (v *IDTokenVerifier) refresh(ctx context.Context, now time.Time, kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.keys != nil && now.Before(v.expiresAt) && v.keys[kid] != nil {
		return v.keys[kid], nil
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, v.jwksURL, nil)
	if err != nil {
		return nil, ErrInvalidIDToken
	}
	response, err := v.client.Do(request)
	if err != nil {
		return nil, ErrInvalidIDToken
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, ErrInvalidIDToken
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxKeysResponse+1))
	if err != nil || len(body) > maxKeysResponse {
		return nil, ErrInvalidIDToken
	}
	keys, err := parseCertificates(body)
	if err != nil {
		return nil, ErrInvalidIDToken
	}
	key := keys[kid]
	lifetime := jwksCacheLifetime(response.Header)
	if lifetime > 0 {
		v.keys = keys
		v.expiresAt = now.Add(lifetime)
	} else {
		v.keys = nil
		v.expiresAt = time.Time{}
	}
	return key, nil
}

func jwksCacheLifetime(header http.Header) time.Duration {
	var maxAge time.Duration
	hasMaxAge := false
	for _, directive := range strings.Split(strings.Join(header.Values("Cache-Control"), ","), ",") {
		name, value, found := strings.Cut(strings.TrimSpace(directive), "=")
		name = strings.TrimSpace(name)
		if strings.EqualFold(name, "no-store") || strings.EqualFold(name, "no-cache") {
			return 0
		}
		if !found || !strings.EqualFold(name, "max-age") {
			continue
		}
		if hasMaxAge {
			return 0
		}
		value = strings.Trim(value, "\"")
		seconds, err := strconv.ParseInt(value, 10, 64)
		if err != nil || seconds < 0 || seconds > int64((1<<63-1)/int64(time.Second)) {
			return 0
		}
		maxAge = time.Duration(seconds) * time.Second
		hasMaxAge = true
	}
	if hasMaxAge {
		return maxAge
	}
	return defaultJWKSCacheLifetime
}

type certificateSet struct {
	Keys []struct {
		KeyType   string `json:"kty"`
		Use       string `json:"use"`
		Algorithm string `json:"alg"`
		KeyID     string `json:"kid"`
		Modulus   string `json:"n"`
		Exponent  string `json:"e"`
	} `json:"keys"`
}

func parseCertificates(body []byte) (map[string]*rsa.PublicKey, error) {
	var set certificateSet
	if err := json.Unmarshal(body, &set); err != nil || len(set.Keys) == 0 {
		return nil, ErrInvalidIDToken
	}
	keys := make(map[string]*rsa.PublicKey, len(set.Keys))
	for _, certificate := range set.Keys {
		if certificate.KeyType != "RSA" || certificate.KeyID == "" ||
			(certificate.Use != "" && certificate.Use != "sig") ||
			(certificate.Algorithm != "" && certificate.Algorithm != "RS256") {
			continue
		}
		key, err := rsaPublicKey(certificate.Modulus, certificate.Exponent)
		if err != nil {
			continue
		}
		keys[certificate.KeyID] = key
	}
	if len(keys) == 0 {
		return nil, ErrInvalidIDToken
	}
	return keys, nil
}

func rsaPublicKey(modulus, exponent string) (*rsa.PublicKey, error) {
	n, err := base64.RawURLEncoding.DecodeString(modulus)
	if err != nil || len(n) == 0 {
		return nil, ErrInvalidIDToken
	}
	e, err := base64.RawURLEncoding.DecodeString(exponent)
	if err != nil || len(e) == 0 || len(e) > 4 {
		return nil, ErrInvalidIDToken
	}
	value := 0
	for _, b := range e {
		value = value<<8 | int(b)
	}
	if value < 3 {
		return nil, ErrInvalidIDToken
	}
	return &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: value}, nil
}
