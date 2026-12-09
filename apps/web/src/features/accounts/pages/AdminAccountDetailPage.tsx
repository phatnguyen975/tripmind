import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { Link, useLocation, useParams } from "react-router";
import { ApiError, type HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, StatusChip, type StatusTone } from "@/shared/ui";
import { getManagedAccountDetail } from "../api/adminAccountsApi";
import {
  AccountStatusActionDialog,
  type AccountActionMode,
} from "../components/AccountStatusActionDialog";
import { adminAccountsMessages } from "../locales/adminAccountsMessages";
import {
  toManagedAccountSummary,
  type ManagedAccountDetail,
  type ManagedAccountStatus,
  type StatusDeliveryState,
} from "../model/adminAccountsSchema";
import { formatAdminTimestamp } from "../model/formatAdminTimestamp";

const STATUS_TONE: Record<ManagedAccountStatus, StatusTone> = {
  active: "success",
  pending_activation: "pending",
  suspended: "error",
};

const DELIVERY_TONE: Record<StatusDeliveryState, StatusTone> = {
  sent: "success",
  pending: "pending",
  failed: "error",
};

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
  const actionTriggerRef = useRef<HTMLButtonElement>(null);
  const queryClient = useQueryClient();
  const [actionMode, setActionMode] = useState<AccountActionMode | null>(null);
  const [banner, setBanner] = useState<{
    tone: "success" | "error";
    message: string;
  } | null>(null);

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
        <div className="mt-3 space-y-6">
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
            <div className="shrink-0">
              <button
                ref={actionTriggerRef}
                type="button"
                className={
                  detail.status === "suspended"
                    ? "inline-flex min-h-[44px] items-center justify-center rounded-lg bg-[var(--color-primary)] px-4 py-2 text-sm font-medium text-white hover:bg-[var(--color-primary-hover)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--color-primary)]"
                    : "inline-flex min-h-[44px] items-center justify-center rounded-lg border border-[var(--color-border)] bg-[var(--color-surface)] px-4 py-2 text-sm font-medium text-[var(--color-text)] hover:bg-[var(--color-surface-muted)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--color-primary)]"
                }
                onClick={() => {
                  setBanner(null);
                  setActionMode(
                    detail.status === "suspended" ? "reactivate" : "suspend",
                  );
                }}
              >
                {detail.status === "suspended"
                  ? detailCopy.reactivateAccount
                  : detailCopy.suspendAccount}
              </button>
            </div>
          </div>

          {banner && (
            <div
              role="alert"
              className={
                banner.tone === "success"
                  ? "rounded-[var(--radius-surface)] border border-[var(--color-success-border)] bg-[var(--color-success-surface)] p-4 text-sm text-[var(--color-success-text)]"
                  : "rounded-[var(--radius-surface)] border border-[var(--color-danger-border)] bg-[var(--color-danger-surface)] p-4 text-sm text-[var(--color-danger-text)]"
              }
            >
              {banner.message}
            </div>
          )}

          <div className="grid grid-cols-1 gap-6 md:grid-cols-2">
            <section
              aria-labelledby="metadata-heading"
              className="rounded-[var(--radius-surface)] border border-[var(--color-border)] bg-[var(--color-surface-elevated)] p-5 shadow-sm"
            >
              <h2
                id="metadata-heading"
                className="text-base font-semibold text-[var(--color-text)]"
              >
                {detailCopy.metadataTitle}
              </h2>
              <dl className="mt-4 space-y-3 text-sm">
                <div className="flex flex-wrap items-baseline justify-between gap-2 border-b border-[var(--color-border)] pb-2">
                  <dt className="font-medium text-[var(--color-text-muted)]">
                    {detailCopy.displayNameLabel}
                  </dt>
                  <dd className="break-words text-right text-[var(--color-text)]">
                    {detail.displayName}
                  </dd>
                </div>
                <div className="flex flex-wrap items-baseline justify-between gap-2 border-b border-[var(--color-border)] pb-2">
                  <dt className="font-medium text-[var(--color-text-muted)]">
                    {detailCopy.emailLabel}
                  </dt>
                  <dd className="break-all text-right text-[var(--color-text)]">
                    {detail.email}
                  </dd>
                </div>
                <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border)] pb-2">
                  <dt className="font-medium text-[var(--color-text-muted)]">
                    {detailCopy.roleLabel}
                  </dt>
                  <dd>
                    <StatusChip
                      tone="neutral"
                      label={copy.roles[detail.role]}
                    />
                  </dd>
                </div>
                <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border)] pb-2">
                  <dt className="font-medium text-[var(--color-text-muted)]">
                    {detailCopy.statusLabel}
                  </dt>
                  <dd>
                    <StatusChip
                      tone={STATUS_TONE[detail.status]}
                      label={copy.statuses[detail.status]}
                    />
                  </dd>
                </div>
                <div className="flex flex-wrap items-baseline justify-between gap-2 border-b border-[var(--color-border)] pb-2">
                  <dt className="font-medium text-[var(--color-text-muted)]">
                    {detailCopy.createdAtLabel}
                  </dt>
                  <dd className="text-right text-[var(--color-text)]">
                    {formatAdminTimestamp(detail.createdAt, locale)}
                  </dd>
                </div>
                <div className="flex flex-wrap items-baseline justify-between gap-2 border-b border-[var(--color-border)] pb-2">
                  <dt className="font-medium text-[var(--color-text-muted)]">
                    {detailCopy.activatedAtLabel}
                  </dt>
                  <dd className="text-right text-[var(--color-text)]">
                    {detail.activatedAt
                      ? formatAdminTimestamp(detail.activatedAt, locale)
                      : detailCopy.notActivated}
                  </dd>
                </div>
                <div className="flex flex-wrap items-baseline justify-between gap-2 border-b border-[var(--color-border)] pb-2">
                  <dt className="font-medium text-[var(--color-text-muted)]">
                    {detailCopy.signInMethodsLabel}
                  </dt>
                  <dd className="break-words text-right text-[var(--color-text)]">
                    {(() => {
                      const methods: string[] = [];
                      if (detail.signInMethods.hasLocalPassword) {
                        methods.push(detailCopy.localPassword);
                      }
                      for (const provider of detail.signInMethods
                        .linkedProviders) {
                        methods.push(provider);
                      }
                      return methods.length > 0
                        ? methods.join(", ")
                        : detailCopy.noSignInMethods;
                    })()}
                  </dd>
                </div>
                <div className="flex flex-wrap items-baseline justify-between gap-2">
                  <dt className="font-medium text-[var(--color-text-muted)]">
                    {detailCopy.activeSessionsLabel}
                  </dt>
                  <dd className="text-right font-medium text-[var(--color-text)]">
                    {detail.activeSessionCount}
                  </dd>
                </div>
              </dl>

              {detail.role === "business" &&
                detail.status === "pending_activation" && (
                  <div className="mt-5">
                    <Link
                      to="/admin/business-invitations"
                      className="inline-flex min-h-[44px] w-full items-center justify-center rounded-lg bg-[var(--color-primary)] px-4 py-2 text-sm font-medium text-white hover:bg-[var(--color-primary-hover)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--color-primary)]"
                    >
                      {detailCopy.openBusinessInvitations}
                    </Link>
                  </div>
                )}
            </section>

            <section
              aria-labelledby="history-heading"
              className="rounded-[var(--radius-surface)] border border-[var(--color-border)] bg-[var(--color-surface-elevated)] p-5 shadow-sm"
            >
              <h2
                id="history-heading"
                className="text-base font-semibold text-[var(--color-text)]"
              >
                {detailCopy.historyTitle}
              </h2>
              {detail.statusHistory.length === 0 ? (
                <p className="mt-4 text-sm text-[var(--color-text-muted)]">
                  {detailCopy.historyEmpty}
                </p>
              ) : (
                <ol className="mt-4 space-y-3">
                  {detail.statusHistory.map((entry) => (
                    <li
                      key={entry.id}
                      className="rounded-[var(--radius-control)] border border-[var(--color-border)] bg-[var(--color-surface)] p-3.5 text-sm"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className="font-semibold text-[var(--color-text)]">
                          {detailCopy.actionLabels[entry.action]}
                        </span>
                        <StatusChip
                          tone={DELIVERY_TONE[entry.deliveryState]}
                          label={detailCopy.deliveryStates[entry.deliveryState]}
                        />
                      </div>
                      <p className="mt-1.5 break-words text-[var(--color-text)]">
                        {entry.reason && entry.reason.trim().length > 0
                          ? entry.reason
                          : detailCopy.noReason}
                      </p>
                      <div className="mt-2 flex flex-wrap items-center justify-between gap-x-4 gap-y-1 text-xs text-[var(--color-text-muted)]">
                        <span className="break-words">
                          {detailCopy.actedByLabel}: {entry.actedBy.displayName}{" "}
                          ({entry.actedBy.email})
                        </span>
                        <span>
                          {formatAdminTimestamp(entry.actedAt, locale)}
                        </span>
                      </div>
                      {entry.deliveryState === "failed" &&
                        entry.deliveryErrorCode && (
                          <p className="mt-2 break-all text-xs font-medium text-[var(--color-danger-text)]">
                            {detailCopy.deliveryErrorCodeLabel}:{" "}
                            {entry.deliveryErrorCode}
                          </p>
                        )}
                    </li>
                  ))}
                </ol>
              )}
            </section>
          </div>

          <AccountStatusActionDialog
            httpClient={httpClient}
            target={actionMode ? toManagedAccountSummary(detail) : null}
            mode={actionMode}
            triggerRef={actionTriggerRef}
            onClose={() => setActionMode(null)}
            onSuccess={(updated, mode) => {
              queryClient.setQueryData(
                ["admin", "account", accountId],
                updated,
              );
              const latest = updated.statusHistory[0];
              const deliveryFailed = latest?.deliveryState === "failed";
              const baseMessage =
                mode === "suspend"
                  ? copy.feedback.suspendSuccess(updated.displayName)
                  : copy.feedback.reactivateSuccess(updated.displayName);
              const suffix =
                deliveryFailed && latest.deliveryErrorCode
                  ? copy.feedback.deliveryFailedSuffix(latest.deliveryErrorCode)
                  : "";
              setBanner({
                tone: deliveryFailed ? "error" : "success",
                message: `${baseMessage}${suffix}`,
              });
              setActionMode(null);
            }}
            onConflict={(refreshed, kind) => {
              if (refreshed) {
                queryClient.setQueryData(
                  ["admin", "account", accountId],
                  refreshed,
                );
              } else {
                void detailQuery.refetch();
              }
              setBanner({
                tone: "error",
                message:
                  kind === "already_suspended"
                    ? copy.feedback.conflictAlreadySuspended
                    : copy.feedback.conflictNotSuspended,
              });
              setActionMode(null);
            }}
          />
        </div>
      )}
    </div>
  );
}
