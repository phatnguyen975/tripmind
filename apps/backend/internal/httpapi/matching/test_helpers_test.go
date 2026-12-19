package matchingapi_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	matchingapi "github.com/phatnguyen975/tripmind/backend/internal/httpapi/matching"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

type stubAuthorityStore struct {
	accounts map[string]accounts.Authority
}

func (s stubAuthorityStore) FindCurrentAuthority(_ context.Context, accountID string) (accounts.Authority, error) {
	a, ok := s.accounts[accountID]
	if !ok {
		return accounts.Authority{}, errors.New("account not found")
	}
	return a, nil
}

func newTestRouter(t *testing.T, svc matchingapi.Services) (http.Handler, accounts.AccessTokens) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x42}, 32))
	svc.Authorization.Tokens = tokens
	router := httpapi.NewRouter("")
	matchingapi.RegisterRoutes(router, svc)
	return router, tokens
}

func issueTestToken(t *testing.T, tokens accounts.AccessTokens, accountID string) string {
	t.Helper()
	tok, err := tokens.Issue(accountID, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return tok
}
