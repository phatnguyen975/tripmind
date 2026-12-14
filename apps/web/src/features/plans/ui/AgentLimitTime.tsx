import type { SupportedLocale } from "@/shared/i18n";
import { formatAgentLimitTime } from "../model/agentUsageLimits";

/**
 * A change time such as "00:00 on 21 Dec 2026". It moves to the next line as
 * one unit, and only where a line is too narrow for it does it break, between
 * the time and the date.
 */
export function AgentLimitTime({
  iso,
  locale,
}: {
  iso: string;
  locale: SupportedLocale;
}) {
  const [time, joiner, ...date] = formatAgentLimitTime(iso, locale).split(
    "\u00a0",
  );
  return (
    <span className="inline-block">
      <span className="whitespace-nowrap">{`${time}\u00a0${joiner}`}</span>{" "}
      <span className="whitespace-nowrap">{date.join("\u00a0")}</span>
    </span>
  );
}
