import { useRef, useState } from "react";
import { useLocale } from "@/shared/i18n";
import {
  Button,
  FeedbackBanner,
  LiveAnnouncer,
  type Announcement,
} from "@/shared/ui";
import { plansMessages } from "../locales/messages";
import {
  planAccess,
  sessionIdPattern,
  usePlanRequestOutcome,
  useSessionProblemHandler,
  type PlanAccessProps,
} from "../model/planAccess";
import { isActiveRun } from "../model/followAgentRun";
import { isRunSuperseded } from "../model/isRunSuperseded";
import { describePlanningProblem } from "../model/planningProblem";
import { useAgentConfirmation } from "../model/useAgentConfirmation";
import { useAgentProgress } from "../model/useAgentProgress";
import { useAgentProposal } from "../model/useAgentProposal";
import { useAgentResult } from "../model/useAgentResult";
import { useAgentRun } from "../model/useAgentRun";
import { useAgentSelection } from "../model/useAgentSelection";
import { usePlanningSession } from "../model/usePlanningSession";
import { AgentRunLayout } from "../ui/AgentRunLayout";
import { PlanAccessGate } from "../ui/PlanAccessGate";
import { ProposalReview } from "../ui/ProposalReview";
import {
  RunPausedNotice,
  RunProgressBar,
  RunSupersededNotice,
} from "../ui/RunProgress";
import { RunStatus } from "../ui/RunStatus";
import { usePageHeading } from "../ui/usePageHeading";
import { useRunAnnouncement } from "../ui/useRunAnnouncement";

const noActions = {
  editSelection: false,
  confirmSelection: false,
  adoptResult: false,
};

export type AgentRunPageProps = PlanAccessProps & {
  sessionId: string;
  /** Whether the run route exists in this build. */
  agentMode: boolean;
};

/**
 * The current run of an Agent session. It resolves the run from the session,
 * so opening or reloading it only reads and never starts work.
 */
