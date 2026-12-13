import { useLocale } from "@/shared/i18n";
import { FeedbackBanner, StatusChip, type StatusTone } from "@/shared/ui";
import type { AgentRun } from "../api/agentRunSchemas";
import { plansMessages } from "../locales/messages";
import { milestoneLabel } from "./milestoneLabel";

const stateTone: Record<AgentRun["state"], StatusTone> = {
  queued: "pending",
  processing: "pending",
  awaitingConfirmation: "pending",
  completed: "success",
  limited: "error",
  failed: "error",
  cancelled: "neutral",
};

/** Names a limit that stopped work; any other error has a general name. */
function errorTitle(copy: (typeof plansMessages)["vi"], code: string) {
  const limits: Record<string, string> = {
    toolLimit: copy["agent.limit.toolLimit"],
    processingLimit: copy["agent.limit.processingLimit"],
    repairLimit: copy["agent.limit.repairLimit"],
    providerLimit: copy["agent.limit.providerLimit"],
  };
  return limits[code] ?? copy["agent.limit.other"];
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
          <FeedbackBanner
            tone="error"
            title={errorTitle(copy, run.outcome.code)}
            message={run.outcome.message}
          />
        ) : (
          <p>{run.outcome.message}</p>
        ))}
    </div>
  );
}
