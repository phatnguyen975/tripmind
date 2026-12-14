import { z } from "zod";
import { ApiError } from "@/shared/api";
import type { SupportedLocale } from "@/shared/i18n";
import {
  agentUsageLimit,
  type AgentUsageLimit,
} from "../api/agentUsageLimitsApi";

export type DailyLimitEntry =
  { kind: "valid"; value: number } | { kind: "required" } | { kind: "invalid" };

/** Reads a typed limit: a whole number from 0 to 100, as the server accepts. */
export function readDailyLimitEntry(entry: string): DailyLimitEntry {
  const text = entry.trim();
  if (text === "") return { kind: "required" };
  if (!/^\d+$/.test(text) || Number(text) > 100) return { kind: "invalid" };
  return { kind: "valid", value: Number(text) };
}

export type AgentLimitStatus = "paused" | "default" | "changed";

/** The status a limit card shows. */
export function agentLimitStatus({
  dailyLimit,
  isDefault,
}: Pick<AgentUsageLimit, "dailyLimit" | "isDefault">): AgentLimitStatus {
  if (dailyLimit === 0) return "paused";
  return isDefault ? "default" : "changed";
}

export type AgentLimitProblem =
  | { kind: "signedOut" }
  | { kind: "forbidden" }
  | { kind: "invalidInput"; pointers: string[] }
  | { kind: "conflict"; currentLimit: AgentUsageLimit }
  | { kind: "alreadyAtValue"; currentLimit: AgentUsageLimit }
  | { kind: "retryable" };

const staleLimit = z.object({ currentLimit: agentUsageLimit });

const problemType = (name: string) => `urn:tripmind:problem:${name}`;

/**
 * Decodes a failed limit request into the outcome the page recovers from.
 * A change passes the value it meant to save: a stale revision that already
 * holds it is a retry of an applied change, or the same change by another
 * administrator, and needs no alert.
 */
export function describeAgentLimitProblem(
  error: unknown,
  intendedLimit?: number,
): AgentLimitProblem {
  if (!(error instanceof ApiError)) return { kind: "retryable" };
  const { status, problem } = error;
  if (status === 401) return { kind: "signedOut" };
  const is = (name: string, expected: number) =>
    status === expected && problem.type === problemType(name);
  if (is("access-denied", 403)) return { kind: "forbidden" };
  if (is("invalid-input", 422)) {
    return {
      kind: "invalidInput",
      pointers: (problem.errors ?? []).map(({ pointer }) => pointer),
    };
  }
  if (is("agent-usage-limit-revision-stale", 409)) {
    const stale = staleLimit.safeParse(problem);
    if (!stale.success) return { kind: "retryable" };
    const { currentLimit } = stale.data;
    return currentLimit.dailyLimit === intendedLimit
      ? { kind: "alreadyAtValue", currentLimit }
      : { kind: "conflict", currentLimit };
  }
  return { kind: "retryable" };
}

const TIME_ZONE = "Asia/Ho_Chi_Minh";

/**
 * "00:00 ngày 21/12/2026" or "00:00 on 21 Dec 2026" in Ho Chi Minh City time.
 * Every space is non-breaking, so the time and date never wrap apart.
 */
export function formatAgentLimitTime(
  iso: string,
  locale: SupportedLocale,
): string {
  const instant = new Date(iso);
  const time = new Intl.DateTimeFormat("en-GB", {
    timeZone: TIME_ZONE,
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  }).format(instant);
  const date = new Intl.DateTimeFormat(locale === "vi" ? "vi-VN" : "en-GB", {
    timeZone: TIME_ZONE,
    day: locale === "vi" ? "2-digit" : "numeric",
    month: locale === "vi" ? "2-digit" : "short",
    year: "numeric",
  }).format(instant);
  const joined = `${time} ${locale === "vi" ? "ngày" : "on"} ${date}`;
  return joined.replaceAll(" ", "\u00a0");
}
