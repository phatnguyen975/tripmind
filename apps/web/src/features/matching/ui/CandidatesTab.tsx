import { useInfiniteQuery } from "@tanstack/react-query";
import { useRef, useState } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, FeedbackBanner, Panel, Spinner } from "@/shared/ui";
import { listMatchingCandidates, matchingQueryKeys } from "../api/matchingApi";
import type { MatchingCandidate } from "../api/matchingSchemas";
import { matchingMessages } from "../locales/messages";
import { describeMatchingProblem } from "../model/matchingProblem";
import { CandidateCard } from "./CandidateCard";
import { CandidateProfileDialog } from "./CandidateProfileDialog";

const PAGE_SIZE = 10;

export interface CandidatesTabProps {
  accountId: string;
  client: HttpClient;
  onSessionExpired?: () => void;
  onRequestBlock: (
    candidate: MatchingCandidate,
    trigger: HTMLButtonElement | null,
  ) => void;
  onRequestReport: (
    candidate: MatchingCandidate,
    trigger: HTMLButtonElement | null,
  ) => void;
}

export function CandidatesTab({
  accountId,
  client,
  onSessionExpired,
  onRequestBlock,
  onRequestReport,
}: CandidatesTabProps) {
  const { locale } = useLocale();
  const msg = matchingMessages[locale].candidates;
  const [profileCandidate, setProfileCandidate] =
    useState<MatchingCandidate | null>(null);
  const profileTriggerRef = useRef<HTMLButtonElement | null>(null);

  const candidatesQuery = useInfiniteQuery({
    queryKey: matchingQueryKeys.candidates(accountId),
    initialPageParam: null as string | null,
    queryFn: ({ pageParam, signal }) =>
      listMatchingCandidates(client, {
        limit: PAGE_SIZE,
        cursor: pageParam,
        locale,
        signal,
      }),
    getNextPageParam: (lastPage) => lastPage.nextCursor,
    retry: false,
  });

  const pages = candidatesQuery.data?.pages ?? [];
  const items = pages.flatMap((page) => page.items);
  const hasLoadedPages = pages.length > 0;
  const problem = candidatesQuery.error
    ? describeMatchingProblem(candidatesQuery.error)
    : null;

  if (problem?.kind === "unauthenticated") {
    onSessionExpired?.();
  }

  const recheckDropped = pages.some(
    (page) => page.nextCursor !== null && page.items.length < PAGE_SIZE,
  );

  const closeProfile = () => {
    setProfileCandidate(null);
    profileTriggerRef.current?.focus();
    profileTriggerRef.current = null;
  };

  if (candidatesQuery.isPending) {
    return <FeedbackBanner tone="loading" message={msg.loading} />;
  }

  if (candidatesQuery.isError && !hasLoadedPages) {
    if (problem?.kind === "unavailable") {
      return (
        <FeedbackBanner
          tone="error"
          message={`${msg.unavailableTitle} ${msg.unavailableBody}`}
          action={
            <Button
              type="button"
              variant="secondary"
              onClick={() => void candidatesQuery.refetch()}
            >
              {msg.tryAgain}
            </Button>
          }
        />
      );
    }
    if (problem?.kind === "consentRequired") {
      return <FeedbackBanner tone="error" message={msg.consentRequired} />;
    }
    if (problem?.kind === "interestsRequired") {
      return <FeedbackBanner tone="error" message={msg.interestsRequired} />;
    }
    return (
      <FeedbackBanner
        tone="error"
        message={msg.genericError}
        action={
          <Button
            type="button"
            variant="secondary"
            onClick={() => void candidatesQuery.refetch()}
          >
            {msg.tryAgain}
          </Button>
        }
      />
    );
  }

  if (
    candidatesQuery.isFetchNextPageError === false &&
    candidatesQuery.isError &&
    (problem?.kind === "consentRequired" ||
      problem?.kind === "interestsRequired" ||
      problem?.kind === "accessDenied")
  ) {
    return (
      <FeedbackBanner
        tone="error"
        message={
          problem.kind === "interestsRequired"
            ? msg.interestsRequired
            : msg.consentRequired
        }
      />
    );
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-end gap-2">
        <Button
          type="button"
          variant="secondary"
          disabled={candidatesQuery.isRefetching}
          onClick={() => void candidatesQuery.refetch()}
        >
          {candidatesQuery.isRefetching ? (
            <Spinner label={msg.loading} />
          ) : (
            msg.refresh
          )}
        </Button>
      </div>

      {recheckDropped ? (
        <FeedbackBanner tone="info" message={msg.recheckDropped} />
      ) : null}

      {items.length === 0 ? (
        <Panel className="space-y-2 text-center">
          <h3 className="text-base font-bold text-[var(--text)]">
            {msg.emptyTitle}
          </h3>
          <p className="text-sm text-[var(--muted)]">{msg.emptyBody}</p>
        </Panel>
      ) : (
        <ul className="space-y-3" aria-label={msg.refresh}>
          {items.map((candidate) => (
            <li key={candidate.memberId}>
              <CandidateCard
                candidate={candidate}
                onViewProfile={(selected, trigger) => {
                  profileTriggerRef.current = trigger;
                  setProfileCandidate(selected);
                }}
                onBlock={(selected, trigger) =>
                  onRequestBlock(selected, trigger)
                }
                onReport={(selected, trigger) =>
                  onRequestReport(selected, trigger)
                }
              />
            </li>
          ))}
        </ul>
      )}

      {candidatesQuery.isFetchNextPageError ? (
        <FeedbackBanner
          tone="error"
          message={
            problem?.kind === "unavailable"
              ? msg.loadMoreUnavailable
              : msg.genericError
          }
          action={
            <Button
              type="button"
              variant="secondary"
              onClick={() => void candidatesQuery.fetchNextPage()}
            >
              {msg.tryAgain}
            </Button>
          }
        />
      ) : null}

      {candidatesQuery.hasNextPage ? (
        <div className="flex justify-center">
          <Button
            type="button"
            variant="secondary"
            disabled={candidatesQuery.isFetchingNextPage}
            onClick={() => void candidatesQuery.fetchNextPage()}
          >
            {candidatesQuery.isFetchingNextPage ? (
              <Spinner label={msg.loadingMore} />
            ) : (
              msg.loadMore
            )}
          </Button>
        </div>
      ) : null}

      <CandidateProfileDialog
        candidate={profileCandidate}
        onClose={closeProfile}
        onBlock={(selected) => {
          const trigger = profileTriggerRef.current;
          setProfileCandidate(null);
          onRequestBlock(selected, trigger);
        }}
        onReport={(selected) => {
          const trigger = profileTriggerRef.current;
          setProfileCandidate(null);
          onRequestReport(selected, trigger);
        }}
      />
    </div>
  );
}
