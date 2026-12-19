import type { StopReportProblem } from "./stopReportProblem";

export type AdminAccess = "restoring" | "signedOut" | "denied" | "granted";

/**
 * What an administrator screen may show. The session names only the role, so
 * a suspended or pending administrator is refused by the server's answer.
 */
export function adminAccess(
  status: "restoring" | "authenticated" | "unauthenticated",
  role: string | undefined,
  problem: StopReportProblem["kind"] | null,
): AdminAccess {
  if (status === "restoring") return "restoring";
  if (status === "unauthenticated" || problem === "unauthenticated") {
    return "signedOut";
  }
  if (role !== "admin" || problem === "accessDenied") return "denied";
  return "granted";
}
