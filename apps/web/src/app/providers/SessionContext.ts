import { createContext, useContext } from "react";
import type { HttpClient, SessionAccount, SessionPayload } from "@/shared/api";

export type SessionStatus = "restoring" | "authenticated" | "unauthenticated";
export type SessionNotice =
  "signedOut" | "sessionExpired" | "passwordReset" | null;

export interface SessionContextValue {
  status: SessionStatus;
  account: SessionAccount | null;
  notice: SessionNotice;
  clearNotice: () => void;
  setNotice: (notice: SessionNotice) => void;
  httpClient: HttpClient;
  applySignedIn: (payload: SessionPayload) => void;
  signOutLocal: (notice?: SessionNotice) => void;
  groupsDenied: boolean;
  sessionVersion: number;
  isCurrentSession: (version: number) => boolean;
  denyGroups: (accountId: string) => void;
  plansDenied: boolean;
  denyPlans: (accountId: string) => void;
}

export const SessionContext = createContext<SessionContextValue | null>(null);

export function useSession(): SessionContextValue {
  const ctx = useContext(SessionContext);
  if (!ctx) {
    throw new Error("useSession must be used within a SessionProvider");
  }
  return ctx;
}
