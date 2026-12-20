import { useCallback, useEffect, useRef, useState } from "react";
import { useSearchParams } from "react-router";
import type { HttpClient, SessionAccount } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import {
  Button,
  FeedbackBanner,
  LiveAnnouncer,
  Panel,
  StatusChip,
  type Announcement,
} from "@/shared/ui";
import { listAdminMemberReports } from "../api/matchingApi";
import type { AdminMemberReport } from "../api/matchingSchemas";
import { formatMatchingMessage, matchingMessages } from "../locales/messages";
import { formatMatchingTimestamp } from "../model/formatTimestamp";
import { describeMatchingProblem } from "../model/matchingProblem";
import { MatchingAccessState } from "../ui/MatchingAccessState";

const ADMIN_REPORTS_PAGE_LIMIT = 20;

export interface AdminMemberReportsPageProps {
  status: "restoring" | "unauthenticated" | "authenticated";
  account: SessionAccount | null;
  client: HttpClient;
  onSessionExpired: () => void;
}

function readFiltersFromParams(searchParams: URLSearchParams) {
  return {
    reporterId: searchParams.get("reporterId")?.trim() ?? "",
    reportedMemberId: searchParams.get("reportedMemberId")?.trim() ?? "",
  };
}

export function AdminMemberReportsPage({
  status,
  account,
  client,
  onSessionExpired,
}: AdminMemberReportsPageProps) {
  const { locale } = useLocale();
  const [announcement, setAnnouncement] = useState<Announcement | null>(null);
  const msg = matchingMessages[locale].adminReports;

  const [searchParams, setSearchParams] = useSearchParams();
  const appliedFilters = readFiltersFromParams(searchParams);

  const [reporterDraft, setReporterDraft] = useState(appliedFilters.reporterId);
  const [reportedDraft, setReportedDraft] = useState(
    appliedFilters.reportedMemberId,
  );
  const [items, setItems] = useState<AdminMemberReport[]>([]);
  const [nextCursor, setNextCursor] = useState<string | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [isLoadingMore, setIsLoadingMore] = useState(false);
  const [validationError, setValidationError] = useState<string | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [isForbidden, setIsForbidden] = useState(false);
  const [reloadNonce, setReloadNonce] = useState(0);

  const abortRef = useRef<AbortController | null>(null);

  const isActiveAdmin = status === "authenticated" && account?.role === "admin";

  const fetchReports = useCallback(
    async (cursor: string | null, append: boolean) => {
      if (!isActiveAdmin) return;
      abortRef.current?.abort();
      const controller = new AbortController();
      abortRef.current = controller;

      if (append) {
        setIsLoadingMore(true);
      } else {
        setIsLoading(true);
        setValidationError(null);
      }
      setLoadError(null);

      try {
        const page = await listAdminMemberReports(client, {
          reporterId: appliedFilters.reporterId || null,
          reportedMemberId: appliedFilters.reportedMemberId || null,
          limit: ADMIN_REPORTS_PAGE_LIMIT,
          cursor,
          locale,
          signal: controller.signal,
        });
        setItems((prev) => (append ? [...prev, ...page.items] : page.items));
        setNextCursor(page.nextCursor);
        setAnnouncement({
          id: Date.now(),
          message: formatMatchingMessage(msg.loadedAnnouncement, {
            count: page.items.length,
          }),
        });
      } catch (error) {
        if (controller.signal.aborted) return;
        const problem = describeMatchingProblem(error);
        if (problem.kind === "unauthenticated") {
          onSessionExpired();
          return;
        }
        if (problem.kind === "accessDenied") {
          setIsForbidden(true);
          return;
        }
        if (problem.kind === "invalidQuery") {
          setValidationError(msg.invalidQueryError);
          if (!append) {
            setItems([]);
            setNextCursor(null);
          }
          return;
        }
        setLoadError(msg.loadError);
      } finally {
        if (!controller.signal.aborted) {
          setIsLoading(false);
          setIsLoadingMore(false);
        }
      }
    },
    [
      appliedFilters.reportedMemberId,
      appliedFilters.reporterId,
      client,
      isActiveAdmin,
      locale,
      msg.invalidQueryError,
      msg.loadError,
      msg.loadedAnnouncement,
      onSessionExpired,
    ],
  );

  useEffect(() => {
    void Promise.resolve().then(() => fetchReports(null, false));
    return () => {
      abortRef.current?.abort();
    };
  }, [fetchReports, reloadNonce]);

  if (status === "restoring") {
    return (
      <Panel className="mx-auto w-full max-w-[48rem]">
        <p className="text-sm text-[var(--muted)]">{msg.loading}</p>
      </Panel>
    );
  }

  if (status === "unauthenticated" || !account) {
    return (
      <MatchingAccessState kind="signedOut" signInBody={msg.accessSignInBody} />
    );
  }

  if (!isActiveAdmin || isForbidden) {
    return (
      <MatchingAccessState
        kind="forbidden"
        forbiddenBody={msg.accessForbiddenBody}
      />
    );
  }

  const handleApplyFilters = (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const next = new URLSearchParams();
    const trimmedReporter = reporterDraft.trim();
    const trimmedReported = reportedDraft.trim();
    if (trimmedReporter) next.set("reporterId", trimmedReporter);
    if (trimmedReported) next.set("reportedMemberId", trimmedReported);
    if (next.toString() === searchParams.toString()) {
      setReloadNonce((n) => n + 1);
      return;
    }
    setSearchParams(next);
  };

  const handleClearFilters = () => {
    setReporterDraft("");
    setReportedDraft("");
    setValidationError(null);
    setAnnouncement({
      id: Date.now(),
      message: msg.filtersClearedAnnouncement,
    });
    if (searchParams.size === 0) {
      setReloadNonce((n) => n + 1);
      return;
    }
    setSearchParams(new URLSearchParams());
  };

  return (
    <div className="mx-auto w-full max-w-[48rem] space-y-5">
      <LiveAnnouncer announcement={announcement} />
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h1 className="text-2xl font-bold text-[var(--text)]">{msg.title}</h1>
          <p className="text-sm text-[var(--muted)]">{msg.subtitle}</p>
        </div>
        <StatusChip tone="neutral" label={msg.readOnlyChip} />
      </header>

      <Panel>
        <form onSubmit={handleApplyFilters} className="space-y-4">
          <h2 className="text-base font-semibold text-[var(--text)]">
            {msg.filterHeading}
          </h2>
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="grid gap-1.5">
              <label
                htmlFor="filter-reporter-id"
                className="text-sm font-semibold text-[var(--text)]"
              >
                {msg.reporterIdLabel}
              </label>
              <input
                id="filter-reporter-id"
                type="text"
                value={reporterDraft}
                onChange={(event) => setReporterDraft(event.target.value)}
                placeholder={msg.reporterIdPlaceholder}
                autoComplete="off"
                className="min-h-[44px] w-full rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--bg)] px-3 py-2 text-sm text-[var(--text)] placeholder:text-[var(--muted)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--focus)]"
              />
            </div>
            <div className="grid gap-1.5">
              <label
                htmlFor="filter-reported-member-id"
                className="text-sm font-semibold text-[var(--text)]"
              >
                {msg.reportedMemberIdLabel}
              </label>
              <input
                id="filter-reported-member-id"
                type="text"
                value={reportedDraft}
                onChange={(event) => setReportedDraft(event.target.value)}
                placeholder={msg.reportedMemberIdPlaceholder}
                autoComplete="off"
                className="min-h-[44px] w-full rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--bg)] px-3 py-2 text-sm text-[var(--text)] placeholder:text-[var(--muted)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--focus)]"
              />
            </div>
          </div>
          {validationError ? (
            <FeedbackBanner tone="error" message={validationError} />
          ) : null}
          <div className="flex flex-wrap gap-3">
            <Button type="submit" disabled={isLoading}>
              {msg.applyFilters}
            </Button>
            <Button
              type="button"
              variant="secondary"
              onClick={handleClearFilters}
              disabled={isLoading}
            >
              {msg.clearFilters}
            </Button>
          </div>
        </form>
      </Panel>

      {loadError ? (
        <FeedbackBanner
          tone="error"
          message={loadError}
          action={
            <Button
              type="button"
              variant="secondary"
              onClick={() => void fetchReports(null, false)}
            >
              {msg.tryAgain}
            </Button>
          }
        />
      ) : null}

      {isLoading ? (
        <Panel>
          <p className="text-sm text-[var(--muted)]">{msg.loading}</p>
        </Panel>
      ) : items.length === 0 && !validationError && !loadError ? (
        <Panel className="space-y-1.5">
          <h2 className="text-base font-semibold text-[var(--text)]">
            {msg.emptyTitle}
          </h2>
          <p className="text-sm text-[var(--muted)]">{msg.emptyBody}</p>
        </Panel>
      ) : (
        <ul className="space-y-4">
          {items.map((report) => (
            <li key={report.reportId}>
              <Panel className="space-y-3">
                <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border)] pb-2">
                  <div className="text-xs text-[var(--muted)]">
                    <span className="font-semibold text-[var(--text)]">
                      {msg.reportIdLabel}:
                    </span>{" "}
                    <span className="font-mono break-all">
                      {report.reportId}
                    </span>
                  </div>
                  <div className="text-xs text-[var(--muted)]">
                    <span className="font-semibold text-[var(--text)]">
                      {msg.reportedAtLabel}:
                    </span>{" "}
                    {formatMatchingTimestamp(report.reportedAt, locale)}
                  </div>
                </div>

                <div className="grid gap-3 sm:grid-cols-2">
                  <div className="space-y-0.5">
                    <p className="text-xs font-semibold text-[var(--muted)]">
                      {msg.reporterLabel}
                    </p>
                    <p className="text-sm font-semibold text-[var(--text)]">
                      {report.reporter.displayName}
                    </p>
                    <p className="font-mono text-xs break-all text-[var(--muted)]">
                      {msg.accountIdLabel}: {report.reporter.accountId}
                    </p>
                  </div>

                  <div className="space-y-0.5">
                    <p className="text-xs font-semibold text-[var(--muted)]">
                      {msg.reportedMemberLabel}
                    </p>
                    <p className="text-sm font-semibold text-[var(--text)]">
                      {report.reportedMember.displayName}
                    </p>
                    <p className="font-mono text-xs break-all text-[var(--muted)]">
                      {msg.accountIdLabel}: {report.reportedMember.accountId}
                    </p>
                  </div>
                </div>

                <div className="space-y-1">
                  <p className="text-xs font-semibold text-[var(--muted)]">
                    {msg.reasonLabel}
                  </p>
                  <p className="text-sm whitespace-pre-wrap text-[var(--text)]">
                    {report.reason}
                  </p>
                </div>
              </Panel>
            </li>
          ))}
        </ul>
      )}

      {nextCursor ? (
        <div className="flex justify-center">
          <Button
            type="button"
            variant="secondary"
            onClick={() => void fetchReports(nextCursor, true)}
            disabled={isLoadingMore}
          >
            {isLoadingMore ? msg.loadingMore : msg.loadMore}
          </Button>
        </div>
      ) : null}
    </div>
  );
}
