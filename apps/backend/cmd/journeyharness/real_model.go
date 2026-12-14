package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// realModelSettings opt the harness into a hosted model. They are read only
// from a git-ignored file, so the key never appears in an argument, and they
// carry the ceilings that keep a run within the authorized spend.
type realModelSettings struct {
	Endpoint       string `json:"endpoint"`
	ModelID        string `json:"modelId"`
	ProfileVersion string `json:"profileVersion"`
	APIKey         string `json:"apiKey"`
	MaxRequests    int    `json:"maxRequests"`
	MaxTokens      int64  `json:"maxTokens"`
}

// loadRealModelSettings reads the settings file. Errors name a field and never
// quote a value.
func loadRealModelSettings(path string) (realModelSettings, error) {
	var settings realModelSettings
	if err := gitIgnored(path); err != nil {
		return settings, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return settings, errors.New("the real-model settings file cannot be read")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&settings); err != nil {
		return realModelSettings{}, errors.New("the real-model settings file is not a settings object")
	}
	for field, value := range map[string]string{
		"endpoint": settings.Endpoint, "modelId": settings.ModelID,
		"profileVersion": settings.ProfileVersion, "apiKey": settings.APIKey,
	} {
		if strings.TrimSpace(value) == "" {
			return realModelSettings{}, fmt.Errorf("the real-model settings need %s", field)
		}
	}
	// The product checks the endpoint in full; the harness needs its host.
	if endpoint, err := url.Parse(settings.Endpoint); err != nil || endpoint.Host == "" {
		return realModelSettings{}, errors.New("the real-model settings need an endpoint URL")
	}
	if settings.MaxRequests <= 0 || settings.MaxTokens <= 0 {
		return realModelSettings{}, errors.New("the real-model settings need positive maxRequests and maxTokens")
	}
	return settings, nil
}

// gitIgnored refuses a settings file that git would track. A file outside any
// repository is accepted.
func gitIgnored(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	check := exec.Command("git", "-C", filepath.Dir(abs), "check-ignore", "-q", abs)
	err = check.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &exit) && exit.ExitCode() == 128:
		// Not in a repository.
		return nil
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return errors.New("the real-model settings file must be git-ignored")
	}
	return errors.New("cannot check that the real-model settings file is git-ignored")
}

// agentModelEnv is the product's Agent Mode configuration: the scripted
// provider under a pinned profile, or the hosted model of the settings.
func agentModelEnv(real *realModelSettings) map[string]string {
	env := map[string]string{
		"AGENT_MODE_ENABLED":          "true",
		"AGENT_PENDING_LIMIT":         "10",
		"AGENT_MODEL_PROFILE_VERSION": "journey-1",
		"AGENT_MODEL_ENDPOINT":        modelEndpoint,
		"AGENT_MODEL_ID":              "journey-scripted",
		"AGENT_MODEL_API_KEY":         randomBase64Key(),
	}
	if real != nil {
		env["AGENT_MODEL_PROFILE_VERSION"] = real.ProfileVersion
		env["AGENT_MODEL_ENDPOINT"] = real.Endpoint
		env["AGENT_MODEL_ID"] = real.ModelID
		env["AGENT_MODEL_API_KEY"] = real.APIKey
	}
	return env
}

// publishedRelease is the checked release a real-model harness activates.
type publishedRelease struct {
	Version string `json:"version"`
	Digest  string `json:"digest"`
}

// readyLine is the one JSON line that tells the runner where the harness
// serves. A real-model harness also names its model and the release it
// published; nothing in the line comes from the settings file.
func readyLine(apiURL, controlURL, logFile string, release *publishedRelease) ([]byte, error) {
	ready := map[string]any{
		"apiUrl":         apiURL,
		"controlUrl":     controlURL,
		"googleClientId": journeyGoogleClientID,
		"logFile":        logFile,
	}
	if release != nil {
		ready["model"] = "real"
		ready["release"] = release
	}
	return json.Marshal(ready)
}
