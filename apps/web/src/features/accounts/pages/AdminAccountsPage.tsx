import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router";
import type { HttpClient, SessionAccount } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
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
import { listManagedAccounts } from "../api/adminAccountsApi";
import {
  AccountStatusActionDialog,
  type AccountActionMode,
} from "../components/AccountStatusActionDialog";
import { adminAccountsMessages } from "../locales/adminAccountsMessages";
import {
  describeAdminAccountProblem,
  type AdminAccountsFilter,
  type ManagedAccountRole,
  type ManagedAccountStatus,
  type ManagedAccountSummary,
} from "../model/adminAccountsSchema";
import { formatAdminTimestamp } from "../model/formatAdminTimestamp";

export interface AdminAccountsPageProps {
  httpClient: HttpClient;
  sessionStatus: "restoring" | "authenticated" | "unauthenticated";
  account: SessionAccount | null;
}

function parseRoleParam(value: string | null): ManagedAccountRole | "all" {
  if (value === "member" || value === "business") return value;
  return "all";
}

function parseStatusParam(value: string | null): ManagedAccountStatus | "all" {
  if (
    value === "pending_activation" ||
    value === "active" ||
    value === "suspended"
  ) {
    return value;
  }
  return "all";
}

function hasActiveFilters(filters: AdminAccountsFilter): boolean {
  return (
    filters.q.trim().length > 0 ||
    filters.role !== "all" ||
    filters.status !== "all"
  );
}

function accountStatusTone(status: ManagedAccountStatus): StatusTone {
  if (status === "active") return "success";
  if (status === "suspended") return "error";
  return "pending";
}

function RoleChip({ label }: { label: string }) {
  return (
    <span className="inline-block rounded-[var(--radius-pill)] border border-cyan-600/30 bg-cyan-500/10 px-2.5 py-0.5 text-sm font-bold text-cyan-800 dark:border-cyan-400/30 dark:bg-cyan-400/15 dark:text-cyan-200">
      {label}
    </span>
  );
}

