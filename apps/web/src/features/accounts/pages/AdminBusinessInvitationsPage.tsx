import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Link } from "react-router";
import type { HttpClient, SessionAccount } from "@/shared/api";
import { formatDateTime, useLocale } from "@/shared/i18n";
import {
  Button,
  FeedbackBanner,
  LiveAnnouncer,
  Panel,
  Select,
  Spinner,
  StatusChip,
  useMediaQuery,
  type StatusTone,
} from "@/shared/ui";
import {
  listBusinessInvitations,
  useReissueBusinessInvitationMutation,
} from "../api/businessInvitationsApi";
import { InviteBusinessDialog } from "../components/InviteBusinessDialog";
import { RevokeInvitationDialog } from "../components/RevokeInvitationDialog";
import { businessInvitationMessages } from "../locales/businessInvitationsMessages";
import {
  describeBusinessInvitationProblem,
  type BusinessAccountStatus,
  type BusinessInvitationSummary,
  type BusinessInvitationsFilter,
  type InvitationDeliveryState,
  type InvitationLifecycleStatus,
} from "../model/businessInvitationsSchema";

export interface AdminBusinessInvitationsPageProps {
  httpClient: HttpClient;
  sessionStatus: "restoring" | "authenticated" | "unauthenticated";
  account: SessionAccount | null;
}

const DEFAULT_FILTERS: BusinessInvitationsFilter = {
  accountStatus: "all",
  invitationStatus: "all",
  deliveryState: "all",
};

function hasActiveFilters(filters: BusinessInvitationsFilter): boolean {
  return (
    filters.accountStatus !== "all" ||
    filters.invitationStatus !== "all" ||
    filters.deliveryState !== "all"
  );
}

function accountStatusTone(status: BusinessAccountStatus): StatusTone {
  if (status === "active") return "success";
  if (status === "suspended") return "error";
  return "pending";
}

function invitationStatusTone(status: InvitationLifecycleStatus): StatusTone {
  if (status === "consumed") return "success";
  if (status === "open") return "neutral";
  if (status === "expired") return "pending";
  return "error";
}

function deliveryStateTone(state: InvitationDeliveryState): StatusTone {
  if (state === "sent") return "success";
  if (state === "failed") return "error";
  return "neutral";
}

