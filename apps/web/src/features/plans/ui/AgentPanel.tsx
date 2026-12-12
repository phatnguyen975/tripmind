import { useEffect, useId, useRef, useState } from "react";
import { Link } from "react-router";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import {
  Button,
  FeedbackBanner,
  LiveAnnouncer,
  Panel,
  StatusChip,
  type Announcement,
  type StatusTone,
} from "@/shared/ui";
import type { AgentRun } from "../api/agentRunSchemas";
import type { PlanningSession } from "../api/planningSchemas";
import { plansMessages } from "../locales/messages";
import { describePlanningProblem } from "../model/planningProblem";
import type { PlanningProblem } from "../model/planningProblem";
import { useAgentRun } from "../model/useAgentRun";
import { useAgentStart, type StartNotice } from "../model/useAgentStart";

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

interface Props {
  client: HttpClient;
  accountId: string;
  session: PlanningSession;
  /** A draft or input write runs or is stale, so revisions are not settled. */
  blocked: boolean;
  createKey: () => string;
  isCurrent: () => boolean;
  onRunStarted: (runId: string) => void;
  onRefresh: () => Promise<unknown>;
  onClosed: (state: "saved" | "cancelled", scheduleId: string | null) => void;
  onSessionProblem: (problem: PlanningProblem) => void;
}

/** The current Agent run of a workspace, or an explicit Start. */
export function AgentPanel({
  client,
  accountId,
  session,
  blocked,
  createKey,
  isCurrent,
  onRunStarted,
  onRefresh,
  onClosed,
  onSessionProblem,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const heading = useId();
  const startRef = useRef<HTMLButtonElement>(null);
  const [started, setStarted] = useState<AgentRun | null>(null);
  const [announcement, setAnnouncement] = useState<Announcement | null>(null);
  const announce = (message: string) =>
    setAnnouncement((previous) => ({ id: (previous?.id ?? 0) + 1, message }));

  const runId = session.currentRunId ?? null;
  const read = useAgentRun({
    client,
    accountId,
    sessionId: session.sessionId,
    runId,
    initial: started,
  });
  const run = read.data;
  const readProblem = read.error
    ? describePlanningProblem(read.error)
    : undefined;
  const readKind = readProblem?.kind;
  useEffect(() => {
    if (
      readKind === "accessDenied" ||
      readKind === "unauthenticated" ||
      readKind === "sessionNotFound"
    ) {
      onSessionProblem({ kind: readKind });
    }
  }, [readKind, onSessionProblem]);

  const { start, pending, notice } = useAgentStart({
    client,
    session,
    createKey,
    isCurrent,
    onStarted: (next) => {
      setStarted(next);
      onRunStarted(next.runId);
      announce(
        copy.agentStarted.replace("{state}", copy[`agent.state.${next.state}`]),
      );
    },
    onRefresh,
    onClosed,
    onSessionProblem,
  });

  const outdated =
    run !== undefined && run.inputRevision < session.inputRevision;
  const working =
    !outdated && (run?.state === "queued" || run?.state === "processing");
  const reading = runId !== null && read.isPending;
  // The button stays focusable while held, so focus never drops to the page.
  const held = blocked || pending || reading || working;

  const press = () => {
    if (held) return;
    announce(copy.agentStarting);
    void start();
  };
  /** Try again goes away with its notice, so focus moves to Start first. */
  const retry = () => {
    startRef.current?.focus();
    press();
  };

  const noticeText: Record<StartNotice, string> = {
    groupBudget: copy.agentGroupBudget,
    invalidInputs: copy.agentInvalidInputs,
    unavailable: copy.agentUnavailable,
    busy: copy.agentBusy,
    unconfirmed: copy.agentUnconfirmed,
    stale: copy.agentStale,
    rejected: copy.agentRejected,
  };
  const groupId = session.inputs.group?.groupId;
  const noticeAction =
    notice === "busy" || notice === "unconfirmed" ? (
      <Button onClick={retry}>{copy.tryAgain}</Button>
    ) : notice === "groupBudget" && groupId ? (
      <Link
        to={`/groups/${encodeURIComponent(groupId)}`}
        className="inline-flex min-h-11 items-center font-semibold underline underline-offset-4"
      >
        {copy.agentOpenGroup}
      </Link>
    ) : undefined;

  return (
    <section aria-labelledby={heading}>
      <Panel className="space-y-3">
        <h2 id={heading} className="text-xl font-bold">
          {copy.agentTitle}
        </h2>
        {runId === null && (
          <p className="text-[var(--muted)]">{copy.agentIdle}</p>
        )}
        {reading && <p>{copy.agentChecking}</p>}
        {run && (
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
        )}
        {readKind === "runNotFound" && <p>{copy.agentRunMissing}</p>}
        {read.isError && readKind !== "runNotFound" && (
          <FeedbackBanner
            tone="error"
            message={copy.agentReadFailed}
            action={
              <Button onClick={() => void read.refetch()}>
                {copy.tryAgain}
              </Button>
            }
          />
        )}
        {outdated && <p role="status">{copy.agentEarlierInputs}</p>}
        {notice && (
          <FeedbackBanner
            tone="error"
            message={noticeText[notice]}
            action={noticeAction}
          />
        )}
        <Button
          ref={startRef}
          variant={runId === null || outdated ? "primary" : "secondary"}
          aria-disabled={held || undefined}
          className="aria-disabled:cursor-not-allowed aria-disabled:opacity-55"
          onClick={press}
        >
          {pending
            ? copy.agentStarting
            : runId === null
              ? copy.agentStart
              : copy.agentStartNew}
        </Button>
        <LiveAnnouncer announcement={announcement} testId="agent-announcer" />
      </Panel>
    </section>
  );
}
