package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/telemetry"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"go.opentelemetry.io/otel"
)

const (
	readHeaderTimeout = 5 * time.Second
	dbConnectTimeout  = 5 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = 10 * time.Second
)

// Run loads server configuration, composes the HTTP API, and handles graceful shutdown.
func Run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	get, err := config.Environment()
	if err != nil {
		return fmt.Errorf("load server configuration: %w", err)
	}
	return run(ctx, get, runOptions{stdout: os.Stdout, shutdownTimeout: shutdownTimeout})
}

// runOptions holds the process seams that tests replace.
type runOptions struct {
	stdout io.Writer
	// exportClient optionally replaces the OTLP exporters' HTTP client.
	exportClient    *http.Client
	shutdownTimeout time.Duration
}

func run(ctx context.Context, get config.Settings, opts runOptions) error {
	settings, err := get.Server()
	if err != nil {
		return fmt.Errorf("load server configuration: %w", err)
	}

	// Render sets this to the commit it deployed.
	httpapi.SetHostRevision(get("RENDER_GIT_COMMIT"))
	exportSettings, err := get.Telemetry()
	if err != nil {
		return fmt.Errorf("load telemetry configuration: %w", err)
	}
	spendCap, err := get.AgentSpendCap()
	if err != nil {
		return fmt.Errorf("load model spend cap: %w", err)
	}
	tel, err := telemetry.New(telemetry.Options{
		Endpoint: exportSettings.Endpoint, Headers: exportSettings.Headers,
		Version: httpapi.BuildRevision(), Stdout: opts.stdout, HTTPClient: opts.exportClient,
	})
	if err != nil {
		return err
	}
	tel.Install()
	// Deferred first, so it runs after the HTTP server and capabilities stop
	// and flushes what they logged. It shares the shutdown deadline, so an
	// unreachable receiver cannot hold the process past the shutdown timeout.
	var shutdownDeadline time.Time
	defer func() {
		if shutdownDeadline.IsZero() {
			shutdownDeadline = time.Now().Add(opts.shutdownTimeout)
		}
		flushCtx, cancel := context.WithDeadline(context.Background(), shutdownDeadline)
		defer cancel()
		if err := tel.Shutdown(flushCtx); err != nil {
			slog.Warn(err.Error())
		}
	}()
	if err := registerSpendCap(otel.Meter("tripmind/planning"), spendCap); err != nil {
		return fmt.Errorf("report model spend cap: %w", err)
	}
	startPlanningCounters(ctx, otel.Meter("tripmind/planning"))

	gin.SetMode(settings.GinMode)
	handler, closeHandler, err := NewHandler(ctx, get, settings.WebOrigin)
	if err != nil {
		return err
	}
	defer closeHandler()

	server := &http.Server{
		Addr:              net.JoinHostPort("", strconv.Itoa(settings.Port)),
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
	}

	slog.Info("HTTP API listening", slog.Int("port", settings.Port))
	serveError := make(chan error, 1)
	go func() {
		serveError <- server.ListenAndServe()
	}()

	var serveErr error
	select {
	case serveErr = <-serveError:
	case <-ctx.Done():
		shutdownDeadline = time.Now().Add(opts.shutdownTimeout)
		shutdownCtx, cancel := context.WithDeadline(context.Background(), shutdownDeadline)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shut down HTTP API: %w", err)
		}
		serveErr = <-serveError
	}
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return fmt.Errorf("serve HTTP API: %w", serveErr)
	}
	return nil
}

// NewHandler composes production HTTP routes and returns cleanup for owned
// resources. Capability-specific configuration and wiring live beside this
// file; this function only orders shared startup.
func NewHandler(ctx context.Context, get config.Settings, webOrigin string) (http.Handler, func(), error) {
	return NewHandlerWithAgentStages(ctx, get, webOrigin, AgentStages{})
}

// NewHandlerWithAgentStages composes a server with explicitly supplied stage implementations.
func NewHandlerWithAgentStages(ctx context.Context, get config.Settings, webOrigin string, stages AgentStages) (http.Handler, func(), error) {
	router := httpapi.NewRouter(webOrigin)
	if get("DATABASE_URL") == "" {
		if err := validateWithoutDatabase(get); err != nil {
			return nil, nil, err
		}
		return router, func() {}, nil
	}
	groups, err := prepareRouteGroupsWithAgentStages(get, webOrigin, stages)
	if err != nil {
		return nil, nil, err
	}
	pool, err := openServerDatabase(ctx, get)
	if err != nil {
		return nil, nil, err
	}
	var stopCapabilities []func()
	for _, register := range groups {
		if stop := register(ctx, router, pool); stop != nil {
			stopCapabilities = append(stopCapabilities, stop)
		}
	}
	closeHandler := func() {
		for index := len(stopCapabilities) - 1; index >= 0; index-- {
			stopCapabilities[index]()
		}
		pool.Close()
	}
	return router, closeHandler, nil
}

func openServerDatabase(ctx context.Context, get config.Settings) (*pgxpool.Pool, error) {
	settings, err := get.PostgreSQL()
	if err != nil {
		return nil, err
	}
	connectCtx, cancel := context.WithTimeout(ctx, dbConnectTimeout)
	defer cancel()
	pool, err := pgxpool.New(connectCtx, settings.DSN)
	if err != nil {
		return nil, errors.New("cannot configure PostgreSQL connection pool")
	}
	if err := pool.Ping(connectCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("cannot connect to PostgreSQL using DATABASE_URL: %w", err)
	}
	return pool, nil
}
