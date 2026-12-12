import {
  keepPreviousData,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useCallback, useState } from "react";
import { useNavigate } from "react-router";
import { useLocale } from "@/shared/i18n";
import type {
  PlanningEvaluation,
  PlanningSession,
} from "../api/planningSchemas";
import { getPlanningSession, plansQueryKeys } from "../api/plansApi";
import type { Schedule } from "../api/scheduleSchemas";
import { schedulesQueryKeys } from "../api/schedulesApi";
import { plansMessages } from "../locales/messages";
import {
  planAccess,
  usePlanRequestOutcome,
  useSessionProblemHandler,
  type PlanAccessProps,
} from "../model/planAccess";
import type { PlanningProblem } from "../model/planningProblem";
import { saveNoticeFor } from "../model/saveNotice";
import { PlanAccessGate } from "../ui/PlanAccessGate";
import { Planner } from "../ui/Planner";
import { usePageHeading } from "../ui/usePageHeading";

export type PlannerPageProps = PlanAccessProps & {
  sessionId: string;
  /** Whether Agent Mode sessions get their Agent panel. */
  agentMode: boolean;
  /** Makes the `Idempotency-Key` of a Save or Start; a test supplies its own. */
  createIdempotencyKey?: () => string;
};

const newSaveKey = () => crypto.randomUUID();

// Session identifiers are UUIDs; any other address names no session.
const sessionIdPattern =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export function PlannerPage(props: PlannerPageProps) {
  const {
    client,
    account,
    sessionId,
    isCurrent,
    createIdempotencyKey = newSaveKey,
  } = props;
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const heading = usePageHeading(copy.plannerTitle);
  const access = planAccess(props);
  const accountId = account?.id ?? "";
  const known = sessionIdPattern.test(sessionId);
  const queryClient = useQueryClient();
  const queryKey = plansQueryKeys.session(accountId, sessionId, locale);
  const session = useQuery({
    queryKey,
    queryFn: ({ signal }) =>
      getPlanningSession(client, sessionId, locale, signal),
    enabled: access === "eligible" && known,
    retry: false,
    gcTime: 0,
    // A later read must never replace a stored write, so the session is
    // read only on entry, on a language change and on request.
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    // Switching language keeps the planner shown until the new read lands.
    placeholderData: keepPreviousData,
  });
  const outcome = usePlanRequestOutcome(session.error, props);
  const handleSessionProblem = useSessionProblemHandler(props);
  // A write reports a session that no longer exists; the read does not.
  const [gone, setGone] = useState(false);
  const onSessionProblem = useCallback(
    (problem: PlanningProblem) => {
      if (problem.kind === "sessionNotFound") setGone(true);
      else handleSessionProblem(problem);
    },
    [handleSessionProblem],
  );
  const load =
    !known || gone || outcome === "sessionNotFound"
      ? "notFound"
      : outcome === "accessDenied"
        ? "denied"
        : session.data
          ? "ready"
          : session.isError
            ? "error"
            : "pending";

  const beforeSend = useCallback(
    () => void queryClient.cancelQueries({ queryKey }),
    [queryClient, queryKey],
  );
  const onStored = useCallback(
    (next: PlanningSession) => {
      void queryClient.cancelQueries({ queryKey });
      queryClient.setQueryData(queryKey, next);
    },
    [queryClient, queryKey],
  );
  // Every language's read of the session resumes the new run.
  const onRunStarted = useCallback(
    (currentRunId: string) =>
      queryClient.setQueriesData<PlanningSession>(
        { queryKey: plansQueryKeys.sessionReads(accountId, sessionId) },
        (current) => current && { ...current, currentRunId },
      ),
    [queryClient, accountId, sessionId],
  );
  const onClosed = useCallback(
    (state: "saved" | "cancelled", scheduleId: string | null) =>
      queryClient.setQueryData<PlanningSession>(
        queryKey,
        (current) =>
          current && {
            ...current,
            state,
            scheduleId,
            evaluationStatus: "closed",
            evaluation: null,
          },
      ),
    [queryClient, queryKey],
  );
  const onReload = useCallback(async () => {
    const result = await session.refetch();
    if (!result.isSuccess || !isCurrent()) return false;
    heading.current?.focus();
    return true;
  }, [session, isCurrent, heading]);

  // One read of the session: the 200 replaces the shown session, and a
  // failure keeps the shown one. A 401, 403 or 404 reaches the page's own
  // outcome handling through the query error.
  const onRecheck = useCallback(async () => {
    const result = await session.refetch();
    if (!result.isSuccess || !isCurrent()) return null;
    return result.data;
  }, [session, isCurrent]);

  const navigate = useNavigate();
  const onSaved = useCallback(
    (saved: Schedule, groupName: string | null) => {
      void queryClient.invalidateQueries({
        queryKey: plansQueryKeys.sessions(accountId),
      });
      void queryClient.invalidateQueries({
        queryKey: schedulesQueryKeys.all(accountId),
      });
      navigate(`/schedules/${encodeURIComponent(saved.scheduleId)}`, {
        state: saveNoticeFor(groupName),
      });
    },
    [queryClient, accountId, navigate],
  );
  // Only the evaluation changes: the revisions and the draft stay as shown.
  const onEvaluation = useCallback(
    (evaluation: PlanningEvaluation) =>
      queryClient.setQueryData<PlanningSession>(
        queryKey,
        (current) => current && { ...current, evaluation },
      ),
    [queryClient, queryKey],
  );

  return (
    <section className="mx-auto w-full max-w-6xl space-y-6">
      <h1
        ref={heading}
        tabIndex={-1}
        className="text-3xl font-bold break-words"
      >
        {copy.plannerTitle}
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
          <Planner
            session={session.data}
            client={client}
            agentMode={props.agentMode}
            onStored={onStored}
            onClosed={onClosed}
            onSessionProblem={onSessionProblem}
            onReload={onReload}
            onRecheck={onRecheck}
            createKey={createIdempotencyKey}
            accountId={accountId}
            onRunStarted={onRunStarted}
            onSaved={onSaved}
            onEvaluation={onEvaluation}
            beforeSend={beforeSend}
            isCurrent={isCurrent}
          />
        )}
      </PlanAccessGate>
    </section>
  );
}
