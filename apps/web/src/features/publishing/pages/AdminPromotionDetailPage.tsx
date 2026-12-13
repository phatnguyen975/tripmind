import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useParams } from "react-router";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import {
  getAdminPromotion,
  publishingQueryKeys,
  viewerKey,
} from "../api/publishingApi";
import type { AdminPromotionDetail } from "../api/publishingSchemas";
import { publishingMessages } from "../locales/messages";
import { describePublishingProblem } from "../model/publishingProblem";
import {
  AdminModerationDialog,
  type ModerationActionKind,
} from "../ui/AdminModerationDialog";
import { PromotionImageGallery } from "../ui/PromotionImageGallery";
import { PromotionStatusChip } from "../ui/PromotionStatusChip";
import { RichText } from "../ui/RichText";

function formatHcmTimestamp(iso: string, locale: "vi" | "en"): string {
  return new Intl.DateTimeFormat(locale === "vi" ? "vi-VN" : "en-GB", {
    timeZone: "Asia/Ho_Chi_Minh",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(new Date(iso));
}

export interface AdminPromotionDetailPageProps {
  client: HttpClient;
  viewerId: string | null;
  isSignedIn: boolean;
  isAdmin: boolean;
}

export function AdminPromotionDetailPage({
  client,
  viewerId,
  isSignedIn,
  isAdmin,
}: AdminPromotionDetailPageProps) {
  const { postId = "" } = useParams();
  const { locale } = useLocale();
  const m = publishingMessages[locale];
  const adminM = m.adminModeration;
  const queryClient = useQueryClient();
  const [selectedRevision, setSelectedRevision] = useState<number | null>(null);
  const [dialogAction, setDialogAction] = useState<ModerationActionKind | null>(
    null,
  );
  const [stalePromotion, setStalePromotion] =
    useState<AdminPromotionDetail | null>(null);
  const [conflictMessage, setConflictMessage] = useState<string | null>(null);

  const viewer = viewerKey(viewerId);
  const query = useQuery({
    queryKey: publishingQueryKeys.adminPromotion(viewer, postId),
    queryFn: ({ signal }) => getAdminPromotion(client, postId, signal),
    enabled: isSignedIn && isAdmin && postId.length > 0,
    retry: false,
  });

  if (!isSignedIn) {
    return (
      <section className="mx-auto max-w-[42rem] px-4 py-8">
        <div className="rounded-md border border-[var(--line)] bg-[var(--surface)] p-6">
          <h1 className="text-xl font-bold text-[var(--text)]">
            {adminM.unauthenticated}
          </h1>
        </div>
      </section>
    );
  }

  if (!isAdmin) {
    return (
      <section className="mx-auto max-w-[42rem] px-4 py-8">
        <div className="rounded-md border border-[var(--line)] bg-[var(--surface)] p-6">
          <h1 className="text-xl font-bold text-[var(--text)]">
            {adminM.accessDenied}
          </h1>
        </div>
      </section>
    );
  }

  const backLink = (
    <Link
      to="/admin/promotions"
      className="inline-flex min-h-[44px] items-center text-sm font-semibold text-[var(--route)] no-underline hover:underline"
    >
      ← {adminM.backToQueue}
    </Link>
  );

  if (query.isLoading) {
    return (
      <section className="mx-auto max-w-[42rem] space-y-4 px-4 py-8">
        {backLink}
        <p className="text-sm text-[var(--muted)]">{m.loading}</p>
      </section>
    );
  }

  if (query.isError) {
    const problem = describePublishingProblem(query.error);
    return (
      <section className="mx-auto max-w-[42rem] space-y-4 px-4 py-8">
        {backLink}
        <div
          role="alert"
          className="rounded-md border border-[var(--danger)] bg-[var(--surface)] p-6"
        >
          <p className="text-sm text-[var(--danger)]">
            {problem.kind === "postNotFound"
              ? adminM.notFound
              : adminM.genericError}
          </p>
          {problem.kind !== "postNotFound" && (
            <button
              type="button"
              onClick={() => void query.refetch()}
              className="mt-3 min-h-[44px] rounded-[var(--radius-control)] border border-[var(--line)] px-4 text-sm font-semibold text-[var(--text)] hover:bg-[var(--soft)]"
            >
              {m.tryAgain}
            </button>
          )}
        </div>
      </section>
    );
  }

  const detail = query.data;
  if (!detail) return null;

  const activeRevision =
    detail.revisions.find((r) => r.revision === selectedRevision) ??
    detail.revisions[0];
  const isLatestRevision = activeRevision.revision === detail.revision;
  const isSuspended = detail.author.status === "suspended";
  const canModeratePending = detail.state === "pending_review";
  const canRemovePublished = detail.state === "published";

  function handleModerationSuccess(updated: AdminPromotionDetail) {
    setDialogAction(null);
    setStalePromotion(null);
    setConflictMessage(null);
    setSelectedRevision(updated.revision);
    queryClient.setQueryData(
      publishingQueryKeys.adminPromotion(viewer, postId),
      updated,
    );
    void queryClient.invalidateQueries({
      queryKey: ["publishing", viewer, "adminPromotions"],
    });
  }

  return (
    <section className="mx-auto max-w-[42rem] space-y-6 px-4 py-8">
      {backLink}

      {stalePromotion && (
        <div
          role="alert"
          className="rounded-md border border-[var(--danger)] bg-[var(--surface)] p-4 text-sm"
        >
          <p className="font-medium text-[var(--danger)]">
            {adminM.staleConflict}
          </p>
          <button
            type="button"
            onClick={() => {
              queryClient.setQueryData(
                publishingQueryKeys.adminPromotion(viewer, postId),
                stalePromotion,
              );
              setSelectedRevision(stalePromotion.revision);
              setStalePromotion(null);
            }}
            className="mt-3 min-h-[44px] rounded-[var(--radius-control)] bg-[var(--route)] px-4 text-sm font-semibold text-white"
          >
            {adminM.loadLatestRevision}
          </button>
        </div>
      )}

      {conflictMessage && (
        <div
          role="alert"
          className="rounded-md border border-[var(--danger)] bg-[var(--surface)] p-4 text-sm"
        >
          <p className="font-medium text-[var(--danger)]">{conflictMessage}</p>
          <button
            type="button"
            onClick={() => {
              setConflictMessage(null);
              void query.refetch();
            }}
            className="mt-3 min-h-[44px] rounded-[var(--radius-control)] border border-[var(--line)] px-4 text-sm font-semibold text-[var(--text)] hover:bg-[var(--soft)]"
          >
            {adminM.refresh}
          </button>
        </div>
      )}

      {detail.author.status === "suspended" && (
        <div
          role="status"
          className="rounded-md border border-[var(--danger)] bg-[var(--danger-soft,rgba(220,38,38,0.12))] p-4 text-sm font-medium text-[var(--danger)]"
        >
          {adminM.suspendedBanner}
        </div>
      )}

      <div className="rounded-md border border-[var(--line)] bg-[var(--surface)] p-6 shadow-sm">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-xl font-bold text-[var(--text)]">
              {detail.author.displayName}
            </h1>
            <span
              className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                detail.author.status === "suspended"
                  ? "bg-[var(--danger-soft,rgba(220,38,38,0.12))] text-[var(--danger)]"
                  : "bg-[var(--soft)] text-[var(--text)]"
              }`}
            >
              {detail.author.status === "suspended"
                ? adminM.accountSuspended
                : adminM.accountActive}
            </span>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <PromotionStatusChip
              state={detail.state}
              label={m.promotions.filters[detail.state]}
            />
            <span className="text-xs font-medium text-[var(--muted)]">
              {adminM.revisionLabel(detail.revision)}
            </span>
          </div>
        </div>

        <p className="mt-1 text-xs text-[var(--muted)]">
          {adminM.submittedAtLabel}:{" "}
          {formatHcmTimestamp(activeRevision.submittedAt, locale)}
        </p>

        <div className="mt-4">
          {detail.revisions.length > 1 && (
            <div
              role="tablist"
              aria-label={adminM.revisionsHeading}
              className="flex flex-wrap gap-2 border-b border-[var(--line)] pb-3"
            >
              {detail.revisions.map((rev) => {
                const isSelected = rev.revision === activeRevision.revision;
                return (
                  <button
                    key={rev.revision}
                    type="button"
                    role="tab"
                    aria-selected={isSelected}
                    onClick={() => setSelectedRevision(rev.revision)}
                    className={`min-h-[44px] cursor-pointer rounded-[var(--radius-control)] px-3 text-sm font-semibold transition-colors ${
                      isSelected
                        ? "bg-[var(--route)] text-white"
                        : "bg-[var(--soft)] text-[var(--text)] hover:opacity-80"
                    }`}
                  >
                    {adminM.revisionLabel(rev.revision)}
                  </button>
                );
              })}
            </div>
          )}

          <div className="mt-4 space-y-3 border-t border-[var(--line)] pt-4">
            <RichText content={activeRevision.content} cardHeadingLevel={2} />
            {activeRevision.images.length > 0 && (
              <PromotionImageGallery
                images={activeRevision.images}
                authorName={detail.author.displayName}
              />
            )}
          </div>

          {(canModeratePending || canRemovePublished) && (
            <div className="mt-5 border-t border-[var(--line)] pt-4">
              {!isLatestRevision && (
                <p className="mb-3 text-xs text-[var(--muted)]">
                  {adminM.switchToLatestHint}
                </p>
              )}
              <div className="flex flex-wrap justify-end gap-2">
                {canModeratePending && (
                  <>
                    <button
                      type="button"
                      disabled={!isLatestRevision}
                      onClick={() => setDialogAction("reject")}
                      className="min-h-[44px] cursor-pointer rounded-[var(--radius-control)] bg-[var(--error)] px-4 text-sm font-semibold text-white disabled:cursor-not-allowed disabled:opacity-50"
                    >
                      {adminM.reject}
                    </button>
                    <button
                      type="button"
                      disabled={!isLatestRevision || isSuspended}
                      onClick={() => setDialogAction("approve")}
                      className="min-h-[44px] cursor-pointer rounded-[var(--radius-control)] bg-[var(--route)] px-4 text-sm font-semibold text-white disabled:cursor-not-allowed disabled:opacity-50"
                    >
                      {adminM.approve}
                    </button>
                  </>
                )}
                {canRemovePublished && (
                  <button
                    type="button"
                    disabled={!isLatestRevision}
                    onClick={() => setDialogAction("remove")}
                    className="min-h-[44px] cursor-pointer rounded-[var(--radius-control)] bg-[var(--error)] px-4 text-sm font-semibold text-white disabled:cursor-not-allowed disabled:opacity-50"
                  >
                    {adminM.remove}
                  </button>
                )}
              </div>
            </div>
          )}
        </div>
      </div>

      <AdminModerationDialog
        key={dialogAction ?? "closed"}
        open={dialogAction !== null}
        action={dialogAction}
        postId={detail.postId}
        revision={detail.revision}
        client={client}
        onClose={() => setDialogAction(null)}
        onSuccess={handleModerationSuccess}
        onStaleRevision={(current) => {
          setDialogAction(null);
          setStalePromotion(current);
        }}
        onConflictError={(kind) => {
          setDialogAction(null);
          setConflictMessage(
            kind === "ownerSuspended"
              ? adminM.ownerSuspendedConflict
              : adminM.stateConflict,
          );
        }}
      />

      <div className="rounded-md border border-[var(--line)] bg-[var(--surface)] p-6 shadow-sm">
        <h2 className="text-lg font-bold text-[var(--text)]">
          {adminM.historyHeading}
        </h2>
        {detail.moderationHistory.length === 0 ? (
          <p className="mt-2 text-sm text-[var(--muted)]">{adminM.noHistory}</p>
        ) : (
          <ul className="mt-4 space-y-3">
            {detail.moderationHistory.map((event) => (
              <li
                key={event.id}
                className="rounded-[var(--radius-control)] border border-[var(--line)] p-3 text-sm"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="font-semibold text-[var(--text)]">
                    {m.promotions.decisions[event.decision]} ·{" "}
                    {adminM.revisionLabel(event.revision)}
                  </span>
                  <span className="text-xs text-[var(--muted)]">
                    {formatHcmTimestamp(event.recordedAt, locale)}
                  </span>
                </div>
                <p className="mt-1 text-xs text-[var(--muted)]">
                  {adminM.actedByLabel}:{" "}
                  <span className="font-medium text-[var(--text)]">
                    {event.actedBy.displayName}
                  </span>
                </p>
                {event.reason && (
                  <p className="mt-1 text-sm text-[var(--text)]">
                    {event.reason}
                  </p>
                )}
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}
