import { useInfiniteQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import { useLocale } from "@/shared/i18n";
import { listPlanningSessions, plansQueryKeys } from "../api/plansApi";
import { plansMessages } from "../locales/messages";
import {
  planAccess,
  usePlanRequestOutcome,
  type PlanAccessProps,
} from "../model/planAccess";
import { PlanAccessGate } from "../ui/PlanAccessGate";
import { usePageHeading } from "../ui/usePageHeading";

export type PlansPageProps = PlanAccessProps;

export function PlansPage(props: PlansPageProps) {
  const { client, account } = props;
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const heading = usePageHeading(copy.plansTitle);
  const access = planAccess(props);
  const accountId = account?.id ?? "";
  const drafts = useInfiniteQuery({
    queryKey: plansQueryKeys.sessions(accountId),
    initialPageParam: null as string | null,
    queryFn: ({ signal, pageParam }) =>
      listPlanningSessions(client, signal, pageParam),
    getNextPageParam: (page) => page.nextCursor,
    enabled: access === "eligible",
    retry: false,
    gcTime: 0,
  });
  const outcome = usePlanRequestOutcome(drafts.error, props);
  const load =
    outcome === "accessDenied"
      ? "denied"
      : drafts.data
        ? "ready"
        : drafts.isError
          ? "error"
          : "pending";

  return (
    <section className="mx-auto w-full max-w-6xl space-y-6">
      <h1 ref={heading} tabIndex={-1} className="text-3xl font-bold">
        {copy.plansTitle}
      </h1>
      <PlanAccessGate
        access={access}
        load={load}
        onRetry={() => void drafts.refetch()}
      >
        <p>{copy.plansIntro}</p>
        <Link
          to="/plans/new"
          className="inline-flex min-h-[44px] items-center rounded-[var(--radius-control)] border border-[var(--action)] bg-[var(--action)] px-3.5 py-2 font-semibold text-[var(--on-action)] no-underline hover:brightness-90"
        >
          {copy.newPlan}
        </Link>
      </PlanAccessGate>
    </section>
  );
}
