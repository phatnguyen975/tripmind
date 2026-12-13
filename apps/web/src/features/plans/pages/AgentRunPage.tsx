import { useEffect, useRef, useState } from "react";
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
import { journeyStep } from "../model/journeyStep";
import { describePlanningProblem } from "../model/planningProblem";
import { useAgentConfirmation } from "../model/useAgentConfirmation";
import { useAgentProgress } from "../model/useAgentProgress";
import { useAgentProposal } from "../model/useAgentProposal";
import { useAgentResult } from "../model/useAgentResult";
import { useAgentRun } from "../model/useAgentRun";
import { useAgentSelection } from "../model/useAgentSelection";
import { useResultAdoption } from "../model/useResultAdoption";
import { usePlanningSession } from "../model/usePlanningSession";
import { AgentResultView } from "../ui/AgentResultView";
import { AgentRunLayout } from "../ui/AgentRunLayout";
import { JourneySteps } from "../ui/JourneySteps";
import { PlanAccessGate } from "../ui/PlanAccessGate";
import { ProposalReview } from "../ui/ProposalReview";
import { ResultAdoption } from "../ui/ResultAdoption";
import { ResultFold } from "../ui/ResultFold";
import {
  RunAlternatives,
  RunPausedNotice,
  RunProgressBar,
  RunSupersededNotice,
} from "../ui/RunProgress";
import { RunStatus } from "../ui/RunStatus";
import { TripBrief } from "../ui/TripBrief";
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
    run: runId === null ? undefined : run.data,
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
  // The reads answer with the not-found surface.
  const onGone = () => {
    void session.refetch();
    void run.refetch();
  };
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
    onGone,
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
  const adoption = useResultAdoption({
    client,
    accountId,
    sessionId,
    runId,
    writingRef,
    isCurrent,
    onSessionProblem,
    onGone,
    rereadSession: () => session.refetch(),
    rereadRun: () => run.refetch(),
    rereadResult: () => result.refetch(),
    onApplied: () =>
      setAnnouncement((previous) => ({
        id: (previous?.id ?? 0) + 1,
        message: copy.adoptApplied,
      })),
  });
  // A finished generation may have applied its result to the draft, and the
  // workspace revisions are what a later write is checked against. A new
  // generation also ends what was said about adopting the earlier result.
  const wasWorking = useRef(false);
  const working = isActiveRun(run.data);
  const rereadSession = session.refetch;
  const clearAdoption = adoption.clear;
  useEffect(() => {
    if (wasWorking.current && !working) void rereadSession();
    if (!wasWorking.current && working) clearAdoption();
    wasWorking.current = working;
  }, [working, rereadSession, clearAdoption]);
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
  const resultUnavailable =
    result.error !== null &&
    describePlanningProblem(result.error).kind === "agentResultUnavailable";
  const state = run.data?.state;
  // Without a result to show, the way forward is in the workspace. A
  // replaced run already says so.
  const noResult =
    !superseded &&
    (resultUnavailable ||
      ((state === "failed" || state === "limited") &&
        !run.data?.resultAvailable));
  const folded =
    run.data !== undefined &&
    run.data.resultAvailable &&
    !isActiveRun(run.data) &&
    state !== "awaitingConfirmation" &&
    result.error === null;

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
              run.data && (
                <div className="space-y-4">
                  {(proposal.data || result.data) && (
                    <>
                      <TripBrief
                        inputs={session.data.inputs}
                        budgetVnd={
                          // A group budget is read only through the evaluation.
                          session.data.evaluation?.budget.amountVnd ??
                          session.data.inputs.individualBudgetVnd
                        }
                      />
                      <JourneySteps current={journeyStep(run.data)} />
                    </>
                  )}
                  {result.data ? (
                    <AgentResultView
                      sessionId={sessionId}
                      result={result.data}
                      inputs={session.data.inputs}
                      earlier={isActiveRun(run.data)}
                      offerDraft={
                        !superseded &&
                        !result.outdated &&
                        run.data.state === "completed" &&
                        result.data.validation.state === "valid" &&
                        result.data.appliedDraftRevision !== null
                      }
                    />
                  ) : result.error && !resultUnavailable ? (
                    <FeedbackBanner
                      tone="error"
                      message={copy.resultReadFailed}
                      action={
                        <Button onClick={() => void result.refetch()}>
                          {copy.tryAgain}
                        </Button>
                      }
                    />
                  ) : result.loading ? (
                    <p role="status">{copy.resultLoading}</p>
                  ) : null}
                  <ResultAdoption
                    sessionId={sessionId}
                    offered={
                      !superseded &&
                      !result.outdated &&
                      session.data.state === "open" &&
                      run.data.actions.adoptResult &&
                      result.data?.validation.state === "invalid" &&
                      result.data.resultRevision !== adoption.adopted
                    }
                    editable={
                      !superseded &&
                      !isActiveRun(run.data) &&
                      ((adoption.adopted !== null &&
                        (result.data === undefined ||
                          result.data.resultRevision === adoption.adopted)) ||
                        (result.data?.validation.state === "invalid" &&
                          result.data.appliedDraftRevision !== null))
                    }
                    held={selections.pending || confirmation.pending}
                    controls={adoption}
                    resultRevision={result.data?.resultRevision ?? null}
                    onConfirm={(resultRevision) =>
                      adoption.adopt({
                        inputRevision: session.data!.inputRevision,
                        draftRevision: session.data!.draft.draftRevision,
                        resultRevision,
                      })
                    }
                  />
                  {proposal.data ? (
                    <ResultFold
                      folded={folded}
                      reselectable={
                        !superseded && run.data.actions.editSelection
                      }
                      fallbackFocus={heading}
                    >
                      <ProposalReview
                        sessionId={sessionId}
                        proposal={proposal.data}
                        // A replaced run keeps its content and offers no action.
                        run={
                          superseded
                            ? { ...run.data, actions: noActions }
                            : run.data
                        }
                        inputs={session.data.inputs}
                        selections={{
                          ...selections,
                          pending: selections.pending || adoption.pending,
                        }}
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
                        reading={run.isFetching || adoption.pending}
                      />
                    </ResultFold>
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
                  ) : null}
                </div>
              )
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
                {noResult && <RunAlternatives sessionId={sessionId} />}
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
