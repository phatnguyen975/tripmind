package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestTrustedOriginRejectsAbsentOrigin(t *testing.T) {
	router := gin.New()
	router.POST("/session", TrustedOrigin("https://app.example.test"), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/session", nil))
	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", response.Code)
	}
}

// patchRouter serves a PATCH route on the router that browser preflights reach,
// and reports whether its handler ran.
func patchRouter(origin string) (*gin.Engine, *bool) {
	ran := new(bool)
	router := NewRouter(origin)
	router.PATCH("/groups/:groupId", func(c *gin.Context) {
		*ran = true
		c.Status(http.StatusOK)
	})
	return router, ran
}

// TestRouterCORSPreflightAllowsPatch covers FEAT-003-T01.6-AC-01: a browser on
// the configured origin may preflight and send PATCH.
func TestRouterCORSPreflightAllowsPatch(t *testing.T) {
	const origin = "http://127.0.0.1:5173"
	router, _ := patchRouter(origin)

	request := httptest.NewRequest(http.MethodOptions, "/groups/0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", nil)
	request.Header.Set("Origin", origin)
	request.Header.Set("Access-Control-Request-Method", http.MethodPatch)
	request.Header.Set("Access-Control-Request-Headers", "authorization, content-type")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", response.Code)
	}
	header := response.Header()
	if header.Get("Access-Control-Allow-Origin") != origin || header.Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("preflight origin headers = %v", header)
	}
	allowed := map[string]bool{}
	for _, method := range strings.Split(header.Get("Access-Control-Allow-Methods"), ", ") {
		allowed[method] = true
	}
	for _, method := range []string{"GET", "POST", "PUT", "DELETE", "PATCH"} {
		if !allowed[method] {
			t.Errorf("Access-Control-Allow-Methods = %q, missing %s", header.Get("Access-Control-Allow-Methods"), method)
		}
	}
	if got := header.Get("Access-Control-Allow-Headers"); got != "Authorization, Content-Type, Idempotency-Key" {
		t.Errorf("Access-Control-Allow-Headers = %q, want Authorization, Content-Type, Idempotency-Key", got)
	}
}

func TestRouterCORSPreflightAllowsScheduleSave(t *testing.T) {
	const origin = "http://127.0.0.1:5173"
	router := NewRouter(origin)
	router.POST("/schedules", func(c *gin.Context) {
		c.Status(http.StatusCreated)
	})

	request := httptest.NewRequest(http.MethodOptions, "/schedules", nil)
	request.Header.Set("Origin", origin)
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	request.Header.Set(
		"Access-Control-Request-Headers",
		"authorization, content-type, idempotency-key",
	)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", response.Code)
	}
	if got, want := response.Header().Get("Access-Control-Allow-Headers"),
		"Authorization, Content-Type, Idempotency-Key"; got != want {
		t.Errorf("Access-Control-Allow-Headers = %q, want %q", got, want)
	}
}

// TestRouterCORSPatchKeepsOriginRules covers FEAT-003-T01.6-AC-02: other
// origins gain nothing, and an actual PATCH from the configured origin still
// reaches its handler with the origin headers.
func TestRouterCORSPatchKeepsOriginRules(t *testing.T) {
	const origin = "http://127.0.0.1:5173"

	for name, sent := range map[string]string{"another origin": "https://other.example.test", "no origin": ""} {
		t.Run("preflight with "+name, func(t *testing.T) {
			router, ran := patchRouter(origin)
			request := httptest.NewRequest(http.MethodOptions, "/groups/0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", nil)
			if sent != "" {
				request.Header.Set("Origin", sent)
			}
			request.Header.Set("Access-Control-Request-Method", http.MethodPatch)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			for _, name := range []string{"Access-Control-Allow-Origin", "Access-Control-Allow-Methods", "Access-Control-Allow-Credentials"} {
				if got := response.Header().Get(name); got != "" {
					t.Errorf("%s = %q, want none", name, got)
				}
			}
			if *ran {
				t.Error("the PATCH handler ran for a preflight")
			}
		})
	}

	t.Run("actual PATCH from the configured origin", func(t *testing.T) {
		router, ran := patchRouter(origin)
		request := httptest.NewRequest(http.MethodPatch, "/groups/0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", nil)
		request.Header.Set("Origin", origin)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusOK || !*ran {
			t.Fatalf("PATCH returned %d, handler ran = %v; want 200 and true", response.Code, *ran)
		}
		if response.Header().Get("Access-Control-Allow-Origin") != origin || response.Header().Get("Access-Control-Allow-Credentials") != "true" {
			t.Fatalf("PATCH origin headers = %v", response.Header())
		}
	})
}

func TestRouterCORSSystemRoutes(t *testing.T) {
	const origin = "https://app.tripmind.example"
	router := NewRouter(origin)

	for _, path := range []string{"/health", "/version"} {
		wantStatus := http.StatusOK
		if path == "/health" {
			wantStatus = http.StatusNoContent
		}
		t.Run(path+" allowed origin", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("Origin", origin)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, wantStatus)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != origin {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, origin)
			}
			if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
				t.Errorf("Access-Control-Allow-Credentials = %q, want true", got)
			}
		})
		for name, badOrigin := range map[string]string{"unauthorized": "https://other.example", "missing": ""} {
			t.Run(path+" "+name+" origin", func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, path, nil)
				if badOrigin != "" {
					req.Header.Set("Origin", badOrigin)
				}
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				if rec.Code != wantStatus {
					t.Fatalf("status = %d, want %d", rec.Code, wantStatus)
				}
				if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
					t.Errorf("Access-Control-Allow-Origin = %q, want empty", got)
				}
				if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "" {
					t.Errorf("Access-Control-Allow-Credentials = %q, want empty", got)
				}
			})
		}
	}
}

func TestRouterCORS(t *testing.T) {
	const origin = "http://127.0.0.1:5173"
	router := NewRouter(origin)
	router.POST("/session", TrustedOrigin(origin), func(c *gin.Context) {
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
