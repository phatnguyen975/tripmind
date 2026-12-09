import { useQuery } from "@tanstack/react-query";
import { ArrowLeft } from "lucide-react";
import { useEffect, useRef } from "react";
import { Link, useLocation, useParams } from "react-router";
import { ApiError, type HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import { getManagedAccountDetail } from "../api/adminAccountsApi";
import { adminAccountsMessages } from "../locales/adminAccountsMessages";
import type { ManagedAccountDetail } from "../model/adminAccountsSchema";

export interface AdminAccountDetailPageProps {
  httpClient: HttpClient;
  sessionStatus: "restoring" | "authenticated" | "unauthenticated";
  account: {
    id: string;
    role: string;
    displayName: string;
    avatarUrl: string | null;
  } | null;
}

export function AdminAccountDetailPage({
  httpClient,
  sessionStatus,
  account,
}: AdminAccountDetailPageProps) {
  const { accountId = "" } = useParams<{ accountId: string }>();
  const location = useLocation();
  const { locale } = useLocale();
  const copy = adminAccountsMessages[locale];
  const detailCopy = copy.detail;
  const headingRef = useRef<HTMLHeadingElement>(null);

  const isAdmin =
    sessionStatus === "authenticated" && account?.role === "admin";

  const backSearch =
    typeof (location.state as { fromSearch?: unknown } | null)?.fromSearch ===
    "string"
      ? (location.state as { fromSearch: string }).fromSearch
      : "";
  const backToListHref = `/admin/accounts${backSearch}`;

  const detailQuery = useQuery<ManagedAccountDetail, Error>({
    queryKey: ["admin", "account", accountId],
    queryFn: ({ signal }) =>
      getManagedAccountDetail(httpClient, accountId, signal),
    enabled: isAdmin && Boolean(accountId),
    retry: false,
  });

  const detail = detailQuery.data ?? null;
  const notFound =
    detailQuery.error instanceof ApiError && detailQuery.error.status === 404;
  const loadError =
    detailQuery.error && !notFound ? detailCopy.loadError : null;
  const loading = detailQuery.isLoading;

  useEffect(() => {
    if (detail) {
      document.title = detailCopy.documentTitle(detail.displayName);
      headingRef.current?.focus();
    } else if (notFound) {
      document.title = `${detailCopy.notFoundTitle} · ${copy.documentTitle}`;
      headingRef.current?.focus();
    } else {
      document.title = copy.documentTitle;
    }
  }, [copy.documentTitle, detail, detailCopy, notFound]);

  if (sessionStatus === "restoring") {
    return (
      <div className="mx-auto max-w-5xl px-4 py-10 sm:px-6">
        <p className="text-sm text-[var(--color-text-muted)]">
          {detailCopy.loading}
        </p>
      </div>
    );
  }

  if (sessionStatus === "unauthenticated" || !account) {
    return (
      <div className="mx-auto max-w-lg px-4 py-12 sm:px-6">
        <div className="rounded-[var(--radius-surface)] border border-[var(--color-border)] bg-[var(--color-surface-elevated)] p-6 shadow-sm">
          <h1
            id="page-heading"
            tabIndex={-1}
            className="text-xl font-semibold text-[var(--color-text)] focus:outline-none"
          >
            {copy.unauthenticatedTitle}
          </h1>
          <p className="mt-2 text-sm text-[var(--color-text-muted)]">
            {copy.unauthenticatedBody}
          </p>
          <div className="mt-5">
            <Link
              to="/signin"
              className="inline-flex min-h-[44px] items-center justify-center rounded-lg bg-[var(--color-primary)] px-4 py-2 text-sm font-medium text-white hover:bg-[var(--color-primary-hover)]"
            >
              {copy.signInLink}
            </Link>
          </div>
        </div>
      </div>
    );
  }

  if (account.role !== "admin") {
    return (
      <div className="mx-auto max-w-lg px-4 py-12 sm:px-6">
        <div className="rounded-[var(--radius-surface)] border border-[var(--color-border)] bg-[var(--color-surface-elevated)] p-6 shadow-sm">
          <h1
            id="page-heading"
            tabIndex={-1}
            className="text-xl font-semibold text-[var(--color-text)] focus:outline-none"
          >
            {copy.forbiddenTitle}
          </h1>
          <p className="mt-2 text-sm text-[var(--color-text-muted)]">
            {copy.forbiddenBody}
          </p>
          <div className="mt-5">
            <Link
              to="/account"
              className="inline-flex min-h-[44px] items-center justify-center rounded-lg border border-[var(--color-border)] bg-[var(--color-surface)] px-4 py-2 text-sm font-medium text-[var(--color-text)] hover:bg-[var(--color-surface-muted)]"
            >
              {copy.backHomeLink}
            </Link>
          </div>
        </div>
      </div>
    );
  }

  if (notFound) {
    return (
      <div className="mx-auto max-w-lg px-4 py-12 sm:px-6">
        <div className="rounded-[var(--radius-surface)] border border-[var(--color-border)] bg-[var(--color-surface-elevated)] p-6 shadow-sm">
          <h1
            id="page-heading"
            ref={headingRef}
            tabIndex={-1}
            className="text-xl font-semibold text-[var(--color-text)] focus:outline-none"
          >
            {detailCopy.notFoundTitle}
          </h1>
          <p className="mt-2 text-sm text-[var(--color-text-muted)]">
            {detailCopy.notFoundBody}
          </p>
          <div className="mt-5">
            <Link
              to={backToListHref}
              className="inline-flex min-h-[44px] items-center justify-center rounded-lg bg-[var(--color-primary)] px-4 py-2 text-sm font-medium text-white hover:bg-[var(--color-primary-hover)]"
            >
              {detailCopy.backToList}
            </Link>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-5xl px-4 py-6 sm:px-6">
      <div>
        <Link
          to={backToListHref}
          className="inline-flex min-h-[44px] items-center gap-1.5 text-sm font-medium text-[var(--color-text-muted)] hover:text-[var(--color-text)] hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--color-primary)]"
        >
          <ArrowLeft className="h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{detailCopy.backToList}</span>
        </Link>
      </div>

      {loading && !detail && (
        <p className="mt-4 text-sm text-[var(--color-text-muted)]">
          {detailCopy.loading}
        </p>
      )}

      {loadError && !detail && (
        <div
          role="alert"
          className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-[var(--radius-surface)] border border-[var(--color-danger-border)] bg-[var(--color-danger-surface)] p-4 text-sm text-[var(--color-danger-text)]"
        >
          <span>{loadError}</span>
          <Button
            type="button"
            variant="secondary"
            onClick={() => void detailQuery.refetch()}
          >
            {copy.retry}
          </Button>
        </div>
      )}

      {detail && (
        <div className="mt-3">
          <div className="flex flex-wrap items-start justify-between gap-4">
            <div className="min-w-0">
              <h1
                id="page-heading"
                ref={headingRef}
                tabIndex={-1}
                className="break-words text-2xl font-bold tracking-tight text-[var(--color-text)] focus:outline-none"
              >
                {detail.displayName}
              </h1>
              <p className="mt-1 break-all text-sm text-[var(--color-text-muted)]">
                {detail.email}
              </p>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
