package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRouterUsesPeerAddressByDefault(t *testing.T) {
	router := NewRouter("")
	router.GET("/peer", func(c *gin.Context) {
		c.String(http.StatusOK, c.ClientIP())
	})
	request := httptest.NewRequest(http.MethodGet, "/peer", nil)
	request.RemoteAddr = "192.0.2.10:1234"
	request.Header.Set("X-Forwarded-For", "192.0.2.20")
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if got, want := response.Body.String(), "192.0.2.10"; got != want {
		t.Errorf("client address = %q, want %q", got, want)
	}
}

func TestRouterRecoversHandlerPanic(t *testing.T) {
	router := NewRouter("")
	router.GET("/failure", func(*gin.Context) { panic("handler failure") })

	request := httptest.NewRequest(http.MethodGet, "/failure", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError ||
		!strings.Contains(response.Body.String(), "urn:tripmind:problem:internal-error") ||
		strings.Contains(response.Body.String(), "handler failure") {
		t.Errorf("response = (%d, %q), want a safe problem response", response.Code, response.Body.String())
	}
}
