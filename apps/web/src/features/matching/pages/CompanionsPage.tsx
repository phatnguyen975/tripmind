import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import type { HttpClient, SessionAccount } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import {
  Button,
  FeedbackBanner,
  LiveAnnouncer,
  type Announcement,
} from "@/shared/ui";
import {
  getMyMatchingConsent,
  matchingQueryKeys,
  optInToMatching,
  optOutOfMatching,
} from "../api/matchingApi";
import { matchingMessages } from "../locales/messages";
import { describeMatchingProblem } from "../model/matchingProblem";
import { MatchingAccessState } from "../ui/MatchingAccessState";
import { MatchingConsentCard } from "../ui/MatchingConsentCard";
import { MatchingTabs, type MatchingTabId } from "../ui/MatchingTabs";

export interface CompanionsPageProps {
  status: "restoring" | "unauthenticated" | "authenticated";
  account: SessionAccount | null;
  client: HttpClient;
  onSessionExpired?: () => void;
  renderCandidatesPanel?: () => ReactNode;
  renderBlockedPanel?: () => ReactNode;
}

export function CompanionsPage({
  status,
  account,
  client,
  onSessionExpired,
  renderCandidatesPanel,
  renderBlockedPanel,
}: CompanionsPageProps) {
  const { locale } = useLocale();
  const msg = matchingMessages[locale];
  const queryClient = useQueryClient();
  const [activeTab, setActiveTab] = useState<MatchingTabId>("candidates");
  const [updateError, setUpdateError] = useState<string | null>(null);
  const [announcement, setAnnouncement] = useState<Announcement | null>(null);

  const accountId = account?.id ?? "";
  const isActiveMember =
    status === "authenticated" && account?.role === "member";

  const consentQuery = useQuery({
    queryKey: matchingQueryKeys.consent(accountId),
    queryFn: ({ signal }) => getMyMatchingConsent(client, { locale, signal }),
    enabled: isActiveMember && Boolean(accountId),
    retry: false,
  });

  const optInMutation = useMutation({
    mutationFn: () => optInToMatching(client, { locale }),
    onSuccess: (nextConsent) => {
      setUpdateError(null);
      queryClient.setQueryData(
        matchingQueryKeys.consent(accountId),
        nextConsent,
      );
      setActiveTab("candidates");
      setAnnouncement({
        id: Date.now(),
        message: msg.consent.announcedOptIn,
      });
    },
    onError: (error) => {
      const problem = describeMatchingProblem(error);
      if (problem.kind === "unauthenticated") {
        onSessionExpired?.();
        return;
      }
      if (problem.kind === "interestsRequired") {
        setUpdateError(msg.consent.missingInterests);
        return;
      }
      setUpdateError(msg.consent.updateError);
    },
  });

  const optOutMutation = useMutation({
    mutationFn: () => optOutOfMatching(client, { locale }),
    onSuccess: (nextConsent) => {
      setUpdateError(null);
      queryClient.setQueryData(
        matchingQueryKeys.consent(accountId),
        nextConsent,
      );
      queryClient.removeQueries({
        queryKey: matchingQueryKeys.candidates(accountId),
      });
      queryClient.removeQueries({
        queryKey: matchingQueryKeys.blocks(accountId),
      });
      setAnnouncement({
        id: Date.now(),
        message: msg.consent.announcedOptOut,
      });
    },
    onError: (error) => {
      const problem = describeMatchingProblem(error);
      if (problem.kind === "unauthenticated") {
        onSessionExpired?.();
        return;
      }
      setUpdateError(msg.consent.updateError);
    },
  });

  if (status === "restoring") {
    return (
      <div className="mx-auto w-full max-w-[48rem]">
        <FeedbackBanner tone="loading" message={msg.consent.loading} />
      </div>
    );
  }

  if (status === "unauthenticated" || !account) {
    return <MatchingAccessState kind="signedOut" />;
  }

  if (account.role !== "member") {
    return <MatchingAccessState kind="forbidden" />;
  }

  const consentProblem = consentQuery.error
    ? describeMatchingProblem(consentQuery.error)
    : null;

  if (consentProblem?.kind === "unauthenticated") {
    return <MatchingAccessState kind="signedOut" />;
  }
  if (consentProblem?.kind === "accessDenied") {
    return <MatchingAccessState kind="forbidden" />;
  }

  const consent = consentQuery.data;

  return (
    <div className="mx-auto w-full max-w-[48rem] space-y-6">
      <LiveAnnouncer announcement={announcement} />

      <header className="space-y-1">
        <h1 className="text-2xl font-bold text-[var(--text)]">
          {msg.pageTitle}
        </h1>
        <p className="text-sm text-[var(--muted)]">{msg.pageSubtitle}</p>
      </header>

      {consentQuery.isPending ? (
        <FeedbackBanner tone="loading" message={msg.consent.loading} />
      ) : null}

      {consentQuery.isError ? (
        <FeedbackBanner
          tone="error"
          message={msg.consent.loadError}
          action={
            <Button
              type="button"
              variant="secondary"
              onClick={() => void consentQuery.refetch()}
            >
              {msg.consent.retry}
            </Button>
          }
        />
      ) : null}

      {consent ? (
        <>
          <MatchingConsentCard
            consent={consent}
            isUpdating={optInMutation.isPending || optOutMutation.isPending}
            updateError={updateError}
            onOptIn={() => optInMutation.mutate()}
            onOptOut={() => optOutMutation.mutate()}
          />

          {consent.optedIn ? (
            <section className="space-y-4">
              <MatchingTabs activeTab={activeTab} onSelectTab={setActiveTab} />

              <div
                id={`matching-panel-${activeTab}`}
                role="tabpanel"
                aria-labelledby={`matching-tab-${activeTab}`}
              >
                {activeTab === "candidates"
                  ? renderCandidatesPanel?.()
                  : renderBlockedPanel?.()}
              </div>
            </section>
          ) : null}
        </>
      ) : null}
    </div>
  );
}
