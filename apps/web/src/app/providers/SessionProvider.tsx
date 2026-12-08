import { useQueryClient } from "@tanstack/react-query";
import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { getAppEnv } from "@/app/config/env";
import {
  createHttpClient,
  createSessionManager,
  type SessionAccount,
  type SessionPayload,
} from "@/shared/api";
import {
  SessionContext,
  type SessionNotice,
  type SessionStatus,
} from "./SessionContext";

export function SessionProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const [status, setStatus] = useState<SessionStatus>("restoring");
  const [account, setAccount] = useState<SessionAccount | null>(null);
  const [notice, setNotice] = useState<SessionNotice>(null);
  const [deniedAccount, setDeniedAccount] = useState<string | null>(null);
  const [plansDeniedAccount, setPlansDeniedAccount] = useState<string | null>(
    null,
  );
  const [sessionVersion, setSessionVersion] = useState(0);
  const sessionVersionRef = useRef(0);
  const currentAccountId = useRef<string | null>(null);

  const [{ manager, httpClient }] = useState(() => {
    const { apiBaseUrl } = getAppEnv();
    const createdManager = createSessionManager({
      baseUrl: apiBaseUrl,
      onSessionLost: () => {
        queryClient.cancelQueries();
        queryClient.clear();
        setAccount(null);
        setStatus("unauthenticated");
        setNotice((prev) => prev ?? "sessionExpired");
      },
    });
    const createdClient = createHttpClient({
      baseUrl: apiBaseUrl,
      sessionManager: createdManager,
    });
    return { manager: createdManager, httpClient: createdClient };
  });

  useEffect(() => {
    const unsubscribe = manager.subscribe((snapshot, change) => {
      const identityChanged =
        currentAccountId.current !== (snapshot.account?.id ?? null);
      if (
        identityChanged ||
        (change === "fresh" && snapshot.account !== null)
      ) {
        void queryClient.cancelQueries({ queryKey: ["groups"] });
        queryClient.removeQueries({ queryKey: ["groups"] });
        void queryClient.cancelQueries({ queryKey: ["plans"] });
        queryClient.removeQueries({ queryKey: ["plans"] });
        setDeniedAccount(null);
        setPlansDeniedAccount(null);
        sessionVersionRef.current++;
        setSessionVersion(sessionVersionRef.current);
      }
      currentAccountId.current = snapshot.account?.id ?? null;
      setAccount(snapshot.account);
      setStatus(snapshot.account ? "authenticated" : "unauthenticated");
    });

    let active = true;
    void manager.renewSession({ silent: true }).then((restored) => {
      if (!active) return;
      if (!restored && !manager.getSnapshot().account) {
        setNotice(null);
        setStatus("unauthenticated");
      }
    });

    return () => {
      active = false;
      unsubscribe();
    };
  }, [manager, queryClient]);

  const denyGroups = useCallback(
    (accountId: string) => {
      if (currentAccountId.current !== accountId) return;
      setDeniedAccount(accountId);
      void queryClient.cancelQueries({ queryKey: ["groups", accountId] });
      queryClient.removeQueries({ queryKey: ["groups", accountId] });
    },
    [queryClient],
  );

  const denyPlans = useCallback(
    (accountId: string) => {
      if (currentAccountId.current !== accountId) return;
      setPlansDeniedAccount(accountId);
      void queryClient.cancelQueries({ queryKey: ["plans", accountId] });
      queryClient.removeQueries({ queryKey: ["plans", accountId] });
    },
    [queryClient],
  );

  const applySignedIn = useCallback(
    (payload: SessionPayload) => {
      setNotice(null);
      queryClient.clear();
      manager.setSession(payload);
    },
    [manager, queryClient],
  );

  const isCurrentSession = useCallback(
    (version: number) => sessionVersionRef.current === version,
    [],
  );

  const signOutLocal = useCallback(
    (nextNotice: SessionNotice = "signedOut") => {
      queryClient.cancelQueries();
      queryClient.clear();
      setNotice(nextNotice);
      manager.clearSession({ broadcast: true, notifyLost: false });
    },
    [manager, queryClient],
  );

  const clearNotice = useCallback(() => setNotice(null), []);

  const value = useMemo(
    () => ({
      status,
      account,
      notice,
      clearNotice,
      setNotice,
      httpClient,
      applySignedIn,
      signOutLocal,
      groupsDenied: !!account && deniedAccount === account.id,
      sessionVersion,
      isCurrentSession,
      denyGroups,
      plansDenied: !!account && plansDeniedAccount === account.id,
      denyPlans,
    }),
    [
      status,
      account,
      notice,
      clearNotice,
      httpClient,
      applySignedIn,
      signOutLocal,
      deniedAccount,
      sessionVersion,
      isCurrentSession,
      denyGroups,
      plansDeniedAccount,
      denyPlans,
    ],
  );

  return (
    <SessionContext.Provider value={value}>{children}</SessionContext.Provider>
  );
}
