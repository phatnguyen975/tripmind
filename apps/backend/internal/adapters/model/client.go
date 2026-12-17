// Package model exchanges complete, non-streaming turns with a hosted model
// through its OpenAI-compatible Chat Completions endpoint.
package model

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptrace"
	"strings"
	"time"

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
}

// maxResponseBytes bounds a response body, which holds one draft or one tool
// round with its continuation data.
const maxResponseBytes = 8 << 20

// Client calls the one configured bundle. It is safe for concurrent use.
type Client struct {
	profile planning.AgentExecutionProfile
	apiKey  string
	http    http.Client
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
	client := &Client{profile: p, apiKey: cfg.APIKey}
	if cfg.HTTP != nil {
		client.http = *cfg.HTTP
	}
	if client.http.Timeout == 0 {
		client.http.Timeout = planning.AgentProcessingLimit
	}
	// A redirect could take the request and its content to another host.
	client.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return client, nil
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
	post, err := http.NewRequestWithContext(ctx, http.MethodPost, c.profile.Endpoint, bytes.NewReader(body))
	if err != nil {
		return none, errors.New("the model endpoint cannot be requested")
	}
	post.Header.Set("Content-Type", "application/json")
	post.Header.Set("Authorization", "Bearer "+c.apiKey)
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
	response, err := c.http.Do(post.WithContext(httptrace.WithClientTrace(ctx, trace)))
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
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	switch {
	case response.StatusCode != http.StatusOK:
		return none, refusal(response.StatusCode, response.Header, raw)
	case err != nil:
		planning.AgentDebug(ctx, "model response read failed")
		return none, lost(ctx)
	case len(raw) > maxResponseBytes:
		planning.AgentDebug(ctx, "model response exceeded size limit")
		return none, unavailable()
	}
	turn, err := parseTurn(ctx, raw)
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
