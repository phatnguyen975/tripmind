package main

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const journeyGoogleKeyID = "tripmind-journey-key-1"

type signTokenRequest struct {
	Profile string `json:"profile"`
	Nonce   string `json:"nonce"`
	Subject string `json:"subject"`
	Email   string `json:"email"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
}

type googleStub struct {
	clientID     string
	trustedKey   *rsa.PrivateKey
	untrustedKey *rsa.PrivateKey
	jwksPayload  []byte
}

func newGoogleStub(clientID string) (*googleStub, error) {
	trustedKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("generate trusted google key: %w", err)
	}
	untrustedKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("generate untrusted google key: %w", err)
	}
	jwks := map[string]any{
		"keys": []map[string]any{
			{
				"kty": "RSA",
				"use": "sig",
				"alg": "RS256",
				"kid": journeyGoogleKeyID,
				"n":   base64.RawURLEncoding.EncodeToString(trustedKey.N.Bytes()),
				"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(trustedKey.E)).Bytes()),
			},
		},
	}
	payload, err := json.Marshal(jwks)
	if err != nil {
		return nil, err
	}
	return &googleStub{
		clientID:     clientID,
		trustedKey:   trustedKey,
		untrustedKey: untrustedKey,
		jwksPayload:  payload,
	}, nil
}

func (g *googleStub) JWKSHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/certs", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "max-age=60")
		_, _ = w.Write(g.jwksPayload)
	})
	return mux
}

func (g *googleStub) SignToken(req signTokenRequest, now time.Time) (string, error) {
	subject := req.Subject
	if subject == "" {
		subject = "journey-google-sub"
	}
	claims := jwt.MapClaims{
		"iss":   "https://accounts.google.com",
		"aud":   g.clientID,
		"azp":   g.clientID,
		"sub":   subject,
		"nonce": req.Nonce,
		"iat":   now.Add(-5 * time.Second).Unix(),
		"exp":   now.Add(5 * time.Minute).Unix(),
	}

	signingKey := g.trustedKey
	switch req.Profile {
	case "verified":
		email := req.Email
		if email == "" {
			email = subject + "@gmail.com"
		}
		name := req.Name
		if name == "" {
			name = "Journey Google Member"
		}
		picture := req.Picture
		if picture == "" {
			picture = "https://example.test/avatars/" + subject + ".png"
		}
		claims["email"] = email
		claims["email_verified"] = true
		claims["name"] = name
		claims["picture"] = picture
	case "no-picture":
		email := req.Email
		if email == "" {
			email = subject + "@gmail.com"
		}
		claims["email"] = email
		claims["email_verified"] = true
		if req.Name != "" {
			claims["name"] = req.Name
		}
	case "no-email":
		if req.Name != "" {
			claims["name"] = req.Name
		}
	case "unverified":
		signingKey = g.untrustedKey
		if req.Email != "" {
			claims["email"] = req.Email
		}
		claims["email_verified"] = false
	default:
		return "", fmt.Errorf("unknown google token profile %q", req.Profile)
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = journeyGoogleKeyID
	return token.SignedString(signingKey)
}
