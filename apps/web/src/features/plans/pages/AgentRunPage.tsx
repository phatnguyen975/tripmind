import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useLocale } from "@/shared/i18n";
import { Button, FeedbackBanner } from "@/shared/ui";
import { getPlanningSession, plansQueryKeys } from "../api/plansApi";
import { plansMessages } from "../locales/messages";
import {
  planAccess,
  sessionIdPattern,
  usePlanRequestOutcome,
  type PlanAccessProps,
} from "../model/planAccess";
import { useAgentRun } from "../model/useAgentRun";
import { AgentRunLayout } from "../ui/AgentRunLayout";
import { PlanAccessGate } from "../ui/PlanAccessGate";
import { RunStatus } from "../ui/RunStatus";
import { usePageHeading } from "../ui/usePageHeading";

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
  const { client, account, sessionId, agentMode } = props;
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const heading = usePageHeading(copy.agentRunTitle);
  const access = planAccess(props);
  const accountId = account?.id ?? "";
  const known = agentMode && sessionIdPattern.test(sessionId);
  const session = useQuery({
    queryKey: plansQueryKeys.session(accountId, sessionId, locale),
    queryFn: ({ signal }) =>
      getPlanningSession(client, sessionId, locale, signal),
    enabled: access === "eligible" && known,
    retry: false,
    gcTime: 0,
    refetchOnReconnect: false,
    placeholderData: keepPreviousData,
  });
  const runId =
    access === "eligible" && session.data?.mode === "agent"
      ? (session.data.currentRunId ?? null)
      : null;
  const run = useAgentRun({ client, accountId, sessionId, runId });
  const outcome = usePlanRequestOutcome(session.error ?? run.error, props);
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
          <AgentRunLayout sessionId={sessionId}>
            {session.data.mode !== "agent" ? (
              <p>{copy.agentRunManual}</p>
            ) : runId === null ? (
              <p>{copy.agentRunNone}</p>
            ) : run.data ? (
              <RunStatus run={run.data} />
            ) : run.isError ? (
              <FeedbackBanner
                tone="error"
                message={copy.agentReadFailed}
                action={
                  <Button onClick={() => void run.refetch()}>
                    {copy.tryAgain}
                  </Button>
                }
              />
            ) : (
              <p role="status">{copy.agentChecking}</p>
            )}
          </AgentRunLayout>
        )}
      </PlanAccessGate>
    </section>
  );
}
