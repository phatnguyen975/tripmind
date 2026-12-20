// Package chat posts one request to an OpenAI-compatible Chat Completions
// endpoint and classifies a refusal. It depends on no application module, so
// each capability brings its own credential, limits and error types.
package chat

import (
	"bytes"
	"context"
	"io"
	"net/http"
)

// maxResponseBytes bounds a response body, which holds one draft or one tool
// round with its continuation data.
const maxResponseBytes = 8 << 20

// Client posts to one endpoint with one credential. It never retries and is
// safe for concurrent use.
type Client struct {
	endpoint string
	apiKey   string
	http     http.Client
}

// New returns a Client that sends apiKey to endpoint only. It takes a copy of
// client, whose timeout the caller chooses.
func New(endpoint, apiKey string, client http.Client) *Client {
	// A redirect could take the request and its content to another host.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{endpoint: endpoint, apiKey: apiKey, http: client}
}

// Request builds the authorized post of one JSON body. ctx bounds the call.
func (c *Client) Request(ctx context.Context, body []byte) (*http.Request, error) {
	post, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	post.Header.Set("Content-Type", "application/json")
	post.Header.Set("Authorization", "Bearer "+c.apiKey)
	return post, nil
}

// Send makes the single attempt. A transport error can quote the endpoint, so
// callers must not carry or log it.
func (c *Client) Send(request *http.Request) (*http.Response, error) {
	return c.http.Do(request)
}

// ReadBody reads and closes the body of a response. oversized reports a body
// over the limit, which must not be used.
func ReadBody(response *http.Response) (body []byte, oversized bool, err error) {
	defer func() { _ = response.Body.Close() }()
	body, err = io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	return body, len(body) > maxResponseBytes, err
}
