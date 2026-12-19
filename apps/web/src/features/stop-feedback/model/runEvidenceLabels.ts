import type { SupportedLocale } from "@/shared/i18n";
import type { AttemptOutcome, ToolCall } from "../api/adminStopReportSchemas";
import { stopFeedbackMessages } from "../locales/messages";

/** The recorded status is open, so an unknown one is shown as recorded. */
export function describeRunStatus(
  locale: SupportedLocale,
  status: string,
): string {
  const { runStatuses } = stopFeedbackMessages[locale].admin;
  return Object.hasOwn(runStatuses, status)
    ? runStatuses[status as keyof typeof runStatuses]
    : status;
}

export function describeCallOrigin(
  locale: SupportedLocale,
  origin: ToolCall["origin"],
): string {
  const { origins, notRecorded } = stopFeedbackMessages[locale].admin;
  return origin === null ? notRecorded : origins[origin];
}

export function describeArgumentValidity(
  locale: SupportedLocale,
  valid: ToolCall["argumentsValid"],
): string {
  const { argumentValidity, notRecorded } = stopFeedbackMessages[locale].admin;
  if (valid === null) return notRecorded;
  return valid ? argumentValidity.valid : argumentValidity.invalid;
}

export function describeAttemptOutcome(
  locale: SupportedLocale,
  outcome: AttemptOutcome,
): string {
  return stopFeedbackMessages[locale].admin.outcomes[outcome];
}
