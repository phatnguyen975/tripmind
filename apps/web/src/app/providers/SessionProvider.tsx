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
    const unsubscribe = manager.subscribe((snapshot) => {
      if (currentAccountId.current !== snapshot.account?.id) {
        void queryClient.cancelQueries({ queryKey: ["groups"] });
        queryClient.removeQueries({ queryKey: ["groups"] });
      }
      currentAccountId.current = snapshot.account?.id ?? null;
      setDeniedAccount(null);
      setAccount(snapshot.account);
      setStatus(snapshot.account ? "authenticated" : "unauthenticated");
    });

    let active = true;
    void manager.renewSession({ silent: true }).then((restored) => {
      if (!active) return;
      if (!restored) {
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

  const applySignedIn = useCallback(
    (payload: SessionPayload) => {
      setNotice(null);
      queryClient.clear();
      manager.setSession(payload);
    },
    [manager, queryClient],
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
      denyGroups,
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
      denyGroups,
    ],
  );

  return (
    <SessionContext.Provider value={value}>{children}</SessionContext.Provider>
  );
}
