import { useCallback } from "react";
import { useSession } from "@/app/providers/SessionContext";
import { AdminMemberReportsPage, CompanionsPage } from "@/features/matching";

/** Registered outside RequireAuth so 401/403 access gates render inline. */
export function CompanionsRoute() {
  const {
    status,
    account,
    httpClient,
    sessionVersion,
    signOutLocal,
    isCurrentSession,
  } = useSession();

  const handleSessionExpired = useCallback(() => {
    if (isCurrentSession(sessionVersion)) {
      signOutLocal("sessionExpired");
    }
  }, [isCurrentSession, sessionVersion, signOutLocal]);

  return (
    <CompanionsPage
      key={`${account?.id ?? "signed-out"}:${sessionVersion}`}
      status={status}
      account={account}
      client={httpClient}
      onSessionExpired={handleSessionExpired}
    />
  );
}

/** Registered outside RequireAuth so 401/403 access gates render inline. */
export function AdminMemberReportsRoute() {
  const {
    status,
    account,
    httpClient,
    sessionVersion,
    signOutLocal,
    isCurrentSession,
  } = useSession();

  const handleSessionExpired = useCallback(() => {
    if (isCurrentSession(sessionVersion)) {
      signOutLocal("sessionExpired");
    }
  }, [isCurrentSession, sessionVersion, signOutLocal]);

  return (
    <AdminMemberReportsPage
      key={`${account?.id ?? "signed-out"}:${sessionVersion}`}
      status={status}
      account={account}
      client={httpClient}
      onSessionExpired={handleSessionExpired}
    />
  );
}
