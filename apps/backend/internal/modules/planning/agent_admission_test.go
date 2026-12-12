package planning_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

type admissionProbe struct {
	command planning.AgentAdmissionCommand
	err     error
}

func (p *admissionProbe) AdmitAgentRun(_ context.Context, command planning.AgentAdmissionCommand) (planning.AgentAdmissionResult, error) {
	p.command = command
	return planning.AgentAdmissionResult{RunID: "run-id"}, p.err
}

func TestAgentStartIdentityUsesOnlyNormalizedSubmission(t *testing.T) {
	store := &admissionProbe{}
	service := planning.AgentAdmissions{
		Store: store, Now: time.Now, ProfileVersion: "admission-test-v1", PendingLimit: 2,
	}
	actor := planning.Actor{AccountID: "creator", Role: "member", Status: "active"}
	submission := planning.AgentStartRequest{
		SessionID: "11111111-1111-4111-8111-111111111111", InputRevision: 4, IdempotencyKey: strings.Repeat("a", 16),
	}
	if _, err := service.Start(t.Context(), actor, submission); err != nil {
		t.Fatal(err)
	}
	first := store.command.Digest
	submission.Language = planning.Vietnamese
	submission.IdempotencyKey = strings.Repeat("b", 16)
	service.ProfileVersion = "admission-test-v2"
	if _, err := service.Start(t.Context(), actor, submission); err != nil {
		t.Fatal(err)
	}
	if first != store.command.Digest {
		t.Fatal("the default language, another key or execution profile changed the request digest")
	}
	for name, change := range map[string]func(*planning.AgentStartRequest){
		"language":  func(r *planning.AgentStartRequest) { r.Language = planning.English },
		"revision":  func(r *planning.AgentStartRequest) { r.InputRevision++ },
		"workspace": func(r *planning.AgentStartRequest) { r.SessionID = "22222222-2222-4222-8222-222222222222" },
	} {
		t.Run(name, func(t *testing.T) {
			changed := submission
			change(&changed)
			if _, err := service.Start(t.Context(), actor, changed); err != nil {
				t.Fatal(err)
			}
			if store.command.Digest == first {
				t.Fatal("changed submission reused the request digest")
			}
		})
	}
}

func TestAgentStartDoesNotWakeAfterStoreError(t *testing.T) {
	store := &admissionProbe{err: planning.ErrAgentQueueFull}
	service := planning.AgentAdmissions{
		Store: store, Now: time.Now, PendingLimit: 1, Wake: func() { t.Error("rejected admission signalled work") },
	}
	actor := planning.Actor{AccountID: "creator", Role: "member", Status: "active"}
	run, err := service.Start(t.Context(), actor, planning.AgentStartRequest{
		SessionID: "11111111-1111-4111-8111-111111111111", InputRevision: 1, IdempotencyKey: strings.Repeat("a", 16),
	})
	if run != "" || !errors.Is(err, planning.ErrAgentQueueFull) {
		t.Fatalf("rejected admission returned run %q and error %v", run, err)
	}
}
