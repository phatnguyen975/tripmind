export const REPORT_REASON_MAX_LENGTH = 500;

export type ReportReasonValidation =
  { ok: true; trimmed: string } | { ok: false; error: "required" | "tooLong" };

export function validateReportReason(raw: string): ReportReasonValidation {
  const trimmed = raw.trim();
  if (trimmed.length === 0) {
    return { ok: false, error: "required" };
  }
  if (trimmed.length > REPORT_REASON_MAX_LENGTH) {
    return { ok: false, error: "tooLong" };
  }
  return { ok: true, trimmed };
}

export function createIdempotencyKey(): string {
  if (
    typeof crypto !== "undefined" &&
    typeof crypto.randomUUID === "function"
  ) {
    return crypto.randomUUID();
  }
  return `report-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}
