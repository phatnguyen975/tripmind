import { useLocale } from "@/shared/i18n";
import { FeedbackBanner, StatusChip, type StatusTone } from "@/shared/ui";
import type { AgentRun } from "../api/agentRunSchemas";
import { plansMessages } from "../locales/messages";

type Copy = (typeof plansMessages)["vi"];

const stateTone: Record<AgentRun["state"], StatusTone> = {
  queued: "pending",
  processing: "pending",
  awaitingConfirmation: "pending",
  completed: "success",
  limited: "error",
  failed: "error",
  cancelled: "neutral",
};

/** The label of a known progress code; any other code is generic progress. */
function milestoneLabel(copy: Copy, milestone: string): string {
  const known: Record<string, string> = {
    queued: copy["agent.milestone.queued"],
    findingCandidates: copy["agent.milestone.findingCandidates"],
    buildingSchedule: copy["agent.milestone.buildingSchedule"],
    checkingSchedule: copy["agent.milestone.checkingSchedule"],
    repairingDraft: copy["agent.milestone.repairingDraft"],
    finished: copy["agent.milestone.finished"],
  };
  return known[milestone] ?? copy["agent.milestone.other"];
}

/** The saved state and progress of a run, and why it stopped. */
export function RunStatus({ run }: { run: AgentRun }) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  return (
    <div className="space-y-2">
      <p className="flex flex-wrap items-center gap-2">
        <StatusChip
          label={copy[`agent.state.${run.state}`]}
          tone={stateTone[run.state]}
        />
        <span>{milestoneLabel(copy, run.milestone)}</span>
      </p>
      {run.outcome &&
        (run.outcome.severity === "error" ? (
          <FeedbackBanner tone="error" message={run.outcome.message} />
        ) : (
          <p>{run.outcome.message}</p>
        ))}
    </div>
  );
}