export function AdminAccountsPage({
  httpClient,
  sessionStatus,
  account,
}: AdminAccountsPageProps) {
  const { locale, t } = useLocale();
  const copy = adminAccountsMessages[locale];
  const headingRef = useRef<HTMLHeadingElement>(null);
  const isDesktop = useMediaQuery("(min-width: 768px)");
  const [searchParams, setSearchParams] = useSearchParams();

  const filters: AdminAccountsFilter = useMemo(
    () => ({
      q: searchParams.get("q") ?? "",
      role: parseRoleParam(searchParams.get("role")),
      status: parseStatusParam(searchParams.get("status")),
    }),
    [searchParams],
  );

  const [items, setItems] = useState<ManagedAccountSummary[]>([]);
  const [nextCursor, setNextCursor] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [hasLoaded, setHasLoaded] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [banner, setBanner] = useState<{
    tone: "success" | "error" | "info";
    message: string;
  } | null>(null);
  const [actionTarget, setActionTarget] =
    useState<ManagedAccountSummary | null>(null);
  const [actionMode, setActionMode] = useState<AccountActionMode | null>(null);
  const actionTriggerRef = useRef<HTMLButtonElement | null>(null);

  const isAdmin =
    sessionStatus === "authenticated" && account?.role === "admin";

  useEffect(() => {
    document.title = copy.documentTitle;
    headingRef.current?.focus();
  }, [copy.documentTitle, sessionStatus, account?.role]);

  const updateFilters = useCallback(
    (next: AdminAccountsFilter) => {
      const params = new URLSearchParams();
      if (next.q.length > 0) {
        params.set("q", next.q);
      }
      if (next.role !== "all") {
        params.set("role", next.role);
      }
      if (next.status !== "all") {
        params.set("status", next.status);
      }
      setSearchParams(params, { replace: true });
    },
    [setSearchParams],
  );

  const handleClearFilters = useCallback(() => {
    updateFilters({ q: "", role: "all", status: "all" });
  }, [updateFilters]);

  const fetchPage = useCallback(
    async (
      activeFilters: AdminAccountsFilter,
      cursor: string | null,
      append: boolean,
      signal?: AbortSignal,
    ) => {
      if (append) {
        setLoadingMore(true);
      } else {
        setLoading(true);
        setLoadError(null);
      }

      try {
        const res = await listManagedAccounts(
          httpClient,
          { ...activeFilters, limit: 20, cursor },
          signal,
        );
        setItems((prev) => (append ? [...prev, ...res.items] : res.items));
        setNextCursor(res.nextCursor);
        setHasLoaded(true);
      } catch (error) {
        if (error instanceof DOMException && error.name === "AbortError") {
          return;
        }
        const described = describeAdminAccountProblem(error);
        if (described.kind === "invalid_query") {
          setLoadError(copy.invalidQueryError);
        } else {
          setLoadError(copy.loadErrorBody);
        }
        setHasLoaded(true);
      } finally {
        setLoading(false);
        setLoadingMore(false);
      }
    },
    [httpClient, copy.invalidQueryError, copy.loadErrorBody],
  );

  useEffect(() => {
    if (!isAdmin) return;
    const controller = new AbortController();
    void Promise.resolve().then(() => {
      if (!controller.signal.aborted) {
        return fetchPage(filters, null, false, controller.signal);
      }
    });
    return () => controller.abort();
  }, [isAdmin, filters, fetchPage]);

  const roleOptions = useMemo(
    () =>
      [
        { value: "all", label: copy.allOption },
        { value: "member", label: copy.roles.member },
        { value: "business", label: copy.roles.business },
      ] as const,
    [copy.allOption, copy.roles.member, copy.roles.business],
  );

  const statusOptions = useMemo(
    () =>
      [
        { value: "all", label: copy.allOption },
        { value: "active", label: copy.statuses.active },
        {
          value: "pending_activation",
          label: copy.statuses.pending_activation,
        },
        { value: "suspended", label: copy.statuses.suspended },
      ] as const,
    [
      copy.allOption,
      copy.statuses.active,
      copy.statuses.pending_activation,
      copy.statuses.suspended,
    ],
  );

  if (sessionStatus === "restoring") {
    return (
      <div className="grid min-h-[40dvh] place-items-center">
        <Spinner label={t("common.restoringSession")} />
      </div>
    );
  }

  if (sessionStatus === "unauthenticated") {
    return (
      <div className="mx-auto w-full max-w-xl">
        <Panel>
          <h1
            id="page-heading"
            ref={headingRef}
            tabIndex={-1}
            className="text-xl font-bold text-[var(--text)] outline-none"
          >
            {copy.unauthenticatedTitle}
          </h1>
          <p className="mt-2 text-sm text-[var(--muted)]">
            {copy.unauthenticatedBody}
          </p>
          <div className="mt-4">
            <Link
              to="/signin"
              className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] bg-[var(--route)] px-4 py-2 text-sm font-semibold text-[var(--on-route)] no-underline hover:opacity-90"
            >
              {copy.signInLink}
            </Link>
          </div>
        </Panel>
      </div>
    );
  }

  if (!isAdmin) {
    return (
      <div className="mx-auto w-full max-w-xl">
        <Panel>
          <h1
            id="page-heading"
            ref={headingRef}
            tabIndex={-1}
            className="text-xl font-bold text-[var(--text)] outline-none"
          >
            {copy.forbiddenTitle}
          </h1>
          <p className="mt-2 text-sm text-[var(--muted)]">
            {copy.forbiddenBody}
          </p>
          <div className="mt-4">
            <Link
              to="/account"
              className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] bg-[var(--route)] px-4 py-2 text-sm font-semibold text-[var(--on-route)] no-underline hover:opacity-90"
            >
              {copy.backHomeLink}
            </Link>
          </div>
        </Panel>
      </div>
    );
  }

  const filtered = hasActiveFilters(filters);

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-6">
      <LiveAnnouncer announcement={null} />

      <header>
        <h1
          id="page-heading"
          ref={headingRef}
          tabIndex={-1}
          className="text-2xl font-bold text-[var(--text)] outline-none"
        >
          {copy.pageTitle}
        </h1>
        <p className="mt-1 text-sm text-[var(--muted)]">{copy.pageSubtitle}</p>
      </header>

      <section
        aria-label={copy.filtersLabel}
        className="sticky top-0 z-10 rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--surface)] p-4 shadow-sm"
      >
        <div className="grid grid-cols-1 gap-3 md:grid-cols-4 md:items-end">
          <div>
            <label
              htmlFor="admin-accounts-search"
              className="mb-1 block text-xs font-semibold text-[var(--muted)]"
            >
              {copy.searchLabel}
            </label>
            <input
              id="admin-accounts-search"
              type="search"
              value={filters.q}
              onChange={(event) => {
                updateFilters({ ...filters, q: event.target.value });
              }}
              placeholder={copy.searchPlaceholder}
              className="min-h-[44px] w-full rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3 py-2 text-sm text-[var(--text)] placeholder:text-[var(--muted)] focus:ring-2 focus:ring-[var(--route)] focus:outline-none"
            />
          </div>

          <div>
            <span
              id="admin-accounts-role-label"
              className="mb-1 block text-xs font-semibold text-[var(--muted)]"
            >
              {copy.roleLabel}
            </span>
            <Select<ManagedAccountRole | "all">
              id="admin-accounts-role"
              labelledBy="admin-accounts-role-label"
              variant="field"
              value={filters.role}
              options={roleOptions}
              onValueChange={(value) => {
                updateFilters({ ...filters, role: value });
              }}
            />
          </div>

          <div>
            <span
              id="admin-accounts-status-label"
              className="mb-1 block text-xs font-semibold text-[var(--muted)]"
            >
              {copy.statusLabel}
            </span>
            <Select<ManagedAccountStatus | "all">
              id="admin-accounts-status"
              labelledBy="admin-accounts-status-label"
              variant="field"
              value={filters.status}
              options={statusOptions}
              onValueChange={(value) => {
                updateFilters({ ...filters, status: value });
              }}
            />
          </div>

          <div>
            <Button
              type="button"
              variant="primary"
              onClick={handleClearFilters}
              className="w-full"
            >
              {copy.clearFilters}
            </Button>
          </div>
        </div>
      </section>

      {banner ? (
        <FeedbackBanner tone={banner.tone} message={banner.message} />
      ) : null}

      {loadError ? <FeedbackBanner tone="error" message={loadError} /> : null}

      {loading && !hasLoaded ? (
        <div className="grid min-h-[20dvh] place-items-center">
          <Spinner label={copy.loadingList} />
        </div>
      ) : items.length === 0 ? (
        <Panel>
          <h2 className="text-lg font-bold text-[var(--text)]">
            {filtered ? copy.emptyFilteredTitle : copy.emptyFirstUseTitle}
          </h2>
          <p className="mt-1 text-sm text-[var(--muted)]">
            {filtered ? copy.emptyFilteredBody : copy.emptyFirstUseBody}
          </p>
          {filtered ? (
            <div className="mt-4">
              <Button
                type="button"
                variant="primary"
                onClick={handleClearFilters}
              >
                {copy.clearFilters}
              </Button>
            </div>
          ) : null}
        </Panel>
      ) : isDesktop ? (
        <div
          role="region"
          aria-label={copy.tableRegionLabel}
          tabIndex={0}
          className="overflow-x-auto rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--surface)] focus:ring-2 focus:ring-[var(--route)] focus:outline-none"
        >
          <table className="w-full table-fixed border-collapse text-left text-sm">
            <thead>
              <tr className="border-b border-[var(--line)] bg-[var(--soft)] text-xs font-bold tracking-wide text-[var(--muted)] uppercase">
                <th scope="col" className="w-[30%] px-4 py-3">
                  {copy.columns.account}
                </th>
                <th scope="col" className="w-[14%] px-4 py-3">
                  {copy.columns.role}
                </th>
                <th scope="col" className="w-[16%] px-4 py-3">
                  {copy.columns.status}
                </th>
                <th scope="col" className="w-[18%] px-4 py-3">
                  {copy.columns.createdAt}
                </th>
                <th scope="col" className="w-[22%] px-4 py-3 text-right">
                  {copy.columns.actions}
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--line)]/60">
              {items.map((item) => (
                <tr key={item.accountId} className="hover:bg-[var(--soft)]/40">
                  <td className="px-4 py-3">
                    <div className="truncate font-semibold text-[var(--text)]">
                      {item.displayName}
                    </div>
                    <div className="truncate text-xs text-[var(--muted)]">
                      {item.email}
                    </div>
                  </td>
                  <td className="px-4 py-3">
                    <RoleChip label={copy.roles[item.role]} />
                  </td>
                  <td className="px-4 py-3">
                    <StatusChip
                      label={copy.statuses[item.status]}
                      tone={accountStatusTone(item.status)}
                    />
                  </td>
                  <td className="px-4 py-3 whitespace-nowrap text-[var(--muted)]">
                    {formatAdminTimestamp(item.createdAt, locale)}
                  </td>
                  <td className="px-4 py-3">
                    <div className="flex items-center justify-end gap-2 whitespace-nowrap">
                      <Link
                        to={`/admin/accounts/${item.accountId}`}
                        className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] border border-[var(--line)] px-3 py-1.5 text-sm font-semibold text-[var(--text)] no-underline hover:bg-[var(--soft)]"
                      >
                        {copy.inspectButton}
                      </Link>
                      {item.status === "suspended" ? (
                        <Button
                          type="button"
                          variant="primary"
                          onClick={(event) => {
                            actionTriggerRef.current = event.currentTarget;
                            setActionTarget(item);
                            setActionMode("reactivate");
                          }}
                        >
                          {copy.reactivateButton}
                        </Button>
                      ) : (
                        <Button
                          type="button"
                          variant="primary"
                          onClick={(event) => {
                            actionTriggerRef.current = event.currentTarget;
                            setActionTarget(item);
                            setActionMode("suspend");
                          }}
                        >
                          {copy.suspendButton}
                        </Button>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <div className="flex flex-col gap-3">
          {items.map((item) => (
            <Panel key={item.accountId}>
              <div className="flex flex-col gap-3">
                <div>
                  <div className="font-semibold text-[var(--text)]">
                    {item.displayName}
                  </div>
                  <div className="text-xs text-[var(--muted)]">
                    {item.email}
                  </div>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <RoleChip label={copy.roles[item.role]} />
                  <StatusChip
                    label={copy.statuses[item.status]}
                    tone={accountStatusTone(item.status)}
                  />
                </div>
                <div className="text-xs text-[var(--muted)]">
                  <span className="font-semibold">
                    {copy.columns.createdAt}:{" "}
                  </span>
                  {formatAdminTimestamp(item.createdAt, locale)}
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <Link
                    to={`/admin/accounts/${item.accountId}`}
                    className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] border border-[var(--line)] px-3 py-1.5 text-sm font-semibold text-[var(--text)] no-underline hover:bg-[var(--soft)]"
                  >
                    {copy.inspectButton}
                  </Link>
                  {item.status === "suspended" ? (
                    <Button
                      type="button"
                      variant="primary"
                      onClick={(event) => {
                        actionTriggerRef.current = event.currentTarget;
                        setActionTarget(item);
                        setActionMode("reactivate");
                      }}
                    >
                      {copy.reactivateButton}
                    </Button>
                  ) : (
                    <Button
                      type="button"
                      variant="primary"
                      onClick={(event) => {
                        actionTriggerRef.current = event.currentTarget;
                        setActionTarget(item);
                        setActionMode("suspend");
                      }}
                    >
                      {copy.suspendButton}
                    </Button>
                  )}
                </div>
              </div>
            </Panel>
          ))}
        </div>
      )}

      {nextCursor ? (
        <div className="flex justify-center">
          <Button
            type="button"
            variant="secondary"
            disabled={loadingMore}
            onClick={() => {
              void fetchPage(filters, nextCursor, true);
            }}
          >
            {loadingMore ? copy.loadingMore : copy.showMore}
          </Button>
        </div>
      ) : null}
      <AccountStatusActionDialog
        httpClient={httpClient}
        target={actionTarget}
        mode={actionMode}
        triggerRef={actionTriggerRef}
        onClose={() => {
          setActionTarget(null);
          setActionMode(null);
        }}
        onSuccess={(detail, mode) => {
          setItems((prev) =>
            prev.map((row) =>
              row.accountId === detail.accountId
                ? {
                    accountId: detail.accountId,
                    displayName: detail.displayName,
                    email: detail.email,
                    avatarUrl: detail.avatarUrl,
                    role: detail.role,
                    status: detail.status,
                    createdAt: detail.createdAt,
                    activatedAt: detail.activatedAt,
                  }
                : row,
            ),
          );
          const latest = detail.statusHistory[0];
          const baseMsg =
            mode === "suspend"
              ? copy.feedback.suspendSuccess(detail.displayName)
              : copy.feedback.reactivateSuccess(detail.displayName);
          const deliveryFailed = latest?.deliveryState === "failed";
          const suffix = deliveryFailed
            ? copy.feedback.deliveryFailedSuffix(
                latest.deliveryErrorCode ?? "delivery_failed",
              )
            : "";
          setBanner({
            tone: deliveryFailed ? "error" : "success",
            message: `${baseMsg}${suffix}`,
          });
          setActionTarget(null);
          setActionMode(null);
        }}
        onConflict={(refreshed, kind) => {
          if (refreshed) {
            setItems((prev) =>
              prev.map((row) =>
                row.accountId === refreshed.accountId
                  ? {
                      accountId: refreshed.accountId,
                      displayName: refreshed.displayName,
                      email: refreshed.email,
                      avatarUrl: refreshed.avatarUrl,
                      role: refreshed.role,
                      status: refreshed.status,
                      createdAt: refreshed.createdAt,
                      activatedAt: refreshed.activatedAt,
                    }
                  : row,
              ),
            );
          }
          setBanner({
            tone: "error",
            message:
              kind === "already_suspended"
                ? copy.feedback.conflictAlreadySuspended
                : copy.feedback.conflictNotSuspended,
          });
          setActionTarget(null);
          setActionMode(null);
        }}
      />
    </div>
  );
}