export function AgentRunPage(props: AgentRunPageProps) {
  const { client, account, sessionId, agentMode, isCurrent } = props;
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const heading = usePageHeading(copy.agentRunTitle);
  const access = planAccess(props);
  const accountId = account?.id ?? "";
  const known = agentMode && sessionIdPattern.test(sessionId);
  const { session } = usePlanningSession({
    client,
    accountId,
    sessionId,
    locale,
    enabled: access === "eligible" && known,
  });
  const runId =
    access === "eligible" && session.data?.mode === "agent"
      ? (session.data.currentRunId ?? null)
      : null;
  const run = useAgentRun({ client, accountId, sessionId, runId });
  const progress = useAgentProgress({
    client,
    accountId,
    sessionId,
    runId,
    run,
    isCurrent,
  });
  const proposal = useAgentProposal({
    client,
    accountId,
    sessionId,
    runId: run.data?.proposalAvailable ? runId : null,
  });
  const result = useAgentResult({
    client,
    accountId,
    sessionId,
    runId: run.data?.resultAvailable ? runId : null,
  });
  const outcome = usePlanRequestOutcome(
    session.error ?? run.error ?? proposal.error ?? result.error,
    props,
  );
  const runProgress = useRunAnnouncement(run.data);
  const superseded =
    run.data !== undefined &&
    session.data !== undefined &&
    isRunSuperseded(run.data, session.data.inputRevision);
  const onSessionProblem = useSessionProblemHandler(props);
  const writingRef = useRef(false);
  const writes = {
    client,
    accountId,
    sessionId,
    runId,
    writingRef,
    isCurrent,
    onSessionProblem,
    onReload: async () => !(await proposal.refetch()).isError,
    onRefused: () => run.refetch(),
    // The reads answer with the not-found surface.
    onGone: () => {
      void session.refetch();
      void run.refetch();
    },
  };
  const selections = useAgentSelection({
    ...writes,
    onStored: () => void run.refetch(),
  });
  const [announcement, setAnnouncement] = useState<Announcement | null>(null);
  const confirmation = useAgentConfirmation({
    ...writes,
    onConfirmed: (next) => {
      // This message says the new state, so progress does not repeat it.
      runProgress.markHeard(next);
      setAnnouncement((previous) => ({
        id: (previous?.id ?? 0) + 1,
        message: copy.confirmDone.replace(
          "{state}",
          copy[`agent.state.${next.state}`],
        ),
      }));
    },
  });
  const load =
    !known || outcome === "sessionNotFound" || outcome === "runNotFound"
      ? "notFound"
      : outcome === "accessDenied"
        ? "denied"
        : session.data
          ? "ready"
          : session.isError
            ? "error"
            : "pending";

  // Without a proposal to read, the run status already says what happens.
  const proposalFailed =
    proposal.isError &&
    describePlanningProblem(proposal.error).kind !== "agentProposalUnavailable";

  return (
    <section className="mx-auto w-full max-w-6xl space-y-6">
      <h1
        ref={heading}
        tabIndex={-1}
        className="text-3xl font-bold break-words"
      >
        {copy.agentRunTitle}
      </h1>
      <PlanAccessGate
        access={access}
        load={load}
        onRetry={() => void session.refetch()}
        notFound={{
          title: copy.notFoundTitle,
          body: copy.notFoundBody,
          to: "/plans",
          label: copy.backToPlans,
        }}
      >
        {session.data && (
          <AgentRunLayout
            sessionId={sessionId}
            below={
              run.data &&
              (proposal.data ? (
                <ProposalReview
                  sessionId={sessionId}
                  proposal={proposal.data}
                  // A replaced run keeps its content and offers no action.
                  run={
                    superseded ? { ...run.data, actions: noActions } : run.data
                  }
                  inputs={session.data.inputs}
                  budgetVnd={
                    // A group budget is read only through the evaluation.
                    session.data.evaluation?.budget.amountVnd ??
                    session.data.inputs.individualBudgetVnd
                  }
                  selections={selections}
                  confirmation={
                    superseded
                      ? {
                          ...confirmation,
                          pressed: false,
                          // Retrying is an action; a reason to read is not.
                          notice:
                            confirmation.notice === "busy" ||
                            confirmation.notice === "failed"
                              ? null
                              : confirmation.notice,
                        }
                      : confirmation
                  }
                  reading={run.isFetching}
                />
              ) : proposalFailed ? (
                <FeedbackBanner
                  tone="error"
                  message={copy.proposalReadFailed}
                  action={
                    <Button onClick={() => void proposal.refetch()}>
                      {copy.tryAgain}
                    </Button>
                  }
                />
              ) : proposal.isLoading ? (
                <p role="status">{copy.proposalLoading}</p>
              ) : null)
            }
          >
            {session.data.mode !== "agent" ? (
              <p>{copy.agentRunManual}</p>
            ) : runId === null ? (
              <p>{copy.agentRunNone}</p>
            ) : run.data || run.isError ? (
              <>
                {run.data && <RunStatus run={run.data} />}
                {isActiveRun(run.data) && <RunProgressBar />}
                {superseded && <RunSupersededNotice sessionId={sessionId} />}
                {progress.paused && (
                  <RunPausedNotice
                    readFailed={run.isError}
                    onCheck={progress.checkNow}
                    fallbackFocus={heading}
                  />
                )}
                {/* A failed reread keeps the old status, which may be out of date. */}
                {run.isError && !progress.paused && (
                  <FeedbackBanner
                    tone="error"
                    message={copy.agentReadFailed}
                    action={
                      <Button onClick={progress.checkNow}>
                        {copy.tryAgain}
                      </Button>
                    }
                  />
                )}
              </>
            ) : (
              <p role="status">{copy.agentChecking}</p>
            )}
          </AgentRunLayout>
        )}
      </PlanAccessGate>
      <LiveAnnouncer announcement={announcement} testId="confirm-announcer" />
      <LiveAnnouncer
        announcement={runProgress.announcement}
        testId="progress-announcer"
      />
    </section>
  );
}
