package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestTrustedOriginRejectsAbsentOrigin(t *testing.T) {
	router := gin.New()
	router.POST("/session", trustedOrigin("https://app.example.test"), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/session", nil))
	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", response.Code)
	}
}

func TestRouterCORS(t *testing.T) {
	const origin = "http://127.0.0.1:5173"
	router := NewRouter(origin)
	router.POST("/session", trustedOrigin(origin), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	for _, method := range []string{http.MethodPost, http.MethodOptions} {
		request := httptest.NewRequest(method, "/session", nil)
		request.Header.Set("Origin", origin)
		if method == http.MethodOptions {
			request.Header.Set("Access-Control-Request-Method", http.MethodPost)
			request.Header.Set("Access-Control-Request-Headers", "content-type")
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != 204 || response.Header().Get("Access-Control-Allow-Origin") != origin ||
			response.Header().Get("Access-Control-Allow-Credentials") != "true" {
			t.Fatalf("%s returned %d with headers %v", method, response.Code, response.Header())
		}
	}
}
