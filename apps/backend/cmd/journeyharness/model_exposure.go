package main

import "strings"

// keyExposure says where the model API key that the product sent has shown up.
type keyExposure struct {
	// Received is false until a request carried a key, so that a check of the
	// other two cannot pass without one to look for.
	Received   bool `json:"received"`
	InRequests bool `json:"inRequests"`
	InLogs     bool `json:"inLogs"`
}

// KeyExposure looks for the key in the recorded request bodies and in the log.
// The key itself never leaves the harness.
func (m *scriptedModel) KeyExposure(log string) keyExposure {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.key == "" {
		return keyExposure{}
	}
	exposure := keyExposure{Received: true, InLogs: strings.Contains(log, m.key)}
	for _, request := range m.requests {
		exposure.InRequests = exposure.InRequests || strings.Contains(request.Body, m.key)
	}
	return exposure
}
