package accounts

import (
	"bytes"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	AccessTokenLifetime   = 10 * time.Minute
	RefreshFamilyLifetime = 7 * 24 * time.Hour
	accessTokenIssuer     = "tripmind"
	accessTokenAudience   = "tripmind-api"
	accessTokenType       = "at+jwt"
)

var ErrInvalidAccessToken = errors.New("invalid access token")

type accessClaims struct {
	jwt.RegisteredClaims
	AuthVersion int64 `json:"ver"`
}

type AccessTokens struct {
	key []byte
}

func NewAccessTokens(key []byte) AccessTokens {
	return AccessTokens{key: bytes.Clone(key)}
}

func (a AccessTokens) Issue(accountID string, version int64, now time.Time) (string, error) {
	if len(a.key) < 32 || accountID == "" || version < 1 {
		return "", ErrInvalidAccessToken
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: accessTokenIssuer, Subject: accountID, Audience: jwt.ClaimStrings{accessTokenAudience},
			IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(AccessTokenLifetime)),
		},
		AuthVersion: version,
	})
	token.Header["typ"] = accessTokenType
	return token.SignedString(a.key)
}

func (a AccessTokens) Verify(raw string, now time.Time) (string, int64, error) {
	if len(a.key) < 32 {
		return "", 0, ErrInvalidAccessToken
	}
	claims := &accessClaims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(token *jwt.Token) (any, error) {
		if token.Header["typ"] != accessTokenType {
			return nil, ErrInvalidAccessToken
		}
		return a.key, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(accessTokenIssuer), jwt.WithAudience(accessTokenAudience),
		jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithTimeFunc(func() time.Time { return now }))
	if err != nil || !token.Valid || claims.Subject == "" || claims.AuthVersion < 1 {
		return "", 0, ErrInvalidAccessToken
	}
	return claims.Subject, claims.AuthVersion, nil
}
