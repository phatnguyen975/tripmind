package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/mail"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const (
	readHeaderTimeout = 5 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = 10 * time.Second
)

// Run loads server configuration, composes the HTTP API, and handles graceful shutdown.
func Run() error {
	get, err := config.Environment()
	if err != nil {
		return fmt.Errorf("load server configuration: %w", err)
	}
	settings, err := get.Server()
	if err != nil {
		return fmt.Errorf("load server configuration: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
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

	serveError := make(chan error, 1)
	go func() {
		serveError <- server.ListenAndServe()
	}()

	var serveErr error
	select {
	case serveErr = <-serveError:
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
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

// NewHandler composes production HTTP routes and returns cleanup for owned resources.
func NewHandler(ctx context.Context, get config.Settings, webOrigin string) (http.Handler, func(), error) {
	router := httpapi.NewRouter(webOrigin)
	if get("DATABASE_URL") == "" {
		return router, func() {}, nil
	}
	accountSettings, accountsEnabled, err := loadAccountSettings(get, webOrigin)
	if err != nil {
		return nil, nil, err
	}
	pool, err := openServerDatabase(ctx, get)
	if err != nil {
		return nil, nil, err
	}
	if accountsEnabled {
		registerAccountRoutes(router, webOrigin, pool, accountSettings)
	}
	return router, pool.Close, nil
}

type accountSettings struct {
	accessTokenKey []byte
	registration   config.RegistrationKeys
	delivery       accounts.RegistrationDelivery
}

func loadAccountSettings(get config.Settings, webOrigin string) (accountSettings, bool, error) {
	if get("ACCESS_TOKEN_SIGNING_KEY") == "" {
		return accountSettings{}, false, nil
	}
	key, err := get.AccessTokenSigningKey()
	if err != nil {
		return accountSettings{}, false, err
	}
	if webOrigin == "" {
		return accountSettings{}, false, errors.New("WEB_ORIGIN is required for account sessions")
	}
	registrationKeys, err := get.RegistrationKeys()
	if err != nil {
		return accountSettings{}, false, err
	}
	delivery, err := mail.NewActivationDelivery(get, nil)
	if err != nil {
		return accountSettings{}, false, fmt.Errorf("configure account email delivery: %w", err)
	}
	if delivery == nil {
		return accountSettings{}, false, errors.New("email delivery must be configured when account registration is enabled")
	}
	return accountSettings{accessTokenKey: key, registration: registrationKeys, delivery: delivery}, true, nil
}

func registerAccountRoutes(router *gin.Engine, webOrigin string, pool *pgxpool.Pool, settings accountSettings) {
	sessions := postgres.AccountSessions{Pool: pool}
	registrations := postgres.AccountRegistrations{Pool: pool}
	tokens := accounts.NewAccessTokens(settings.accessTokenKey)
	passwords := accounts.NewPasswords()
	references := accounts.NewRegistrationReferences(settings.registration.ReferenceSigning)
	codes := accounts.NewActivationCodes(settings.registration.CodeDigest)

	httpapi.RegisterPasswordSignIn(router, webOrigin, accounts.PasswordSignIn{
		Store: sessions, Passwords: passwords, Tokens: tokens,
	})
	httpapi.RegisterRefreshSessions(router, webOrigin, accounts.RefreshSessions{Store: sessions, Tokens: tokens})
	httpapi.RegisterRegistration(router, accounts.RegistrationStart{
		Store: registrations, References: references, Codes: codes, Delivery: settings.delivery,
	})
	httpapi.RegisterRegistrationResend(router, accounts.RegistrationCodeResend{
		Store: registrations, References: references, Codes: codes, Delivery: settings.delivery,
	})
	httpapi.RegisterRegistrationVerification(router, webOrigin, accounts.RegistrationVerification{
		Store: registrations, References: references, Codes: codes, Passwords: passwords, Tokens: tokens,
	})
}

func openServerDatabase(ctx context.Context, get config.Settings) (*pgxpool.Pool, error) {
	settings, err := get.PostgreSQL()
	if err != nil {
		return nil, err
	}
	connectCtx, cancel := context.WithTimeout(ctx, readHeaderTimeout)
	defer cancel()
	pool, err := pgxpool.New(connectCtx, settings.DSN)
	if err != nil {
		return nil, errors.New("cannot configure PostgreSQL connection pool")
	}
	if err := pool.Ping(connectCtx); err != nil {
		pool.Close()
		return nil, errors.New("cannot connect to PostgreSQL using DATABASE_URL")
	}
	return pool, nil
}
