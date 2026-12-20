// Package model exchanges complete, non-streaming turns with a hosted model
// through its OpenAI-compatible Chat Completions endpoint.
package model

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptrace"
	"strings"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/model/chat"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// Config is one deployed execution bundle and what is needed to call it.
type Config struct {
	Profile planning.AgentExecutionProfile
	// APIKey is sent only in the Authorization header.
	APIKey string
	// HTTP is the client used for requests; nil selects a default one. The
	// caller's context bounds each request.
	HTTP *http.Client
	// Prices sets each call's cost; nil leaves every cost unknown.
	Prices *Prices
}

// Prices are USD per million tokens. A nil CachedInput charges cached input
// at the Input price.
type Prices struct {
	Input, Output, CachedInput *big.Rat
}

// Client calls the one configured bundle. It is safe for concurrent use.
type Client struct {
	profile planning.AgentExecutionProfile
	prices  *Prices
	chat    *chat.Client
}

// NewClient returns a Client for the configuration.
func NewClient(cfg Config) (*Client, error) {
	p := cfg.Profile
	for _, value := range []string{p.Version, p.Provider, p.Model, p.Endpoint, p.PromptRevision, cfg.APIKey} {
		if strings.TrimSpace(value) == "" {
			return nil, errors.New("the model bundle is incomplete")
		}
	}
	// The adapter declares the runtime schemas, so a bundle cannot pin others.
	if p.ToolSchemaRevision != planning.AgentToolSchemaRevision() {
		return nil, errors.New("the model bundle pins other tool schemas")
	}
	var transport http.Client
	if cfg.HTTP != nil {
		transport = *cfg.HTTP
	}
	if transport.Timeout == 0 {
		transport.Timeout = planning.AgentProcessingLimit
	}
	return &Client{profile: p, prices: cfg.Prices, chat: chat.New(p.Endpoint, cfg.APIKey, transport)}, nil
}

// ResolveProfile returns the bundle of a known profile version.
func (c *Client) ResolveProfile(_ context.Context, version string) (planning.AgentExecutionProfile, error) {
	if version != c.profile.Version {
		return planning.AgentExecutionProfile{}, planning.ErrAgentProfileUnavailable
	}
	return c.profile, nil
}

// Turn sends one request and returns the complete response. It never retries:
// the caller accounts for each attempt. A provider failure is a
// *planning.AgentModelError, and an ended context is returned as itself.
func (c *Client) Turn(ctx context.Context, request planning.AgentModelRequest) (planning.AgentModelTurn, error) {
	none := planning.AgentModelTurn{}
	if request.Profile != c.profile {
		return none, errors.New("the model request names another bundle")
	}
	body, err := payload(request)
	if err != nil {
		return none, err
	}
	post, err := c.chat.Request(ctx, body)
	if err != nil {
		return none, errors.New("the model endpoint cannot be requested")
	}
	planning.AgentDebug(ctx, "model request encoded", slog.Int("request_bytes", len(body)))
	started := time.Now()
	trace := &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) {
			planning.AgentDebug(ctx, "model connection acquired", slog.Int64("elapsed_ms", time.Since(started).Milliseconds()), slog.Bool("reused", info.Reused))
		},
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			planning.AgentDebug(ctx, "model request write completed", slog.Int64("elapsed_ms", time.Since(started).Milliseconds()), slog.Bool("succeeded", info.Err == nil))
		},
		GotFirstResponseByte: func() {
			planning.AgentDebug(ctx, "model first response byte", slog.Int64("elapsed_ms", time.Since(started).Milliseconds()))
		},
	}
	response, err := c.chat.Send(post.WithContext(httptrace.WithClientTrace(ctx, trace)))
	if err != nil {
		category := "transport"
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			category = "deadline"
		} else if errors.Is(ctx.Err(), context.Canceled) {
			category = "cancelled"
		}
		planning.AgentDebug(ctx, "model request failed", slog.String("category", category))
		return none, lost(ctx)
	}
	planning.AgentDebug(ctx, "model response received", slog.Int("http_status", response.StatusCode))
	raw, oversized, err := chat.ReadBody(response)
	switch {
	case response.StatusCode != http.StatusOK:
		return none, refusal(response.StatusCode, response.Header, raw)
	case err != nil:
		planning.AgentDebug(ctx, "model response read failed")
		return none, lost(ctx)
	case oversized:
		planning.AgentDebug(ctx, "model response exceeded size limit")
		return none, unavailable()
	}
	turn, err := parseTurn(ctx, raw, c.prices)
	if err == nil && len(request.ProposalTravelers) > 0 && len(turn.Output) > 0 {
		turn.Output = expandProposal(turn.Output, request.ProposalTravelers)
		if turn.Output == nil {
			turn.InvalidOutput = true
			planning.AgentDebug(ctx, "compact proposal could not be decoded")
		}
	}
	return turn, err
}

// lost reports a request without a usable response. Transport errors are not
// carried: they can quote the endpoint or the response.
func lost(ctx context.Context) error {
	if ctx.Err() != nil {
		return fmt.Errorf("model request: %w", ctx.Err())
	}
	return unavailable()
}
