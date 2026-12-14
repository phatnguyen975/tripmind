import type { Page } from "@playwright/test";

/** An allowance read: runs are left unless the overrides say otherwise. */
export function agentAllowance(overrides: Record<string, unknown> = {}) {
  return {
    scope: "individual",
    status: "available",
    dailyLimit: 5,
    used: 3,
    remaining: 2,
    accountingDate: "2026-12-20",
    resetAt: "2026-12-21T00:00:00+07:00",
    ...overrides,
  };
}

/**
 * Answers allowance reads with `current`, which a test may replace. The count
 * of reads is no guide: the development build may abort and repeat the first.
 */
export async function mockAllowance(page: Page, body = agentAllowance()) {
  const allowance = { current: body };
  await page.route(/\/agent-allowance$/, (route) =>
    route.fulfill({ json: allowance.current }),
  );
  return allowance;
}
