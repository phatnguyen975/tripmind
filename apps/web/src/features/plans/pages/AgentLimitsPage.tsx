import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useEffect, useRef, useState, type Ref } from "react";
import { Link } from "react-router";
import type { HttpClient, SessionAccount } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, Panel, usePageHeading } from "@/shared/ui";
import {
  agentLimitKeys,
  getAgentUsageLimits,
  listAgentUsageLimitChanges,
  type AgentUsageScope,
} from "../api/agentUsageLimitsApi";
import { agentLimitsMessages } from "../locales/agentLimitsMessages";
import { describeAgentLimitProblem } from "../model/agentUsageLimits";
import { AgentLimitCard } from "../ui/AgentLimitCard";
import { AgentLimitForm } from "../ui/AgentLimitForm";
import { AgentLimitHistory } from "../ui/AgentLimitHistory";

const titleClass =
  "text-[length:var(--font-title)] leading-tight font-bold text-[var(--text)]";

export interface AgentLimitsPageProps {
  client: HttpClient;
  status: "restoring" | "authenticated" | "unauthenticated";
  account: SessionAccount | null;
  /** The viewer's session ended while the app was open. */
  sessionEnded: boolean;
}

/** The administrator page for the daily Agent Mode limits. */
export function AgentLimitsPage({
  client,
  status,
  account,
  sessionEnded,
}: AgentLimitsPageProps) {
  const { locale } = useLocale();
  const copy = agentLimitsMessages[locale];
  const isAdmin = status === "authenticated" && account?.role === "admin";
  const limits = useQuery({
    queryKey: agentLimitKeys.limits(account?.id),
    queryFn: ({ signal }) => getAgentUsageLimits(client, signal),
    enabled: isAdmin,
  });
  const [scope, setScope] = useState<AgentUsageScope | null>(null);
  const history = useInfiniteQuery({
    queryKey: [...agentLimitKeys.changes(account?.id), scope],
    queryFn: ({ pageParam, signal }) =>
      listAgentUsageLimitChanges(client, { signal, scope, cursor: pageParam }),
    initialPageParam: null as string | null,
    getNextPageParam: (page) => page.nextCursor,
    enabled: isAdmin,
    // A scope that is left is forgotten, so choosing it again starts over.
    gcTime: 0,
  });
  const [accessLost, setAccessLost] = useState<"signedOut" | "forbidden">();
  // A read or a save can be the first to learn that access has ended.
  const problems = [
    accessLost,
    ...[limits.error, history.error].map(
      (error) => error && describeAgentLimitProblem(error).kind,
    ),
  ];
  const signedOut =
    status === "unauthenticated" || problems.includes("signedOut");
  const denied =
    (status === "authenticated" && !isAdmin) || problems.includes("forbidden");
  // Focus moves once the outcome is known, so a refusal is not missed.
  const heading = usePageHeading(
    copy.title,
    status !== "restoring" && !(isAdmin && limits.isPending),
  );
  // An access state that takes the place of the page is focused, so that the
  // change is not missed. A first load leaves focus at the document start.
  const blocked = signedOut || denied;
  const hasData = Boolean(limits.data ?? history.data);
  const dataShown = useRef(false);
  useEffect(() => {
    if (!blocked && hasData) dataShown.current = true;
  }, [blocked, hasData]);
  useEffect(() => {
    if (blocked && (dataShown.current || sessionEnded)) {
      heading.current?.focus();
    }
  }, [blocked, sessionEnded, heading]);

  if (status === "restoring") return <p role="status">{copy.loading}</p>;
  if (signedOut) {
    return (
      <AccessState
        heading={heading}
        title={copy.signInTitle}
        body={copy.signInBody}
        to="/signin"
        label={copy.signInAction}
      />
    );
  }
  if (denied) {
    return (
      <AccessState
        heading={heading}
        title={copy.deniedTitle}
        body={copy.deniedBody}
        to="/plans"
        label={copy.deniedAction}
      />
    );
  }

  return (
    <section className="mx-auto w-full max-w-[64rem] space-y-6">
      <header className="space-y-2">
        <h1 ref={heading} tabIndex={-1} className={titleClass}>
          {copy.title}
        </h1>
        <p className="max-w-[65ch] text-[var(--muted)]">{copy.intro}</p>
      </header>
      {limits.isError ? (
        <Panel role="alert" className="space-y-3">
          <p>{copy.loadError}</p>
          <Button onClick={() => void limits.refetch()}>{copy.tryAgain}</Button>
        </Panel>
      ) : limits.data ? (
        <div className="grid gap-4 md:grid-cols-2">
          {[limits.data.individual, limits.data.group].map((limit) => (
            <AgentLimitCard key={limit.scope} limit={limit}>
              <AgentLimitForm
                client={client}
                accountId={account?.id}
                limit={limit}
                onAccessLost={setAccessLost}
              />
            </AgentLimitCard>
          ))}
        </div>
      ) : (
        <p role="status">{copy.loading}</p>
      )}
      <AgentLimitHistory
        history={history}
        scope={scope}
        onScopeChange={setScope}
      />
    </section>
  );
}

/** What a viewer without access sees: no limit data, and a way onward. */
function AccessState({
  heading,
  title,
  body,
  to,
  label,
}: {
  heading: Ref<HTMLHeadingElement>;
  title: string;
  body: string;
  to: string;
  label: string;
}) {
  return (
    <Panel className="mx-auto w-full max-w-xl space-y-3">
      <h1 ref={heading} tabIndex={-1} className={titleClass}>
        {title}
      </h1>
      <p>{body}</p>
      <div>
        <Link
          to={to}
          className="inline-flex min-h-11 items-center font-semibold text-[var(--route)] underline underline-offset-4"
        >
          {label}
        </Link>
      </div>
    </Panel>
  );
}
