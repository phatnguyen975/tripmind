package planning

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"
)

// agentThrottlePause is the least wait before a throttled request is sent again.
const agentThrottlePause = time.Second

// agentInvalidOutput ends a stage whose model output cannot be used.
var agentInvalidOutput = AgentProgress{Milestone: "finished", State: "failed", Outcome: "invalidModelOutput"}

// agentDisallowedToolCall ends a stage when the model requests a tool while
// tools are disabled. It shares the external invalidModelOutput outcome.
var agentDisallowedToolCall = agentInvalidOutput

// AgentModel exchanges one turn with the model of a pinned profile.
type AgentModel interface {
	Turn(context.Context, AgentModelRequest) (AgentModelTurn, error)
}

// agentModelTurns makes the accounted model attempts of a stage.
type agentModelTurns struct {
	model AgentModel
	// window is the processing time requested for one model attempt.
	window time.Duration
	// since is when the stage started to spend processing time, however many
	// times it asks for an answer.
	since time.Time
	now   func() time.Time
	// pause waits before a throttled request is sent again; nil sleeps.
	pause func(context.Context, time.Duration) error
}

// answer exchanges turns with the model until it answers without calls. Each
// round of calls goes to run, whose replies the next turn reads. It returns how
// the stage ends instead when the provider or an unusable response decides
// that.
func (t agentModelTurns) answer(ctx context.Context, stage AgentStage, request AgentModelRequest,
	run func([]AgentToolCall) ([]AgentToolReply, error),
) (json.RawMessage, *AgentProgress, error) {
	turnNumber := 0
	for {
		turnNumber++
		AgentDebug(ctx, "model turn started", slog.Int("turn", turnNumber))
		started := time.Now()
		turnCtx := agentDebugContext(ctx, "turn", turnNumber)
		turn, err := t.turn(turnCtx, stage, request)
		if logger, ok := turnCtx.Value(agentDebugKey{}).(*slog.Logger); ok {
			attrs := []slog.Attr{slog.Int64("duration_ms", time.Since(started).Milliseconds())}
			usage := turn.Usage.Sanitized()
			for _, metric := range []struct {
				name  string
				value *int64
			}{{"input_tokens", usage.InputTokens}, {"output_tokens", usage.OutputTokens}, {"cost_micros", usage.CostMicros}} {
				if metric.value != nil {
					attrs = append(attrs, slog.Int64(metric.name, *metric.value))
				}
			}
			logger.LogAttrs(turnCtx, slog.LevelInfo, "model turn settled", attrs...)
		}
		var failure *AgentModelError
		if errors.As(err, &failure) {
			end, err := t.afterFailure(ctx, stage, failure)
			if err != nil || end != nil {
				return nil, end, err
			}
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		if turn.InvalidOutput {
			AgentDebug(ctx, "model output could not be decoded", slog.Int("turn", turnNumber))
			end := agentInvalidOutput
			return nil, &end, nil
		}
		if len(turn.Calls) == 0 {
			return turn.Output, nil, nil
		}
		if request.ToolsDisabled {
			AgentDebug(ctx, "model requested an unavailable tool", slog.Int("turn", turnNumber))
			return nil, &agentDisallowedToolCall, nil
		}
		replies, err := run(turn.Calls)
		if err != nil {
			return nil, nil, err
		}
		request.Rounds = append(request.Rounds, AgentModelRound{Turn: turn, Replies: replies})
	}
}

// turn makes one accounted model attempt.
func (t agentModelTurns) turn(ctx context.Context, stage AgentStage, request AgentModelRequest) (AgentModelTurn, error) {
	var turn AgentModelTurn
	err := stage.DispatchObserved(ctx, AgentDispatchRequest{Operation: AgentModelAttempt, Window: t.window},
		func(ctx context.Context) ([]AgentAttemptReport, error) {
			var err error
			turn, err = t.model.Turn(ctx, request)
			report := AgentAttemptReport{Outcome: AgentAttemptSucceeded, Evidence: turn.Usage}
			if err != nil {
				report.Outcome = AgentAttemptFailed
			}
			return []AgentAttemptReport{report}, err
		})
	return turn, err
}

// afterFailure returns how a provider failure ends the stage. It returns no
// outcome once it has waited out a throttled request, which the next attempt
// accounts for anew.
func (t agentModelTurns) afterFailure(ctx context.Context, stage AgentStage, failure *AgentModelError) (*AgentProgress, error) {
	usage := stage.Input.Usage
	usage.Processing = min(usage.Processing+t.now().Sub(t.since), AgentProcessingLimit)
	decision, err := usage.AfterProviderFailure(failure.Failure, max(failure.RetryAfter, agentThrottlePause))
	if err != nil {
		return nil, err
	}
	if decision.Progress.State != "" {
		return &decision.Progress, nil
	}
	pause := t.pause
	if pause == nil {
		pause = sleep
	}
	return nil, pause(ctx, decision.RetryAfter)
}

// sleep waits unless the context ends first.
func sleep(ctx context.Context, wait time.Duration) error {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
