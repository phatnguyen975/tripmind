package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVersionDefaultsToDev(t *testing.T) {
	info := resolveBuildInfo("0.1.0", "dev", "")
	if info.APIVersion != "0.1.0" || info.Revision != "dev" || info.ShortRevision != "dev" || info.BuiltAt != nil {
		t.Fatalf("resolveBuildInfo(0.1.0, dev, empty) = %+v, want {0.1.0 dev dev nil}", info)
	}
}

func TestVersionValidInjectedMetadata(t *testing.T) {
	const sha = "07f990eff2e17a8e1ce24cb2ddcb896e39bc8903"
	const builtAt = "2026-12-19T12:20:00Z"

	info := resolveBuildInfo("1.2.3", sha, builtAt)
	if info.APIVersion != "1.2.3" {
		t.Errorf("APIVersion = %q, want %q", info.APIVersion, "1.2.3")
	}
	if info.Revision != sha {
		t.Errorf("Revision = %q, want %q", info.Revision, sha)
	}
	if info.ShortRevision != "07f990ef" {
		t.Errorf("ShortRevision = %q, want %q", info.ShortRevision, "07f990ef")
	}
	if info.BuiltAt == nil || *info.BuiltAt != builtAt {
		t.Errorf("BuiltAt = %v, want %q", info.BuiltAt, builtAt)
	}
}

func TestVersionNormalizesMalformedMetadata(t *testing.T) {
	for _, tc := range []struct {
		name       string
		apiVersion string
		revision   string
		builtAt    string
		wantAPI    string
		wantRev    string
		wantTime   *string
	}{
		{name: "empty apiVersion", apiVersion: "", revision: "dev", builtAt: "", wantAPI: "0.1.0", wantRev: "dev"},
		{name: "malformed apiVersion", apiVersion: "v1.2", revision: "dev", builtAt: "", wantAPI: "0.1.0", wantRev: "dev"},
		{name: "empty revision", apiVersion: "0.1.0", revision: "", builtAt: "", wantAPI: "0.1.0", wantRev: "dev"},
		{name: "short revision", apiVersion: "0.1.0", revision: "07f990ef", builtAt: "", wantAPI: "0.1.0", wantRev: "dev"},
		{name: "uppercase sha", apiVersion: "0.1.0", revision: "07F990EFF2E17A8E1CE24CB2DDCB896E39BC8903", builtAt: "", wantAPI: "0.1.0", wantRev: "dev"},
		{name: "non-hex sha", apiVersion: "0.1.0", revision: "07f990eff2e17a8e1ce24cb2ddcb896e39bc890g", builtAt: "", wantAPI: "0.1.0", wantRev: "dev"},
		{name: "non-rfc3339 builtAt", apiVersion: "0.1.0", revision: "dev", builtAt: "2026-12-19 12:20:00", wantAPI: "0.1.0", wantRev: "dev"},
		{name: "non-utc builtAt", apiVersion: "0.1.0", revision: "dev", builtAt: "2026-12-19T19:20:00+07:00", wantAPI: "0.1.0", wantRev: "dev"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info := resolveBuildInfo(tc.apiVersion, tc.revision, tc.builtAt)
			if info.APIVersion != tc.wantAPI {
				t.Errorf("APIVersion = %q, want %q", info.APIVersion, tc.wantAPI)
			}
			if info.Revision != tc.wantRev || info.ShortRevision != tc.wantRev {
				t.Errorf("revision/short = (%q, %q), want (%q, %q)", info.Revision, info.ShortRevision, tc.wantRev, tc.wantRev)
			}
			if info.BuiltAt != tc.wantTime {
				t.Errorf("BuiltAt = %v, want %v", info.BuiltAt, tc.wantTime)
			}
		})
	}
}

func TestVersionRouteReturnsNoStoreMetadata(t *testing.T) {
	router := NewRouter("")
	request := httptest.NewRequest(http.MethodGet, "/version", nil)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want %q", got, "no-store")
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
	if len(payload) != 4 {
		t.Fatalf("payload keys = %v, want exactly 4 keys (apiVersion, revision, shortRevision, builtAt)", payload)
	}
	if payload["apiVersion"] != "0.1.0" || payload["revision"] != "dev" || payload["shortRevision"] != "dev" || payload["builtAt"] != nil {
		t.Fatalf("payload = %v, want default dev metadata", payload)
	}
}

func TestBuildRevisionMatchesVersionRoute(t *testing.T) {
	const sha = "07f990eff2e17a8e1ce24cb2ddcb896e39bc8903"
	original := buildRevision
	buildRevision = sha
	t.Cleanup(func() { buildRevision = original })

	response := httptest.NewRecorder()
	NewRouter("").ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/version", nil))
	var info BuildInfo
	if err := json.Unmarshal(response.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if got := BuildRevision(); got != sha || got != info.Revision {
		t.Fatalf("BuildRevision() = %q, /version revision = %q, want %q", got, info.Revision, sha)
	}
}

func TestVersionFallsBackToHostRevision(t *testing.T) {
	const built = "07f990eff2e17a8e1ce24cb2ddcb896e39bc8903"
	const host = "3ea1d2e0000000000000000000000000000000aa"
	for _, tc := range []struct{ name, built, host, want string }{
		{name: "no build revision", built: "dev", host: host, want: host},
		{name: "build revision wins", built: built, host: host, want: built},
		{name: "malformed host revision", built: "dev", host: "main", want: "dev"},
		{name: "no host revision", built: "dev", host: "", want: "dev"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			originalBuilt, originalHost := buildRevision, hostRevision
			t.Cleanup(func() { buildRevision, hostRevision = originalBuilt, originalHost })
			buildRevision = tc.built
			SetHostRevision(tc.host)

			if got := BuildRevision(); got != tc.want {
				t.Errorf("BuildRevision() = %q, want %q", got, tc.want)
			}
		})
	}
}
