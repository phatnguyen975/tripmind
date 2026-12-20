package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const (
	journeyPostgresImage  = "postgres:18"
	journeyGoogleClientID = "journey-google-client.apps.googleusercontent.com"
)

type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
	f   *os.File
}

func newLogBuffer(path string) (*logBuffer, error) {
	lb := &logBuffer{}
	if path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		f, err := os.Create(path)
		if err != nil {
			return nil, err
		}
		lb.f = f
	}
	return lb, nil
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil {
		_, _ = l.f.Write(p)
	}
	return l.buf.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

func (l *logBuffer) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil {
		_ = l.f.Close()
		l.f = nil
	}
}

func main() {
	webOrigin := flag.String("web-origin", "http://127.0.0.1:4173", "configured web origin for CORS")
	migrationsDir := flag.String("migrations-dir", "db/migrations", "path to Goose migrations")
	logFile := flag.String("log-file", "", "optional path to write captured backend logs")
	realModel := flag.String("real-model-settings", "",
		"optional path to a git-ignored settings file that runs Agent Mode against a hosted model")
	realEnv := flag.String("real-model-env", "",
		"optional path to a git-ignored env file whose AGENT_MODEL_* variables run Agent Mode against a hosted model")
	flag.Parse()

	if *realModel != "" && *realEnv != "" {
		fmt.Fprintln(os.Stderr, "use either -real-model-settings or -real-model-env, not both")
		os.Exit(2)
	}
	realModelPath, fromEnv := *realModel, false
	if *realEnv != "" {
		realModelPath, fromEnv = *realEnv, true
	}
	if err := run(*webOrigin, *migrationsDir, *logFile, realModelPath, fromEnv); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(webOrigin, migrationsDir, logFile, realModelPath string, fromEnv bool) error {
	// Real-model settings are checked before anything starts.
	var real *realModelSettings
	if realModelPath != "" {
		load := loadRealModelSettings
		if fromEnv {
			load = loadRealModelEnv
		}
		settings, err := load(realModelPath)
		if err != nil {
			return err
		}
		real = &settings
	}
	logs, err := newLogBuffer(logFile)
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}
	defer logs.Close()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelInfo})))
	gin.SetMode(gin.ReleaseMode)
	gin.DefaultWriter = logs
	gin.DefaultErrorWriter = logs

	startCtx, cancelStart := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancelStart()

	container, err := tcpostgres.Run(startCtx, journeyPostgresImage, tcpostgres.BasicWaitStrategies())
	if err != nil {
		return fmt.Errorf("start postgres container: %w", err)
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = container.Terminate(stopCtx)
	}()

	dsn, err := container.ConnectionString(startCtx, "sslmode=disable")
	if err != nil {
		return fmt.Errorf("postgres dsn: %w", err)
	}
	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("open sql db: %w", err)
	}
	migrations, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(migrationsDir))
	if err != nil {
		_ = sqlDB.Close()
		return fmt.Errorf("create migration provider: %w", err)
	}
	if _, err := migrations.Up(startCtx); err != nil {
		_ = sqlDB.Close()
		return fmt.Errorf("apply migrations: %w", err)
	}
	_ = sqlDB.Close()

	pool, err := pgxpool.New(startCtx, dsn)
	if err != nil {
		return fmt.Errorf("connect pgxpool: %w", err)
	}
	defer pool.Close()

	if err := seedHcmR1(startCtx, dsn); err != nil {
		return fmt.Errorf("seed hcm-r1: %w", err)
	}
	// A hosted model plans on the tracked, qualified hcm-r9.
	var release *publishedRelease
	if real != nil {
		published, err := seedHcmR9(startCtx, pool, dsn)
		if err != nil {
			return fmt.Errorf("seed %s: %w", hcmR9, err)
		}
		release = &published
	}

	// The product's Open-Meteo client sets no transport, so it uses the process
	// default. Standing in for it here lets journeys simulate a provider outage
	// without a product change; every other host goes through unchanged.
	realTransport := http.DefaultTransport
	forecastGate := newOpenMeteoGate(realTransport, time.Now)
	// The product's model client sets no transport either. The scripted
	// provider answers its reserved host, so no model request is sent. With a
	// hosted model, the meter sends model requests on within the ceilings.
	var model *scriptedModel
	var meter *modelMeter
	if real == nil {
		model = newScriptedModel(forecastGate, time.Now)
		http.DefaultTransport = model
	} else {
		ceilings := meterCeilings{Requests: real.MaxRequests, Tokens: real.MaxTokens}
		meter, err = newModelMeter(real.Endpoint, real.APIKey, ceilings, forecastGate, time.Now, accountPeople(pool))
		if err != nil {
			return err
		}
		http.DefaultTransport = meter
	}
	matchModel := newMatchingModel(http.DefaultTransport, time.Now)
	http.DefaultTransport = matchModel
	defer func() { http.DefaultTransport = realTransport }()

	media := newMediaStub()
	_, mediaURL, closeMedia, err := serveHTTP(media.Handler())
	if err != nil {
		return fmt.Errorf("start media server: %w", err)
	}
	defer closeMedia()

	smtp, err := startSMTPCapture()
	if err != nil {
		return err
	}
	defer func() { _ = smtp.Close() }()

	gStub, err := newGoogleStub(journeyGoogleClientID)
	if err != nil {
		return err
	}
	jwksListener, jwksURL, closeJWKS, err := serveHTTP(gStub.JWKSHandler())
	if err != nil {
		return fmt.Errorf("start jwks server: %w", err)
	}
	defer closeJWKS()
	_ = jwksListener

	// Kept, so a control can sign a token that the product accepts.
	accessKey := randomKey()

	envValues := map[string]string{
		"GIN_MODE":                     "release",
		"DATABASE_URL":                 dsn,
		"ACCESS_TOKEN_SIGNING_KEY":     base64.StdEncoding.EncodeToString(accessKey),
		"REGISTRATION_REF_SIGNING_KEY": randomBase64Key(),
		"ACTIVATION_CODE_DIGEST_KEY":   randomBase64Key(),
		"GOOGLE_CLIENT_ID":             journeyGoogleClientID,
		"GOOGLE_JWKS_URL":              jwksURL + "/certs",
		"EMAIL_PROVIDER":               "mailpit",
		"EMAIL_FROM":                   "TripMind <noreply@example.test>",
		"MAILPIT_SMTP_ADDR":            smtp.Address(),
		"R2_PUBLIC_BASE_URL":           mediaURL,
		"R2_ENDPOINT":                  mediaURL,
		"R2_BUCKET":                    "tripmind-journey",
		"R2_ACCESS_KEY_ID":             "journey-key",
		"R2_SECRET_ACCESS_KEY":         "journey-secret",
		"MATCHING_MODEL_ENDPOINT":      matchingModelEndpoint,
		"MATCHING_MODEL_ID":            "journey-matching-model",
		"MATCHING_MODEL_API_KEY":       "journey-matching-key",
		// Explicit invitation limits at the documented defaults, so journeys
		// that preview more than once stay under them.
		"GROUP_INVITATION_ATTEMPT_WINDOW_MINUTES": "15",
		"GROUP_INVITATION_PREVIEW_MAX_ATTEMPTS":   "30",
		"GROUP_INVITATION_JOIN_MAX_ATTEMPTS":      "10",
	}
	maps.Copy(envValues, agentModelEnv(real))

	clock := newHarnessClock()
	// The handler gets its own long-lived context, not startCtx: the Agent
	// workers and progress streams stop when their context ends.
	api := newRestartableAPI(func(ctx context.Context) (http.Handler, func(), error) {
		return bootstrap.NewHandlerWithAgentStages(ctx, func(key string) string {
			return envValues[key]
		}, webOrigin, bootstrap.AgentStages{Now: clock.Now})
	})
	if err := api.Restart(); err != nil {
		return fmt.Errorf("bootstrap api handler: %w", err)
	}
	defer api.Stop()

	wrappedAPI := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ip := r.Header.Get("X-Journey-Client-IP"); ip != "" {
			r.RemoteAddr = ip + ":12345"
		}
		api.ServeHTTP(w, r)
	})
	_, apiURL, closeAPI, err := serveHTTP(wrappedAPI)
	if err != nil {
		return fmt.Errorf("start api server: %w", err)
	}
	defer closeAPI()

	controlMux := http.NewServeMux()
	registerSystemControlRoutes(controlMux, logs)
	registerAccountControlRoutes(controlMux, pool, smtp, gStub, accounts.NewPasswords())
	registerPlaceControlRoutes(controlMux, pool, dsn, media)
	registerGroupControlRoutes(controlMux, pool)
	registerStopFeedbackControlRoutes(controlMux, pool, time.Now)
	registerPlanningControlRoutes(controlMux, pool, forecastGate)
	registerAgentControlRoutes(controlMux, pool, dsn, model, meter, api, accounts.NewAccessTokens(accessKey), logs)
	registerMatchingControlRoutes(controlMux, matchModel)
	registerClockRoutes(controlMux, clock)
	_, controlURL, closeControl, err := serveHTTP(controlMux)
	if err != nil {
		return fmt.Errorf("start control server: %w", err)
	}
	defer closeControl()

	ready, err := readyLine(apiURL, controlURL, logFile, release)
	if err != nil {
		return err
	}
	fmt.Println(string(ready))

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	stdinClosed := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		close(stdinClosed)
	}()

	select {
	case <-sigCh:
	case <-stdinClosed:
	}
	return nil
}

func serveHTTP(handler http.Handler) (net.Listener, string, func(), error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, "", nil, err
	}
	srv := &http.Server{Handler: handler}
	go func() {
		_ = srv.Serve(listener)
	}()
	closeFn := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
	return listener, "http://" + listener.Addr().String(), closeFn, nil
}

func randomKey() []byte {
	var b [32]byte
	_, _ = rand.Read(b[:])
	return b[:]
}

func randomBase64Key() string {
	return base64.StdEncoding.EncodeToString(randomKey())
}
