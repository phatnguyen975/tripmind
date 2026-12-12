import { keepPreviousData, useQuery } from "@tanstack/react-query";
import type { HttpClient } from "@/shared/api";
import type { SupportedLocale } from "@/shared/i18n";
import { getPlanningSession, plansQueryKeys } from "../api/plansApi";

interface Options {
  client: HttpClient;
  accountId: string;
  sessionId: string;
  locale: SupportedLocale;
  enabled: boolean;
}

/** The one read of a session that the workspace and its run route share. */
export function usePlanningSession({
  client,
  accountId,
  sessionId,
  locale,
  enabled,
}: Options) {
  const queryKey = plansQueryKeys.session(accountId, sessionId, locale);
  const session = useQuery({
    queryKey,
    queryFn: ({ signal }) =>
      getPlanningSession(client, sessionId, locale, signal),
    enabled,
    retry: false,
    gcTime: 0,
    // A later read must never replace a stored write, so the session is
    // read only on entry, on a language change and on request.
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    // Switching language keeps the shown session until the new read lands.
    placeholderData: keepPreviousData,
  });
  return { session, queryKey };
}
