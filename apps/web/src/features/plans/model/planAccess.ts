import { useCallback, useEffect } from "react";
import { useNavigate } from "react-router";
import type { HttpClient, SessionAccount } from "@/shared/api";
import {
  describePlanningProblem,
  type PlanningProblem,
} from "./planningProblem";

export interface PlanAccessProps {
  status: "restoring" | "authenticated" | "unauthenticated";
  account: SessionAccount | null;
  client: HttpClient;
  /** A planning request was denied for this account and session. */
  denied: boolean;
  denyPlans: (accountId: string) => void;
  signOutLocal: (notice: "sessionExpired") => void;
  isCurrent: () => boolean;
}

// Session identifiers are UUIDs; any other address names no session.
export const sessionIdPattern =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export type PlanAccess = "restoring" | "signedOut" | "ineligible" | "eligible";

export function planAccess({
  status,
  account,
  denied,
}: Pick<PlanAccessProps, "status" | "account" | "denied">): PlanAccess {
  if (status === "restoring") return "restoring";
  if (status === "unauthenticated" || !account) return "signedOut";
  return account.role === "member" && !denied ? "eligible" : "ineligible";
}

/**
 * Applies the session outcome of a failed planning request: a denial hides
 * planning for this account and session, and a final 401 returns to sign-in.
 */
export function usePlanRequestOutcome(
  error: unknown,
  { account, denyPlans, signOutLocal, isCurrent }: PlanAccessProps,
) {
  const navigate = useNavigate();
  const kind = error ? describePlanningProblem(error).kind : null;
  const accountId = account?.id ?? "";
  useEffect(() => {
    if (!isCurrent()) return;
    if (kind === "accessDenied" && accountId) denyPlans(accountId);
    if (kind === "unauthenticated") {
      signOutLocal("sessionExpired");
      navigate("/signin", { replace: true });
    }
  }, [kind, accountId, denyPlans, signOutLocal, isCurrent, navigate]);
  return kind;
}

/** Handles a denial or an expiry reported by a planning write. */
export function useSessionProblemHandler({
  account,
  denyPlans,
  signOutLocal,
  isCurrent,
}: PlanAccessProps) {
  const navigate = useNavigate();
  const accountId = account?.id ?? "";
  return useCallback(
    (problem: PlanningProblem) => {
      if (!isCurrent()) return;
      if (problem.kind === "accessDenied" && accountId) denyPlans(accountId);
      if (problem.kind === "unauthenticated") {
        signOutLocal("sessionExpired");
        navigate("/signin", { replace: true });
      }
    },
    [accountId, denyPlans, signOutLocal, isCurrent, navigate],
  );
}
