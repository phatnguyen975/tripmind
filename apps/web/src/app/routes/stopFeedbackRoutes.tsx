import { useCallback } from "react";
import { useParams } from "react-router";
import { useSession } from "@/app/providers/SessionContext";
import {
  AdminStopReportDetailPage,
  AdminStopReportsPage,
  MyStopReportsPage,
} from "@/features/stop-feedback";

/** Ends the session that a report list found to be over. */
function useExpireSession() {
  const { signOutLocal, sessionVersion, isCurrentSession } = useSession();
  return useCallback(() => {
    if (isCurrentSession(sessionVersion)) signOutLocal("sessionExpired");
  }, [isCurrentSession, sessionVersion, signOutLocal]);
}

/** Registered under `RequireAuth`, which sends a signed-out visitor away. */
export function MyStopReportsRoute() {
  const { account, httpClient, sessionVersion } = useSession();
  const expireSession = useExpireSession();
  return (
    <MyStopReportsPage
      key={`${account?.id ?? "signed-out"}:${sessionVersion}`}
      client={httpClient}
      account={account}
      onSessionExpired={expireSession}
    />
  );
}

/** Registered for everyone: the page says who may see it. */
export function AdminStopReportsRoute() {
  const { status, account, httpClient, sessionVersion, notice } = useSession();
  const expireSession = useExpireSession();
  return (
    <AdminStopReportsPage
      key={`${account?.id ?? "signed-out"}:${sessionVersion}`}
      status={status}
      account={account}
      client={httpClient}
      sessionEnded={notice === "sessionExpired"}
      onSessionExpired={expireSession}
    />
  );
}

export function AdminStopReportDetailRoute() {
  const { reportId = "" } = useParams();
  const { status, account, httpClient, sessionVersion, notice } = useSession();
  const expireSession = useExpireSession();
  return (
    <AdminStopReportDetailPage
      key={`${account?.id ?? "signed-out"}:${sessionVersion}`}
      reportId={reportId}
      status={status}
      account={account}
      client={httpClient}
      sessionEnded={notice === "sessionExpired"}
      onSessionExpired={expireSession}
    />
  );
}
