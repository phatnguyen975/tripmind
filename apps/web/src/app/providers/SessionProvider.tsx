import { useQueryClient } from "@tanstack/react-query";
import {
  useCallback,
  useEffect,
  useMemo,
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
  }, [manager]);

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
    }),
    [
      status,
      account,
      notice,
      clearNotice,
      httpClient,
      applySignedIn,
      signOutLocal,
    ],
  );

  return (
    <SessionContext.Provider value={value}>{children}</SessionContext.Provider>
  );
}
