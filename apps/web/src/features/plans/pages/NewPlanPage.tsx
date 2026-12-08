import { useQuery } from "@tanstack/react-query";
import { useLocale } from "@/shared/i18n";
import { listMyGroupsWithBudgets, plansQueryKeys } from "../api/plansApi";
import { plansMessages } from "../locales/messages";
import {
  planAccess,
  usePlanRequestOutcome,
  type PlanAccessProps,
} from "../model/planAccess";
import { PlanAccessGate } from "../ui/PlanAccessGate";
import { usePageHeading } from "../ui/usePageHeading";

export type NewPlanPageProps = PlanAccessProps;

export function NewPlanPage(props: NewPlanPageProps) {
  const { client, account } = props;
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const heading = usePageHeading(copy.newTitle);
  const access = planAccess(props);
  const accountId = account?.id ?? "";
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
        <p>{copy.newIntro}</p>
      </PlanAccessGate>
    </section>
  );
}
