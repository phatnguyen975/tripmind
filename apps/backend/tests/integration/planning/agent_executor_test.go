//go:build integration

package planningintegration

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestAgentExecutorServerLifecycle(t *testing.T) {
	s := newStore(t)
	seedAgentWork(t, s)
	key := func(ch string) string { return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(ch, 32))) }
	values := map[string]string{
		"DATABASE_URL": s.database.DSN, "ACCESS_TOKEN_SIGNING_KEY": key("x"),
		"REGISTRATION_REF_SIGNING_KEY": key("y"), "ACTIVATION_CODE_DIGEST_KEY": key("z"),
		"GOOGLE_CLIENT_ID": "fixture.apps.googleusercontent.com", "EMAIL_PROVIDER": "mailpit",
		"EMAIL_FROM": "TripMind <noreply@example.test>", "MAILPIT_SMTP_ADDR": "127.0.0.1:1",
		"AGENT_MODEL_PROFILE_VERSION": "work-profile-v1", "AGENT_PENDING_LIMIT": "20",
		"AGENT_PROCESSING_LIMIT": "1",
	}
	get := func(name string) string { return values[name] }
	const origin = "https://tripmind.example.test"
	entered := make(chan planning.AgentClaim, 2)
	exited := make(chan struct{}, 2)
	stages := bootstrap.AgentStages{
		ResolveProfile: func(_ context.Context, version string) (planning.AgentExecutionProfile, error) {
			return planning.AgentExecutionProfile{Version: version, Provider: "fake", Model: "fixture",
				PromptRevision: "fixture", ToolSchemaRevision: "fixture"}, nil
		},
		Execute: func(ctx context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
			entered <- stage.Claim
			<-ctx.Done()
			exited <- struct{}{}
			return planning.AgentStageOutput{}, ctx.Err()
		},
	}
	_, stop, err := bootstrap.NewHandlerWithAgentStages(s.ctx, get, origin, stages)
	if err != nil {
		t.Fatal(err)
	}
	stop()
	values["AGENT_MODE_ENABLED"] = "true"
	_, stop, err = bootstrap.NewHandler(s.ctx, get, origin)
	if err != nil {
		t.Fatal(err)
	}
	stop()
	if len(entered) != 0 {
		t.Fatal("inactive executor invoked a stage")
	}
	var queued int
	if err := s.conn.QueryRow(s.ctx, "SELECT count(*) FROM agent_runs WHERE state = 'queued'").Scan(&queued); err != nil || queued != 2 {
		t.Fatalf("admission-only queue = %d, %v", queued, err)
	}
	start := func() func() {
		_, closeHandler, err := bootstrap.NewHandlerWithAgentStages(s.ctx, get, origin, stages)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(closeHandler)
		return closeHandler
	}
	next := func() planning.AgentClaim {
		select {
		case claim := <-entered:
			return claim
		case <-time.After(5 * time.Second):
			t.Fatal("executor did not load persisted work")
		}
		return planning.AgentClaim{}
	}
	stop = start()
	first := next()
	if first.RunID != workOne {
		t.Fatalf("first run = %s", first.RunID)
	}
	stop()
	if len(exited) != 1 {
		t.Fatal("server closed before its worker exited")
	}
	s.exec("UPDATE agent_runs SET claim_expires_at = now() - interval '1 second' WHERE id = $1", first.RunID)
	stop = start()
	reclaimed := next()
	if reclaimed.RunID != first.RunID || reclaimed.Token == first.Token {
		t.Fatalf("restart claim = %+v", reclaimed)
	}
	stop()
}
