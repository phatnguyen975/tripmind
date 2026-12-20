//go:build integration

package planningintegration

import (
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// FEAT-013-T02.2-AC-3: the terminal commit reports the usage it recorded, so
// the run's terminal evidence carries the committed processing time.
func TestAgentStageCommitReturnsTheCommittedUsage(t *testing.T) {
	p, _ := newGenerationRun(t)
	claim, data := claimedRun(t, p)
	p.exec(`UPDATE agent_runs SET tool_attempt_count = 4, processing_ms = 10000 WHERE id = $1`, p.runID)

	usage, err := p.work.CommitAgentStage(p.ctx, claim, &data, planning.AgentRepairLimitReached.Progress())
	if err != nil {
		t.Fatal(err)
	}
	attempts, repairs, processing := p.charges(t)
	if processing < 10000 || usage.Processing != time.Duration(processing)*time.Millisecond ||
		usage.ToolAttempts != attempts || usage.RepairRounds != repairs {
		t.Fatalf("committed usage = %+v, recorded = (%d attempts, %d repairs, %d ms)", usage, attempts, repairs, processing)
	}
}
