import { useSession } from "@/app/providers/SessionContext";
import { NewPlanPage, PlansPage, SchedulePage } from "@/features/plans";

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
  return <PlansPage key={key} {...props} />;
}

export function NewPlanRoute() {
  const { key, props } = usePlanPageProps();
  return <NewPlanPage key={key} {...props} />;
}

export function ScheduleRoute() {
  const { key, props } = usePlanPageProps();
  return <SchedulePage key={key} {...props} />;
}
