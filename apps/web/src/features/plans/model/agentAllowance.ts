import type { SupportedLocale } from "@/shared/i18n";
import type { AgentAllowance } from "../api/agentAllowanceApi";
import { agentAllowanceMessages } from "../locales/agentAllowanceMessages";
import { formatAgentLimitTime } from "./agentUsageLimits";

export interface AgentAllowanceView {
  /** The shared chip treatment; the chip text carries the same meaning. */
  tone: "success" | "pending" | "error";
  chip: string;
  /** Runs left, and the reset time unless new runs are paused. */
  sentence: string;
  /** Why Start is disabled, or `null` while runs are left. */
  reason: string | null;
}

const tones = {
  available: "success",
  exhausted: "pending",
  disabled: "error",
} as const;

const fill = (text: string, values: Record<string, string | number>) =>
  text.replace(/\{(\w+)\}/g, (match, name: string) =>
    name in values ? String(values[name]) : match,
  );

/**
 * What the allowance group shows for one read. A group session names its
 * group and says the runs are shared; times are in Ho Chi Minh City.
 */
export function describeAgentAllowance(
  { scope, status, dailyLimit, remaining, resetAt }: AgentAllowance,
  { locale, groupName }: { locale: SupportedLocale; groupName: string | null },
): AgentAllowanceView {
  const copy = agentAllowanceMessages[locale];
  const time = formatAgentLimitTime(resetAt, locale);
  const left = fill(copy[`remaining.${scope}`], {
    r: remaining,
    l: dailyLimit,
    g: groupName ?? "",
  });
  return {
    tone: tones[status],
    chip: copy[`chip.${status}`],
    sentence:
      status === "disabled" ? left : `${left} ${fill(copy.resetAt, { time })}`,
    reason:
      status === "available"
        ? null
        : fill(copy[`reason.${status}.${scope}`], { time }),
  };
}
