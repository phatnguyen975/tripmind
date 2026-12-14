import { useId, type ReactNode } from "react";
import { useLocale } from "@/shared/i18n";
import { Panel, StatusChip } from "@/shared/ui";
import type { AgentUsageLimit } from "../api/agentUsageLimitsApi";
import { agentLimitsMessages } from "../locales/agentLimitsMessages";
import { agentLimitStatus } from "../model/agentUsageLimits";
import { AgentLimitTime } from "./AgentLimitTime";

const chipTones = {
  default: "success",
  changed: "pending",
  paused: "error",
} as const;

/**
 * One scope's daily limit, its status and when it last changed, above the
 * controls given as children.
 */
export function AgentLimitCard({
  limit,
  children,
}: {
  limit: AgentUsageLimit;
  children?: ReactNode;
}) {
  const { locale } = useLocale();
  const copy = agentLimitsMessages[locale];
  const titleId = useId();
  const status = agentLimitStatus(limit);
  const [beforeTime, afterTime] = copy.lastChanged.split("{time}");
  const note =
    limit.lastChangedAt === null ? (
      copy.neverChanged.replace("{n}", String(limit.defaultLimit))
    ) : (
      <>
        {beforeTime}
        <AgentLimitTime iso={limit.lastChangedAt} locale={locale} />
        {afterTime}
      </>
    );

  return (
    <Panel role="region" aria-labelledby={titleId} className="space-y-2">
      <h2 id={titleId} className="text-xl font-bold">
        {copy[`scopeTitle.${limit.scope}`]}
      </h2>
      <p className="text-sm text-[var(--muted)]">{copy.current}</p>
      <p className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
        <strong className="text-4xl leading-none text-[var(--route)]">
          {limit.dailyLimit}
        </strong>
        <span>{copy.perDay}</span>
        <StatusChip label={copy[`status.${status}`]} tone={chipTones[status]} />
      </p>
      <p className="text-sm text-[var(--muted)]">
        {note} · {copy.revision.replace("{n}", String(limit.revision))}
      </p>
      {children}
    </Panel>
  );
}
