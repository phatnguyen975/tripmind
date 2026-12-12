import { useQuery } from "@tanstack/react-query";
import { useSearchParams } from "react-router";
import { useLocale } from "@/shared/i18n";
import { listMyGroupsWithBudgets, plansQueryKeys } from "../api/plansApi";
import { plansMessages } from "../locales/messages";
import {
  planAccess,
  usePlanRequestOutcome,
  useSessionProblemHandler,
  type PlanAccessProps,
} from "../model/planAccess";
import { NewPlanForm } from "../ui/NewPlanForm";
import { PlanAccessGate } from "../ui/PlanAccessGate";
import { usePageHeading } from "../ui/usePageHeading";

export type NewPlanPageProps = PlanAccessProps & {
  /** Whether the creator can choose Agent Mode. */
  agentMode: boolean;
};

export function NewPlanPage(props: NewPlanPageProps) {
  const { client, account } = props;
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const heading = usePageHeading(copy.newTitle);
  const access = planAccess(props);
  const accountId = account?.id ?? "";
  const [params] = useSearchParams();
  const onSessionProblem = useSessionProblemHandler(props);
  const groups = useQuery({
    queryKey: plansQueryKeys.groups(accountId),
    queryFn: ({ signal }) => listMyGroupsWithBudgets(client, signal),
    enabled: access === "eligible",
    retry: false,
    gcTime: 0,
  });
  const outcome = usePlanRequestOutcome(groups.error, props);
  const load =
    outcome === "accessDenied"
      ? "denied"
      : groups.data
        ? "ready"
        : groups.isError
          ? "error"
          : "pending";

  return (
    <section className="mx-auto w-full max-w-[44rem] space-y-6">
      <h1 ref={heading} tabIndex={-1} className="text-3xl font-bold">
        {copy.newTitle}
      </h1>
      <PlanAccessGate
        access={access}
        load={load}
        onRetry={() => void groups.refetch()}
      >
        <p>{props.agentMode ? copy.modeIntro : copy.newIntro}</p>
        {groups.data && (
          <NewPlanForm
            client={client}
            groups={groups.data}
            preselectGroupId={params.get("group")}
            onSessionProblem={onSessionProblem}
            agentMode={props.agentMode}
          />
        )}
      </PlanAccessGate>
    </section>
  );
}
