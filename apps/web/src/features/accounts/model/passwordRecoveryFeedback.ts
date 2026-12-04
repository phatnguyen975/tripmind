import type { getAccountMessages } from "../locales/messages";

type AccountMessages = ReturnType<typeof getAccountMessages>;

/**
 * Builds localized recovery rate-limit guidance, adding the server's
 * Retry-After seconds when the browser is allowed to read that header.
 */
export function formatRecoveryRateLimit(
  messages: AccountMessages,
  retryAfterSeconds?: number,
): string {
  if (!retryAfterSeconds) return messages.recoveryRateLimited;
  return `${messages.recoveryRateLimited} ${messages.retryAfterSeconds.replace(
    "{seconds}",
    String(retryAfterSeconds),
  )}`;
}
