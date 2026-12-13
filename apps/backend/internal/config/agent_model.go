package config

import (
	"errors"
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
	return AgentModelConfig{ProfileVersion: version, Endpoint: endpoint, Model: model, APIKey: key}, nil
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
