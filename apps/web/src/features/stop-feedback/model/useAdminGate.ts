import { useEffect, useRef, type RefObject } from "react";
import { adminAccess, type AdminAccess } from "./adminAccess";
import type { StopReportProblem } from "./stopReportProblem";

export interface AdminGateInput {
  status: "restoring" | "authenticated" | "unauthenticated";
  role: string | undefined;
  /** What the screen's read ran into. */
  problem: StopReportProblem["kind"] | null;
  /** The screen has data to show. */
  hasData: boolean;
  /** The viewer's session ended while the app was open. */
  sessionEnded: boolean;
  onSessionExpired: () => void;
  heading: RefObject<HTMLHeadingElement | null>;
}

/** The access an administrator screen has, and what follows from losing it. */
export function useAdminGate({
  status,
  role,
  problem,
  hasData,
  sessionEnded,
  onSessionExpired,
  heading,
}: AdminGateInput): AdminAccess {
  const access = adminAccess(status, role, problem);

  useEffect(() => {
    if (problem === "unauthenticated") onSessionExpired();
  }, [problem, onSessionExpired]);

  // An access state that takes the place of the screen is focused, so that
  // the change is not missed. A first load leaves focus at the document start.
  const blocked = access === "signedOut" || access === "denied";
  const dataShown = useRef(false);
  useEffect(() => {
    if (!blocked && hasData) dataShown.current = true;
  }, [blocked, hasData]);
  useEffect(() => {
    if (blocked && (dataShown.current || sessionEnded)) {
      heading.current?.focus();
    }
  }, [blocked, sessionEnded, heading]);

  return access;
}
