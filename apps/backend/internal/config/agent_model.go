package config

import (
	"errors"
	"math/big"
	"net"
	"net/url"
	"strings"
)

// AgentModelConfig locates the hosted model of Agent Mode.
type AgentModelConfig struct {
	ProfileVersion string
	Endpoint       string
	Model          string
	APIKey         string
	// Prices is nil when no model price is configured, and every call's cost
	// is then unknown.
	Prices *AgentModelPrices
}

// AgentModelPrices are USD per million tokens. A nil CachedInput charges
// cached input at the Input price.
type AgentModelPrices struct {
	Input, Output, CachedInput *big.Rat
}

// agentModelPrices reads the optional prices. The two base prices come
// together, and a cached-input price needs both of them.
func (get Settings) agentModelPrices() (*AgentModelPrices, error) {
	const (
		inputName  = "AGENT_MODEL_PRICE_INPUT_USD_PER_MTOK"
		outputName = "AGENT_MODEL_PRICE_OUTPUT_USD_PER_MTOK"
		cachedName = "AGENT_MODEL_PRICE_CACHED_INPUT_USD_PER_MTOK"
	)
	var prices AgentModelPrices
	for _, setting := range []struct {
		name string
		dest **big.Rat
	}{{inputName, &prices.Input}, {outputName, &prices.Output}, {cachedName, &prices.CachedInput}} {
		raw := strings.TrimSpace(get(setting.name))
		if raw == "" {
			continue
		}
		value, ok := decimalPrice(raw)
		if !ok {
			return nil, errors.New(setting.name + " must be a non-negative decimal number of USD per million tokens")
		}
		*setting.dest = value
	}
	switch {
	case prices.CachedInput != nil && (prices.Input == nil || prices.Output == nil):
		return nil, errors.New(cachedName + " requires " + inputName + " and " + outputName)
	case prices.Input == nil && prices.Output == nil:
		return nil, nil
	case prices.Input == nil:
		return nil, errors.New(inputName + " is required with " + outputName)
	case prices.Output == nil:
		return nil, errors.New(outputName + " is required with " + inputName)
	}
	return &prices, nil
}

// decimalPrice accepts digits with an optional fraction, such as 0.075.
func decimalPrice(raw string) (*big.Rat, bool) {
	whole, fraction, hasPoint := strings.Cut(raw, ".")
	digits := func(s string) bool {
		return s != "" && strings.Trim(s, "0123456789") == ""
	}
	if !digits(whole) || (hasPoint && !digits(fraction)) {
		return nil, false
	}
	value, ok := new(big.Rat).SetString(raw)
	return value, ok
}

// AgentModel reads the deployment configuration of the model adapter. Errors
// name a variable and never quote its value.
func (get Settings) AgentModel() (AgentModelConfig, error) {
	version, err := get.AgentModelProfileVersion()
	if err != nil {
		return AgentModelConfig{}, err
	}
	endpoint := strings.TrimSpace(get("AGENT_MODEL_ENDPOINT"))
	if !safeModelEndpoint(endpoint) {
		return AgentModelConfig{}, errors.New("AGENT_MODEL_ENDPOINT must be an HTTPS chat/completions URL without credentials or a query")
	}
	model := strings.TrimSpace(get("AGENT_MODEL_ID"))
	if model == "" {
		return AgentModelConfig{}, errors.New("AGENT_MODEL_ID is required")
	}
	key := get("AGENT_MODEL_API_KEY")
	if strings.TrimSpace(key) == "" || strings.ContainsAny(key, "\r\n") {
		return AgentModelConfig{}, errors.New("AGENT_MODEL_API_KEY is required")
	}
	prices, err := get.agentModelPrices()
	if err != nil {
		return AgentModelConfig{}, err
	}
	return AgentModelConfig{ProfileVersion: version, Endpoint: endpoint, Model: model, APIKey: key, Prices: prices}, nil
}

// AgentModelConfigured reports whether any setting of the hosted model is set.
// The profile version does not count: admission needs it without a model.
func (get Settings) AgentModelConfigured() bool {
	return get.IsSet("AGENT_MODEL_ENDPOINT") || get.IsSet("AGENT_MODEL_ID") || get.IsSet("AGENT_MODEL_API_KEY")
}

// safeModelEndpoint reports whether requests and their credential can be sent
// there. Plain HTTP serves only controlled tests on the loopback.
func safeModelEndpoint(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		!strings.HasSuffix(u.Path, "/chat/completions") {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	loopback := u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
	return u.Scheme == "https" || (u.Scheme == "http" && loopback)
}
