//go:build integration

package integration

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestPostgresMigration(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	project := fmt.Sprintf("tripmind-it-%d", time.Now().UnixNano())
	compose := func(args ...string) *exec.Cmd {
		command := exec.Command("docker", append([]string{"compose", "-p", project, "-f", "compose.test.yaml"}, args...)...)
		command.Dir = root
		return command
	}
	t.Cleanup(func() {
		output, cleanupErr := compose("down").CombinedOutput()
		if cleanupErr != nil {
			t.Errorf("test container cleanup failed: %v: %s", cleanupErr, output)
		}
	})
	if output, err := compose("up", "-d", "--wait").CombinedOutput(); err != nil {
		t.Fatalf("test database startup failed: %v: %s", err, output)
	}
	portOutput, err := compose("port", "postgres", "5432").Output()
	if err != nil {
		t.Fatalf("test database port lookup failed: %v", err)
	}
	host, port, err := net.SplitHostPort(strings.TrimSpace(string(portOutput)))
	if err != nil || host != "127.0.0.1" {
		t.Fatal("test database must listen on localhost")
	}
	dsn := fmt.Sprintf("host=127.0.0.1 port=%s user=tripmind_test dbname=tripmind_test sslmode=disable", port)
	t.Setenv("PGPASSWORD", "tripmind_test_only")
	t.Setenv("GOOSE_DRIVER", "postgres")
	t.Setenv("GOOSE_DBSTRING", dsn)
	goose := func(direction string) {
		t.Helper()
		command := exec.Command("goose", "-env", "none", "-dir", "db/migrations", direction)
		command.Dir = root
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("goose %s failed: %v: %s", direction, err, output)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal("could not connect to isolated test database")
	}
	defer func() {
		if err := conn.Close(context.Background()); err != nil {
			t.Error("test database connection close failed")
		}
	}()
	checkSchema := func(want bool) {
		t.Helper()
		var exists bool
		if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM information_schema.schemata WHERE schema_name = 'trip')").Scan(&exists); err != nil {
			t.Fatal("schema query failed")
		}
		if exists != want {
			t.Fatalf("trip schema exists = %v, want %v", exists, want)
		}
	}
	checkSchema(false)
	goose("up")
	checkSchema(true)
	goose("up")
	checkSchema(true)
	goose("down")
	checkSchema(false)
}
