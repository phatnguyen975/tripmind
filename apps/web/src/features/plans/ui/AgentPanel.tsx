import { useQuery } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState } from "react";
import { Link } from "react-router";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import {
  Button,
  FeedbackBanner,
  LiveAnnouncer,
  Panel,
  type Announcement,
} from "@/shared/ui";
import { getAgentAllowance } from "../api/agentAllowanceApi";
import type { AgentRun } from "../api/agentRunSchemas";
import type { PlanningSession } from "../api/planningSchemas";
import { plansQueryKeys } from "../api/plansApi";
import { agentAllowanceMessages } from "../locales/agentAllowanceMessages";
import { plansMessages } from "../locales/messages";
import { describeAgentAllowance } from "../model/agentAllowance";
import { formatAgentLimitTime } from "../model/agentUsageLimits";
import { describePlanningProblem } from "../model/planningProblem";
import type { PlanningProblem } from "../model/planningProblem";
import { useAgentRun } from "../model/useAgentRun";
import { useAgentStart, type StartNotice } from "../model/useAgentStart";
import { AgentAllowance, ResetTimeText } from "./AgentAllowance";
import { RunStatus } from "./RunStatus";

const linkClass =
  "inline-flex min-h-11 items-center font-semibold underline underline-offset-4";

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
  const allowanceCopy = agentAllowanceMessages[locale];
  const heading = useId();
  const reasonId = useId();
  const startRef = useRef<HTMLButtonElement>(null);
  const refusalRef = useRef<HTMLDivElement>(null);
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

  // Read on open and on refresh only; no timer reads it again at midnight.
  const allowance = useQuery({
    queryKey: plansQueryKeys.allowance(accountId, session.sessionId),
    queryFn: ({ signal }) =>
      getAgentAllowance(client, session.sessionId, { locale, signal }),
    retry: false,
    gcTime: 0,
    staleTime: Infinity,
    refetchOnReconnect: false,
  });
  const allowanceKind = allowance.error
    ? describePlanningProblem(allowance.error).kind
    : undefined;
  // A retry without data puts the query back to pending, so earlier failures
  // are counted: only the very first read is waited for.
  const firstRead = allowance.isPending && allowance.errorUpdateCount === 0;
  const allowanceFailed =
    allowance.isError || (allowance.isPending && !firstRead);
  const allowanceView =
    allowance.data &&
    describeAgentAllowance(allowance.data, {
      locale,
      groupName: session.inputs.group?.name ?? null,
    });
  // A failed read holds nothing: admission still decides.
  const reason = allowanceFailed ? null : (allowanceView?.reason ?? null);

  useEffect(() => {
    for (const kind of [readKind, allowanceKind]) {
      if (
        kind === "accessDenied" ||
        kind === "unauthenticated" ||
        kind === "sessionNotFound"
      ) {
        onSessionProblem({ kind });
        return;
      }
    }
  }, [readKind, allowanceKind, onSessionProblem]);

  const { start, pending, notice, refusal, dismissRefusal } = useAgentStart({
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
      // The admitted run lowered the count.
      void allowance.refetch();
    },
    onRefresh,
    onAllowanceRefresh: () => allowance.refetch(),
    onClosed,
    onSessionProblem,
  });

  // Start is disabled by now, so focus goes to why it was refused.
  useEffect(() => {
    if (refusal) refusalRef.current?.focus();
  }, [refusal]);

  const outdated =
    run !== undefined && run.inputRevision < session.inputRevision;
  const working =
    !outdated && (run?.state === "queued" || run?.state === "processing");
  const reading = runId !== null && read.isPending;
  const busy = blocked || pending || reading || working;
  // The button stays focusable while held, so focus never drops to the page.
  const held = busy || firstRead || reason !== null;

  const send = () => {
    announce(copy.agentStarting);
    void start();
  };
  const press = () => {
    if (!held) send();
  };
  /** Try again goes away with its notice, so focus moves to Start first. */
  const retry = () => {
    startRef.current?.focus();
    // An unconfirmed Start may already be admitted and counted, so it is
    // resent even when no runs are left.
    if (!(notice === "unconfirmed" ? busy : held)) send();
  };
  const refreshAllowance = async () => {
    const result = await allowance.refetch();
    if (!result.isSuccess) return;
    // The new counts replace what an earlier refusal said.
    dismissRefusal();
    announce(allowanceCopy.refreshed);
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
      <Link to={`/groups/${encodeURIComponent(groupId)}`} className={linkClass}>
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
        {run && <RunStatus run={run} />}
        {runId !== null && (
          <p>
            <Link
              to={`/plans/${encodeURIComponent(session.sessionId)}/agent`}
              className={linkClass}
            >
              {copy.agentViewRun}
            </Link>
          </p>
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
        <AgentAllowance
          view={allowanceView}
          resetAt={allowance.data?.resetAt}
          failed={allowanceFailed}
          onRefresh={() => void refreshAllowance()}
        />
        {reason !== null && allowance.data && (
          <p id={reasonId} className="max-w-[65ch]">
            <ResetTimeText
              text={reason}
              resetAt={allowance.data.resetAt}
              locale={locale}
            />{" "}
            {allowanceCopy.manualHint}{" "}
            <Link to="/plans/new" className={linkClass}>
              {allowanceCopy.manualLink}
            </Link>
            .
          </p>
        )}
        {refusal && (
          <FeedbackBanner
            ref={refusalRef}
            tabIndex={-1}
            tone="error"
            message={
              <ResetTimeText
                text={allowanceCopy[
                  `rejected.${refusal.status}.${refusal.scope}`
                ].replace(
                  "{time}",
                  formatAgentLimitTime(refusal.resetAt, locale),
                )}
                resetAt={refusal.resetAt}
                locale={locale}
              />
            }
          />
        )}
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
          aria-describedby={reason === null ? undefined : reasonId}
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
