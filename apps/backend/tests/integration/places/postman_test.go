//go:build integration && livecontract

package placesintegration

import (
	"net/http"
	"net/http/httptest"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap/importer"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func TestLivePlaceDiscoveryPostman(t *testing.T) {
	ctx, _, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}

	base := loadRepositoryRelease(t)
	review := t.TempDir()
	writeReviews(t, review, base)
	r, err := dataimport.LoadChecked(checkedRoot, "hcm-r1", review+"/price-evidence.json", review+"/holiday-hours.json")
	if err != nil {
		t.Fatalf("load hcm-r1: %v", err)
	}
	if err := importer.Publish(ctx, config.PostgreSQLConfig{DSN: dsn}, nil, &r, dataimport.ImageEntries(r.Version, r.Places)); err != nil {
		t.Fatalf("publish hcm-r1: %v", err)
	}

	mediaServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer mediaServer.Close()

	values := map[string]string{
		"DATABASE_URL":       dsn,
		"R2_PUBLIC_BASE_URL": mediaServer.URL,
	}
	handler, closeHandler, err := bootstrap.NewHandler(ctx, func(name string) string {
		return values[name]
	}, "http://127.0.0.1:5173")
	if err != nil {
		t.Fatal(err)
	}
	defer closeHandler()

	server := httptest.NewServer(handler)
	defer server.Close()

	npm := "npm"
	if runtime.GOOS == "windows" {
		npm = "npm.cmd"
	}
	cmd := exec.CommandContext(ctx, npm, "exec", "--no", "--", "postman", "collection", "run",
		"tests/api/places/place-discovery.postman_collection.json", "--env-var", "baseUrl="+server.URL)
	cmd.Dir = "../../../../../docs/contracts"
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("postman collection run failed: %v\n%s", err, output)
	}
	t.Log(strings.TrimSpace(string(output)))
}
