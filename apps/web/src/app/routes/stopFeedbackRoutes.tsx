import { useCallback } from "react";
import { useSession } from "@/app/providers/SessionContext";
import { MyStopReportsPage } from "@/features/stop-feedback";

/** Registered under `RequireAuth`, which sends a signed-out visitor away. */
export function MyStopReportsRoute() {
  const {
    account,
    httpClient,
    signOutLocal,
    sessionVersion,
    isCurrentSession,
  } = useSession();
  const expireSession = useCallback(() => {
    if (isCurrentSession(sessionVersion)) signOutLocal("sessionExpired");
  }, [isCurrentSession, sessionVersion, signOutLocal]);
  return (
    <MyStopReportsPage
      key={`${account?.id ?? "signed-out"}:${sessionVersion}`}
      client={httpClient}
      account={account}
      onSessionExpired={expireSession}
    />
  );
}
