import { useQuery } from "@tanstack/react-query";
import type { Ref } from "react";
import { Link } from "react-router";
import type { HttpClient, SessionAccount } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, Panel, usePageHeading } from "@/shared/ui";
import { getAgentUsageLimits } from "../api/agentUsageLimitsApi";
import { agentLimitsMessages } from "../locales/agentLimitsMessages";
import { describeAgentLimitProblem } from "../model/agentUsageLimits";
import { AgentLimitCard } from "../ui/AgentLimitCard";

const titleClass =
  "text-[length:var(--font-title)] leading-tight font-bold text-[var(--text)]";

export interface AgentLimitsPageProps {
  client: HttpClient;
  status: "restoring" | "authenticated" | "unauthenticated";
  account: SessionAccount | null;
}

/** The administrator page for the daily Agent Mode limits. */
export function AgentLimitsPage({
  client,
  status,
  account,
}: AgentLimitsPageProps) {
  const { locale } = useLocale();
  const copy = agentLimitsMessages[locale];
  const isAdmin = status === "authenticated" && account?.role === "admin";
  const limits = useQuery({
    queryKey: ["agent-usage-limits", account?.id],
    queryFn: ({ signal }) => getAgentUsageLimits(client, signal),
    enabled: isAdmin,
  });
  const problem = limits.isError
    ? describeAgentLimitProblem(limits.error).kind
    : null;
  const signedOut = status === "unauthenticated" || problem === "signedOut";
  const denied =
    (status === "authenticated" && !isAdmin) || problem === "forbidden";
  // Focus moves once the outcome is known, so a refusal is not missed.
  const heading = usePageHeading(
    copy.title,
    status !== "restoring" && !(isAdmin && limits.isPending),
  );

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
          <AgentLimitCard limit={limits.data.individual} />
          <AgentLimitCard limit={limits.data.group} />
        </div>
      ) : (
        <p role="status">{copy.loading}</p>
      )}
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
