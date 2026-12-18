import { getAppEnv } from "@/app/config/env";
import { useSession } from "@/app/providers/SessionContext";
import { useParams } from "react-router";
import {
  AgentLimitsPage,
  AgentRunPage,
  NewPlanPage,
  PlannerPage,
  PlansPage,
  SchedulePage,
  SharedScheduleEditPage,
} from "@/features/plans";

function usePlanPageProps() {
  const {
    status,
    account,
    httpClient,
    plansDenied,
    denyPlans,
    signOutLocal,
    sessionVersion,
    isCurrentSession,
  } = useSession();
  return {
    key: `${account?.id ?? "signed-out"}:${sessionVersion}`,
    props: {
      status,
      account,
      client: httpClient,
      denied: plansDenied,
      denyPlans,
      signOutLocal,
      isCurrent: () => isCurrentSession(sessionVersion),
    },
  };
}

export function PlansRoute() {
  const { key, props } = usePlanPageProps();
  return <PlansPage key={key} {...props} agentMode={getAppEnv().agentMode} />;
}

export function NewPlanRoute() {
  const { key, props } = usePlanPageProps();
  return <NewPlanPage key={key} {...props} agentMode={getAppEnv().agentMode} />;
}

export function PlannerRoute() {
  const { key, props } = usePlanPageProps();
  const { sessionId = "" } = useParams();
  return (
    <PlannerPage
      key={`${key}:${sessionId}`}
      {...props}
      sessionId={sessionId}
      agentMode={getAppEnv().agentMode}
    />
  );
}

export function AgentRunRoute() {
  const { key, props } = usePlanPageProps();
  const { sessionId = "" } = useParams();
  return (
    <AgentRunPage
      key={`${key}:${sessionId}`}
      {...props}
      sessionId={sessionId}
      agentMode={getAppEnv().agentMode}
    />
  );
}

export function ScheduleRoute() {
  const { key, props } = usePlanPageProps();
  return <SchedulePage key={key} {...props} />;
}

export function SharedScheduleEditRoute() {
  const { key, props } = usePlanPageProps();
  return <SharedScheduleEditPage key={key} {...props} />;
}

export function AgentLimitsRoute() {
  const { status, account, httpClient, sessionVersion, notice } = useSession();
  return (
    <AgentLimitsPage
      key={`${account?.id ?? "signed-out"}:${sessionVersion}`}
      status={status}
      account={account}
      client={httpClient}
      sessionEnded={notice === "sessionExpired"}
    />
  );
}