export function AdminBusinessInvitationsPage({
  httpClient,
  sessionStatus,
  account,
}: AdminBusinessInvitationsPageProps) {
  const { locale } = useLocale();
  const copy = businessInvitationMessages[locale];
  const headingRef = useRef<HTMLHeadingElement>(null);
  const isDesktop = useMediaQuery("(min-width: 768px)");

  const [filters, setFilters] =
    useState<BusinessInvitationsFilter>(DEFAULT_FILTERS);
  const [items, setItems] = useState<BusinessInvitationSummary[]>([]);
  const [nextCursor, setNextCursor] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [hasLoaded, setHasLoaded] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [loadError, setLoadError] = useState(false);
  const [banner, setBanner] = useState<{
    tone: "success" | "error" | "info";
    message: string;
  } | null>(null);
  const [announcement, setAnnouncement] = useState<{
    id: number;
    message: string;
  } | null>(null);
  const [inviteOpen, setInviteOpen] = useState(false);
  const [revokeTarget, setRevokeTarget] =
    useState<BusinessInvitationSummary | null>(null);
  const [reissuingId, setReissuingId] = useState<string | null>(null);

  const reissueMutation = useReissueBusinessInvitationMutation(httpClient);

  const isAdmin =
    sessionStatus === "authenticated" && account?.role === "admin";

  useEffect(() => {
    document.title = copy.documentTitle;
    headingRef.current?.focus();
  }, [copy.documentTitle, sessionStatus, account?.role]);

  const fetchPage = useCallback(
    async (
      activeFilters: BusinessInvitationsFilter,
      cursor: string | null,
      append: boolean,
      signal?: AbortSignal,
    ) => {
      if (append) {
        setLoadingMore(true);
      } else {
        setLoading(true);
        setLoadError(false);
      }
      try {
        const res = await listBusinessInvitations(
          httpClient,
          {
            ...activeFilters,
            limit: 20,
            cursor: cursor ?? undefined,
          },
          signal,
        );
        if (signal?.aborted) return;
        setItems((prev) => (append ? [...prev, ...res.items] : res.items));
        setNextCursor(res.nextCursor);
      } catch (error) {
        if (signal?.aborted) return;
        const problem = describeBusinessInvitationProblem(error);
        if (problem.kind === "invalidQuery") {
          setBanner({ tone: "info", message: copy.queryResetNotice });
          setNextCursor(null);
          setFilters({ ...activeFilters });
          return;
        }
        setLoadError(true);
      } finally {
        if (!signal?.aborted) {
          setLoading(false);
          setLoadingMore(false);
          setHasLoaded(true);
        }
      }
    },
    [copy.queryResetNotice, httpClient],
  );

  useEffect(() => {
    if (!isAdmin) return;
    const controller = new AbortController();
    queueMicrotask(() => {
      if (!controller.signal.aborted) {
        void fetchPage(filters, null, false, controller.signal);
      }
    });
    return () => controller.abort();
  }, [fetchPage, filters, isAdmin]);

  const accountStatusOptions = useMemo(
    () =>
      [
        { value: "all", label: copy.allOption },
        {
          value: "pending_activation",
          label: copy.accountStatuses.pending_activation,
        },
        { value: "active", label: copy.accountStatuses.active },
        { value: "suspended", label: copy.accountStatuses.suspended },
      ] as const,
    [copy],
  );

  const invitationStatusOptions = useMemo(
    () =>
      [
        { value: "all", label: copy.allOption },
        { value: "open", label: copy.invitationStatuses.open },
        { value: "expired", label: copy.invitationStatuses.expired },
        { value: "revoked", label: copy.invitationStatuses.revoked },
        { value: "consumed", label: copy.invitationStatuses.consumed },
      ] as const,
    [copy],
  );

  const deliveryStateOptions = useMemo(
    () =>
      [
        { value: "all", label: copy.allOption },
        { value: "pending", label: copy.deliveryStates.pending },
        { value: "sent", label: copy.deliveryStates.sent },
        { value: "failed", label: copy.deliveryStates.failed },
      ] as const,
    [copy],
  );

  if (sessionStatus === "restoring") {
    return (
      <div className="grid min-h-[40dvh] place-items-center">
        <Spinner label={copy.loadingList} />
      </div>
    );
  }

  if (sessionStatus === "unauthenticated" || !account) {
    return (
      <section className="mx-auto my-8 max-w-lg px-4">
        <Panel className="space-y-4 p-6 text-center">
          <h1
            id="page-heading"
            ref={headingRef}
            tabIndex={-1}
            className="text-xl font-bold text-[var(--text)] outline-none"
          >
            {copy.unauthenticatedTitle}
          </h1>
          <p className="text-sm text-[var(--muted)]">
            {copy.unauthenticatedBody}
          </p>
          <div>
            <Link
              to="/signin"
              className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] bg-[var(--route)] px-4 py-2 text-sm font-semibold text-white no-underline hover:opacity-90"
            >
              {copy.signInAction}
            </Link>
          </div>
        </Panel>
      </section>
    );
  }

  if (account.role !== "admin") {
    return (
      <section className="mx-auto my-8 max-w-lg px-4">
        <Panel className="space-y-4 p-6 text-center">
          <h1
            id="page-heading"
            ref={headingRef}
            tabIndex={-1}
            className="text-xl font-bold text-[var(--text)] outline-none"
          >
            {copy.forbiddenTitle}
          </h1>
          <p className="text-sm text-[var(--muted)]">{copy.forbiddenBody}</p>
          <div>
            <Link
              to="/account"
              className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] bg-[var(--route)] px-4 py-2 text-sm font-semibold text-white no-underline hover:opacity-90"
            >
              {copy.goToAccountAction}
            </Link>
          </div>
        </Panel>
      </section>
    );
  }

  const filtered = hasActiveFilters(filters);

  const renderDeliveryError = (code: string | null) => {
    if (!code) return null;
    return (
      <p className="mt-1 text-xs text-[var(--danger)]">
        {copy.deliveryErrors[code] ?? code}
      </p>
    );
  };

  const announce = (message: string) => {
    setAnnouncement((prev) => ({ id: (prev?.id ?? 0) + 1, message }));
  };

  const handleCreated = (created: BusinessInvitationSummary) => {
    setItems((prev) => [created, ...prev]);
    if (created.latestInvitation.deliveryState === "failed") {
      const reason =
        copy.deliveryErrors[
          created.latestInvitation.deliveryErrorCode ?? "delivery_failed"
        ] ??
        created.latestInvitation.deliveryErrorCode ??
        copy.deliveryErrors.delivery_failed;
      const msg = copy.inviteCreatedFailed(created.displayName, reason);
      setBanner({ tone: "error", message: msg });
      announce(msg);
    } else {
      const msg = copy.inviteCreatedSent(created.displayName, created.email);
      setBanner({ tone: "success", message: msg });
      announce(msg);
    }
  };

  const handleRevoked = (updated: BusinessInvitationSummary) => {
    setItems((prev) =>
      prev.map((row) => (row.accountId === updated.accountId ? updated : row)),
    );
    const msg = copy.revokeSuccess(updated.displayName);
    setBanner({ tone: "success", message: msg });
    announce(msg);
  };

  const handleReissue = async (item: BusinessInvitationSummary) => {
    setReissuingId(item.accountId);
    try {
      const updated = await reissueMutation.mutateAsync(item.accountId);
      setItems((prev) =>
        prev.map((row) =>
          row.accountId === updated.accountId ? updated : row,
        ),
      );
      if (updated.latestInvitation.deliveryState === "failed") {
        const reason =
          copy.deliveryErrors[
            updated.latestInvitation.deliveryErrorCode ?? "delivery_failed"
          ] ??
          updated.latestInvitation.deliveryErrorCode ??
          copy.deliveryErrors.delivery_failed;
        const msg = copy.reissueFailed(updated.displayName, reason);
        setBanner({ tone: "error", message: msg });
        announce(msg);
      } else {
        const msg = copy.reissueSent(updated.displayName);
        setBanner({ tone: "success", message: msg });
        announce(msg);
      }
    } catch (error) {
      const problem = describeBusinessInvitationProblem(error);
      if (problem.kind === "rateLimited") {
        const formatted = problem.retryAvailableAt
          ? formatDateTime(problem.retryAvailableAt, locale)
          : undefined;
        const msg = copy.reissueRateLimited(formatted);
        setBanner({ tone: "error", message: msg });
        announce(msg);
      } else if (problem.kind === "accountNotPending") {
        setBanner({ tone: "error", message: copy.reissueNotPending });
        announce(copy.reissueNotPending);
      } else {
        setBanner({ tone: "error", message: copy.genericSubmitError });
        announce(copy.genericSubmitError);
      }
    } finally {
      setReissuingId(null);
    }
  };

  return (
    <section className="mx-auto w-full max-w-[94rem] space-y-4 px-[var(--gutter)] py-6">
      <LiveAnnouncer announcement={announcement} />

      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1
            id="page-heading"
            ref={headingRef}
            tabIndex={-1}
            className="text-2xl font-bold text-[var(--text)] outline-none"
          >
            {copy.pageTitle}
          </h1>
          <p className="mt-1 text-sm text-[var(--muted)]">
            {copy.pageSubtitle}
          </p>
        </div>
        <Button
          id="invite-business-trigger"
          type="button"
          variant="primary"
          onClick={() => setInviteOpen(true)}
        >
          {copy.inviteButton}
        </Button>
      </div>

      {banner ? (
        <FeedbackBanner tone={banner.tone} message={banner.message} />
      ) : null}

      <div
        role="search"
        aria-label={copy.filtersLabel}
        className="sticky top-0 z-10 rounded-[var(--radius-surface)] border border-[var(--line)]/60 bg-[var(--surface)]/95 p-4 backdrop-blur-sm sm:p-5"
      >
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4 lg:items-end">
          <div className="w-full space-y-1.5">
            <label
              id="filter-account-status-label"
              htmlFor="filter-account-status"
              className="block text-xs font-semibold text-[var(--muted)]"
            >
              {copy.accountStatusLabel}
            </label>
            <Select
              id="filter-account-status"
              labelledBy="filter-account-status-label"
              variant="field"
              value={filters.accountStatus}
              options={accountStatusOptions}
              onValueChange={(accountStatus) =>
                setFilters((prev) => ({ ...prev, accountStatus }))
              }
            />
          </div>

          <div className="w-full space-y-1.5">
            <label
              id="filter-invitation-status-label"
              htmlFor="filter-invitation-status"
              className="block text-xs font-semibold text-[var(--muted)]"
            >
              {copy.invitationStatusLabel}
            </label>
            <Select
              id="filter-invitation-status"
              labelledBy="filter-invitation-status-label"
              variant="field"
              value={filters.invitationStatus}
              options={invitationStatusOptions}
              onValueChange={(invitationStatus) =>
                setFilters((prev) => ({ ...prev, invitationStatus }))
              }
            />
          </div>

          <div className="w-full space-y-1.5">
            <label
              id="filter-delivery-state-label"
              htmlFor="filter-delivery-state"
              className="block text-xs font-semibold text-[var(--muted)]"
            >
              {copy.deliveryStateLabel}
            </label>
            <Select
              id="filter-delivery-state"
              labelledBy="filter-delivery-state-label"
              variant="field"
              value={filters.deliveryState}
              options={deliveryStateOptions}
              onValueChange={(deliveryState) =>
                setFilters((prev) => ({ ...prev, deliveryState }))
              }
            />
          </div>

          <div className="flex w-full items-end">
            <Button
              type="button"
              variant="secondary"
              className="w-full"
              disabled={!filtered}
              onClick={() => setFilters(DEFAULT_FILTERS)}
            >
              {copy.clearFilters}
            </Button>
          </div>
        </div>
      </div>

      {loading || !hasLoaded ? (
        <div className="grid min-h-[24dvh] place-items-center">
          <Spinner label={copy.loadingList} />
        </div>
      ) : loadError ? (
        <Panel className="space-y-3 p-6 text-center">
          <h2 className="text-lg font-semibold text-[var(--text)]">
            {copy.loadErrorTitle}
          </h2>
          <p className="text-sm text-[var(--muted)]">{copy.loadErrorBody}</p>
          <div>
            <Button
              type="button"
              variant="primary"
              onClick={() => void fetchPage(filters, null, false)}
            >
              {copy.retry}
            </Button>
          </div>
        </Panel>
      ) : items.length === 0 ? (
        <Panel className="space-y-3 p-6 text-center">
          <h2 className="text-lg font-semibold text-[var(--text)]">
            {filtered ? copy.emptyFilteredTitle : copy.emptyFirstUseTitle}
          </h2>
          <p className="text-sm text-[var(--muted)]">
            {filtered ? copy.emptyFilteredBody : copy.emptyFirstUseBody}
          </p>
          {filtered ? (
            <div>
              <Button
                type="button"
                variant="secondary"
                onClick={() => setFilters(DEFAULT_FILTERS)}
              >
                {copy.clearFilters}
              </Button>
            </div>
          ) : null}
        </Panel>
      ) : (
        <>
          {isDesktop ? (
            <div
              role="region"
              aria-label={copy.tableRegionLabel}
              tabIndex={0}
              className="overflow-x-auto rounded-[var(--radius-surface)] border border-[var(--line)]/60 bg-[var(--surface)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--route)]"
            >
              <table className="w-full min-w-[46rem] border-collapse text-left text-sm">
                <thead>
                  <tr className="border-b border-[var(--line)]/60 text-sm font-semibold text-[var(--muted)]">
                    <th className="px-4 py-3 text-left">
                      {copy.columns.business}
                    </th>
                    <th className="px-4 py-3 text-left">
                      {copy.columns.accountStatus}
                    </th>
                    <th className="px-4 py-3 text-left">
                      {copy.columns.invitationStatus}
                    </th>
                    <th className="px-4 py-3 text-left">
                      {copy.columns.deliveryState}
                    </th>
                    <th className="px-4 py-3 text-left">
                      {copy.columns.expiresAt}
                    </th>
                    <th className="px-4 py-3 text-left">
                      {copy.columns.actions}
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--line)]/40">
                  {items.map((item) => (
                    <tr key={item.accountId}>
                      <td className="px-4 py-3 align-middle">
                        <div className="font-semibold text-[var(--text)]">
                          {item.displayName}
                        </div>
                        <div className="text-xs text-[var(--muted)]">
                          {item.email}
                        </div>
                      </td>
                      <td className="px-4 py-3 align-middle">
                        <StatusChip
                          tone={accountStatusTone(item.accountStatus)}
                          label={copy.accountStatuses[item.accountStatus]}
                        />
                      </td>
                      <td className="px-4 py-3 align-middle">
                        <StatusChip
                          tone={invitationStatusTone(
                            item.latestInvitation.status,
                          )}
                          label={
                            copy.invitationStatuses[
                              item.latestInvitation.status
                            ]
                          }
                        />
                      </td>
                      <td className="px-4 py-3 align-middle">
                        <StatusChip
                          tone={deliveryStateTone(
                            item.latestInvitation.deliveryState,
                          )}
                          label={
                            copy.deliveryStates[
                              item.latestInvitation.deliveryState
                            ]
                          }
                        />
                        {renderDeliveryError(
                          item.latestInvitation.deliveryErrorCode,
                        )}
                      </td>
                      <td className="px-4 py-3 align-middle text-xs text-[var(--muted)]">
                        {formatDateTime(
                          item.latestInvitation.expiresAt,
                          locale,
                        )}
                      </td>
                      <td className="px-4 py-3 text-left align-middle">
                        <div className="inline-flex items-center justify-start gap-2">
                          <Button
                            type="button"
                            variant="secondary"
                            disabled={
                              item.accountStatus !== "pending_activation" ||
                              reissuingId === item.accountId
                            }
                            onClick={() => void handleReissue(item)}
                          >
                            {reissuingId === item.accountId
                              ? copy.reissuing
                              : copy.reissueButton}
                          </Button>
                          <Button
                            type="button"
                            variant="destructive"
                            disabled={item.latestInvitation.status !== "open"}
                            onClick={() => setRevokeTarget(item)}
                          >
                            {copy.revokeButton}
                          </Button>
                        </div>
                        {item.reissueAvailableAt &&
                        item.accountStatus === "pending_activation" ? (
                          <p className="mt-1 text-xs text-[var(--muted)]">
                            {copy.cooldownHint(
                              formatDateTime(item.reissueAvailableAt, locale),
                            )}
                          </p>
                        ) : null}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <div className="space-y-3">
              {items.map((item) => (
                <Panel key={item.accountId} className="space-y-3 p-4">
                  <div>
                    <div className="font-semibold text-[var(--text)]">
                      {item.displayName}
                    </div>
                    <div className="text-xs text-[var(--muted)]">
                      {item.email}
                    </div>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    <StatusChip
                      tone={accountStatusTone(item.accountStatus)}
                      label={copy.accountStatuses[item.accountStatus]}
                    />
                    <StatusChip
                      tone={invitationStatusTone(item.latestInvitation.status)}
                      label={
                        copy.invitationStatuses[item.latestInvitation.status]
                      }
                    />
                    <StatusChip
                      tone={deliveryStateTone(
                        item.latestInvitation.deliveryState,
                      )}
                      label={
                        copy.deliveryStates[item.latestInvitation.deliveryState]
                      }
                    />
                  </div>
                  {renderDeliveryError(item.latestInvitation.deliveryErrorCode)}
                  <div className="text-xs text-[var(--muted)]">
                    {copy.columns.expiresAt}:{" "}
                    {formatDateTime(item.latestInvitation.expiresAt, locale)}
                  </div>
                  <div className="flex flex-wrap gap-2">
                    <Button
                      type="button"
                      variant="secondary"
                      disabled={
                        item.accountStatus !== "pending_activation" ||
                        reissuingId === item.accountId
                      }
                      onClick={() => void handleReissue(item)}
                    >
                      {reissuingId === item.accountId
                        ? copy.reissuing
                        : copy.reissueButton}
                    </Button>
                    <Button
                      type="button"
                      variant="destructive"
                      disabled={item.latestInvitation.status !== "open"}
                      onClick={() => setRevokeTarget(item)}
                    >
                      {copy.revokeButton}
                    </Button>
                  </div>
                </Panel>
              ))}
            </div>
          )}

          {nextCursor ? (
            <div className="flex justify-center pt-2">
              <Button
                type="button"
                variant="secondary"
                disabled={loadingMore}
                onClick={() => void fetchPage(filters, nextCursor, true)}
              >
                {loadingMore ? copy.loadingMore : copy.showMore}
              </Button>
            </div>
          ) : null}
        </>
      )}

      <InviteBusinessDialog
        httpClient={httpClient}
        open={inviteOpen}
        onOpenChange={(open) => {
          setInviteOpen(open);
          if (!open) {
            requestAnimationFrame(() =>
              document.getElementById("invite-business-trigger")?.focus(),
            );
          }
        }}
        onCreated={handleCreated}
      />

      <RevokeInvitationDialog
        httpClient={httpClient}
        target={revokeTarget}
        onOpenChange={(open) => {
          if (!open) setRevokeTarget(null);
        }}
        onRevoked={handleRevoked}
      />
    </section>
  );
}
