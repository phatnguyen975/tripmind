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
	var key []byte
	var registrationKeys config.RegistrationKeys
	var delivery accounts.RegistrationDelivery
	if get("ACCESS_TOKEN_SIGNING_KEY") != "" {
		var err error
		key, err = get.AccessTokenSigningKey()
		if err != nil {
			return nil, nil, err
		}
		if webOrigin == "" {
			return nil, nil, errors.New("WEB_ORIGIN is required for account sessions")
		}
		registrationKeys, err = get.RegistrationKeys()
		if err != nil {
			return nil, nil, err
		}
		delivery, err = mail.NewActivationDelivery(get, nil)
		if err != nil {
			return nil, nil, fmt.Errorf("configure account email delivery: %w", err)
		}
		if delivery == nil {
			return nil, nil, errors.New("email delivery must be configured when account registration is enabled")
		}
	}
	pool, err := openServerDatabase(ctx, get)
	if err != nil {
		return nil, nil, err
	}
	if len(key) > 0 {
		store := postgres.AccountSessions{Pool: pool}
		tokens := accounts.NewAccessTokens(key)
		passwords := accounts.NewPasswords()
		httpapi.RegisterPasswordSignIn(router, webOrigin, accounts.PasswordSignIn{
			Store: store, Passwords: passwords, Tokens: tokens,
		})
		httpapi.RegisterRefreshSessions(router, webOrigin, accounts.RefreshSessions{Store: store, Tokens: tokens})
		httpapi.RegisterRegistration(router, accounts.RegistrationStart{
			Store:      postgres.AccountRegistrations{Pool: pool},
			References: accounts.NewRegistrationReferences(registrationKeys.ReferenceSigning),
			Codes:      accounts.NewActivationCodes(registrationKeys.CodeDigest),
			Delivery:   delivery,
		})
		httpapi.RegisterRegistrationResend(router, accounts.RegistrationCodeResend{
			Store:      postgres.AccountRegistrations{Pool: pool},
			References: accounts.NewRegistrationReferences(registrationKeys.ReferenceSigning),
			Codes:      accounts.NewActivationCodes(registrationKeys.CodeDigest),
			Delivery:   delivery,
		})
		httpapi.RegisterRegistrationVerification(router, webOrigin, accounts.RegistrationVerification{
			Store:      postgres.AccountRegistrations{Pool: pool},
			References: accounts.NewRegistrationReferences(registrationKeys.ReferenceSigning),
			Codes:      accounts.NewActivationCodes(registrationKeys.CodeDigest),
			Passwords:  passwords,
			Tokens:     tokens,
		})
	}
	return router, pool.Close, nil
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
