package main

import "testing"

func TestKeyExposureFindsTheKeyInRequestsAndLogs(t *testing.T) {
	provider := offline(t)
	client, request := productModel(t, provider)
	if got := provider.KeyExposure("journey-model-key"); got != (keyExposure{}) {
		t.Errorf("before any request: %+v", got)
	}

	text := "done"
	queue(t, provider, scriptedTurn{Text: &text}, scriptedTurn{Text: &text})
	if _, err := client.Turn(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if got := provider.KeyExposure("a clean log"); got != (keyExposure{Received: true}) {
		t.Errorf("a clean request and log: %+v", got)
	}
	if got := provider.KeyExposure("auth=journey-model-key"); got != (keyExposure{Received: true, InLogs: true}) {
		t.Errorf("a log with the key: %+v", got)
	}

	request.Input = `{"travelers":["journey-model-key"]}`
	if _, err := client.Turn(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if got := provider.KeyExposure(""); got != (keyExposure{Received: true, InRequests: true}) {
		t.Errorf("a request body with the key: %+v", got)
	}
}
