import { useQuery, useQueryClient } from "@tanstack/react-query";
import { lazy, Suspense, useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import { ApiError, type HttpClient } from "@/shared/api";
import { formatDateTime, useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import {
  editPromotion,
  getMyPromotion,
  publishingQueryKeys,
  viewerKey,
  withdrawPromotion,
} from "../api/publishingApi";
import {
  businessPromotionDetailSchema,
  type BusinessPromotionDetail,
  type PromotionImage,
  type RichTextDocument,
} from "../api/publishingSchemas";
import { publishingMessages } from "../locales/messages";
import { momentTextLength } from "../model/momentTextLength";
import { PromotionImageGallery } from "../ui/PromotionImageGallery";
import { PromotionImagePicker } from "../ui/PromotionImagePicker";
import { PromotionStatusChip } from "../ui/PromotionStatusChip";
import { RichText } from "../ui/RichText";

const MomentEditor = lazy(() => import("../editor/MomentEditor"));

const EDITABLE_STATES = new Set(["pending_review", "published", "rejected"]);

export interface PromotionDetailPageProps {
  client: HttpClient;
  status: "restoring" | "authenticated" | "unauthenticated";
  account: { id: string; displayName: string; role: string } | null;
  postId: string;
}

export function PromotionDetailPage({
  client,
  status,
  account,
  postId,
}: PromotionDetailPageProps) {
  const { locale } = useLocale();
  const m = publishingMessages[locale].promotions;
  const queryClient = useQueryClient();

  const isBusiness = status === "authenticated" && account?.role === "business";
  const viewer = viewerKey(account?.id);

  const query = useQuery({
    queryKey: publishingQueryKeys.promotion(viewer, postId),
    queryFn: ({ signal }) => getMyPromotion(client, postId, signal),
    enabled: isBusiness && postId.length > 0,
  });

  const [editing, setEditing] = useState(false);
  const [draftContent, setDraftContent] = useState<RichTextDocument | null>(
    null,
  );
  const [retainedImages, setRetainedImages] = useState<PromotionImage[]>([]);
  const [newFiles, setNewFiles] = useState<File[]>([]);
  const [expectedRevision, setExpectedRevision] = useState<number>(1);
  const [saving, setSaving] = useState(false);
  const [editError, setEditError] = useState<string | null>(null);
  const [stalePromotion, setStalePromotion] =
    useState<BusinessPromotionDetail | null>(null);
  const [withdrawOpen, setWithdrawOpen] = useState(false);
  const [withdrawing, setWithdrawing] = useState(false);
  const [withdrawError, setWithdrawError] = useState<string | null>(null);
  const withdrawDialogRef = useRef<HTMLDialogElement>(null);
  const withdrawTriggerRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    const dialog = withdrawDialogRef.current;
    if (!dialog) return;
    if (withdrawOpen && !dialog.open) {
      dialog.showModal();
    } else if (!withdrawOpen && dialog.open) {
      dialog.close();
      withdrawTriggerRef.current?.focus();
    }
  }, [withdrawOpen]);

  const handleConfirmWithdraw = async () => {
    setWithdrawing(true);
    setWithdrawError(null);
    try {
      await withdrawPromotion(client, postId);
      setWithdrawOpen(false);
      if (promo) {
        queryClient.setQueryData(
          publishingQueryKeys.promotion(viewer, postId),
          { ...promo, state: "withdrawn", publishedAt: null },
        );
      }
      void queryClient.invalidateQueries({
        queryKey: ["publishing", viewer, "promotions"],
      });
    } catch (err) {
      setWithdrawError(err instanceof Error ? err.message : m.tryAgain);
    } finally {
      setWithdrawing(false);
    }
  };

  useEffect(() => {
    document.title = `${m.pageTitle} · TripMind`;
  }, [m.pageTitle]);

  const startEdit = (promo: BusinessPromotionDetail) => {
    setDraftContent(promo.content);
    setRetainedImages([...promo.images]);
    setNewFiles([]);
    setExpectedRevision(promo.revision);
    setEditError(null);
    setStalePromotion(null);
    setEditing(true);
  };

  const handleSave = async () => {
    if (!draftContent) return;
    const length = momentTextLength(draftContent);
    if (length < 1 || length > 5000) {
      setEditError(m.textLengthError);
      return;
    }

    setSaving(true);
    setEditError(null);
    try {
      const updated = await editPromotion(client, {
        postId,
        revision: expectedRevision,
        content: draftContent,
        retainedImageIds: retainedImages.map((img) => img.imageId),
        images: newFiles,
      });
      queryClient.setQueryData(
        publishingQueryKeys.promotion(viewer, postId),
        updated,
      );
      void queryClient.invalidateQueries({
        queryKey: ["publishing", viewer, "promotions"],
      });
      setEditing(false);
      setStalePromotion(null);
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        const rawCurrent = (
          err.problem as unknown as { currentPromotion?: unknown }
        ).currentPromotion;
        const parsed = businessPromotionDetailSchema.safeParse(rawCurrent);
        if (parsed.success) {
          setStalePromotion(parsed.data);
        }
      }
      setEditError(err instanceof Error ? err.message : m.tryAgain);
    } finally {
      setSaving(false);
    }
  };

  const handleLoadLatest = () => {
    if (!stalePromotion) return;
    setExpectedRevision(stalePromotion.revision);
    setRetainedImages([...stalePromotion.images]);
    queryClient.setQueryData(
      publishingQueryKeys.promotion(viewer, postId),
      stalePromotion,
    );
    setStalePromotion(null);
    setEditError(null);
  };

  if (status === "unauthenticated") {
    return (
      <main
        id="main"
        className="mx-auto w-full max-w-[42rem] px-[var(--gutter)] py-6"
      >
        <section className="flex flex-col gap-3 rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--surface)] p-6">
          <h1 className="text-lg font-semibold text-[var(--text)]">
            {m.accessDeniedTitle}
          </h1>
          <p className="text-sm text-[var(--muted)]">{m.signInPromptBody}</p>
        </section>
      </main>
    );
  }

  if (status === "authenticated" && account?.role !== "business") {
    return (
      <main
        id="main"
        className="mx-auto w-full max-w-[42rem] px-[var(--gutter)] py-6"
      >
        <section className="flex flex-col gap-3 rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--surface)] p-6">
          <h1 className="text-lg font-semibold text-[var(--text)]">
            {m.accessDeniedTitle}
          </h1>
          <p className="text-sm text-[var(--muted)]">{m.accessDeniedBody}</p>
        </section>
      </main>
    );
  }

  const promo = query.data;

  return (
    <main
      id="main"
      className="mx-auto flex w-full max-w-[42rem] flex-col gap-5 px-[var(--gutter)] py-6"
    >
      <div>
        <Link
          to="/promotions"
          className="inline-flex min-h-[44px] items-center text-sm font-semibold text-[var(--route)] no-underline hover:underline"
        >
          ← {m.backToPromotions}
        </Link>
      </div>

      {query.isPending ? (
        <div
          aria-busy="true"
          className="rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--surface)] p-6 text-sm text-[var(--muted)]"
        >
          {m.loadingMore}
        </div>
      ) : query.isError || !promo ? (
        <section className="flex flex-col gap-3 rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--surface)] p-6">
          <h1 className="text-lg font-semibold text-[var(--text)]">
            {m.notFoundPromotionTitle}
          </h1>
          <p className="text-sm text-[var(--muted)]">
            {m.notFoundPromotionBody}
          </p>
        </section>
      ) : (
        <>
          <article className="flex flex-col gap-4 rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--surface)] p-5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <PromotionStatusChip
                  state={promo.state}
                  label={m.states[promo.state]}
                />
                <span className="text-xs font-medium text-[var(--muted)]">
                  {m.revisionLabel.replace(
                    "{revision}",
                    String(promo.revision),
                  )}
                </span>
              </div>
              <div className="flex flex-wrap gap-3 text-xs text-[var(--muted)]">
                <span>
                  {m.createdAtLabel.replace(
                    "{time}",
                    formatDateTime(promo.createdAt, locale),
                  )}
                </span>
                <span>
                  {m.submittedAt.replace(
                    "{time}",
                    formatDateTime(promo.submittedAt, locale),
                  )}
                </span>
                {promo.publishedAt && (
                  <span>
                    {m.publishedAt.replace(
                      "{time}",
                      formatDateTime(promo.publishedAt, locale),
                    )}
                  </span>
                )}
              </div>
            </div>

            {editing && draftContent ? (
              <div className="flex flex-col gap-4">
                <Suspense
                  fallback={
                    <div className="min-h-[8rem] rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--soft)] p-3 text-sm text-[var(--muted)]">
                      …
                    </div>
                  }
                >
                  <MomentEditor
                    locale={locale}
                    initialContent={draftContent}
                    readOnly={saving}
                    onChange={setDraftContent}
                  />
                </Suspense>

                <PromotionImagePicker
                  retainedImages={retainedImages}
                  onRemoveRetained={(id) =>
                    setRetainedImages((prev) =>
                      prev.filter((img) => img.imageId !== id),
                    )
                  }
                  newFiles={newFiles}
                  onChangeNewFiles={setNewFiles}
                  disabled={saving}
                />

                {editError && (
                  <div
                    role="alert"
                    className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius-control)] border border-rose-500/40 bg-rose-50 p-3 text-sm text-rose-900 dark:bg-rose-950/50 dark:text-rose-100"
                  >
                    <span>
                      {stalePromotion
                        ? `${m.staleRevisionTitle}: ${editError}`
                        : editError}
                    </span>
                    {stalePromotion && (
                      <Button
                        type="button"
                        variant="secondary"
                        disabled={saving}
                        onClick={handleLoadLatest}
                      >
                        {m.loadLatestRevision}
                      </Button>
                    )}
                  </div>
                )}

                <div className="flex flex-wrap justify-end gap-2">
                  <Button
                    type="button"
                    variant="secondary"
                    disabled={saving}
                    onClick={() => setEditing(false)}
                  >
                    {m.cancelComposer}
                  </Button>
                  <Button
                    type="button"
                    disabled={saving}
                    onClick={() => void handleSave()}
                  >
                    {saving ? m.saving : m.saveAndResubmit}
                  </Button>
                </div>
              </div>
            ) : (
              <>
                <RichText content={promo.content} cardHeadingLevel={2} />
                {promo.images.length > 0 && (
                  <PromotionImageGallery
                    images={promo.images}
                    authorName={account?.displayName ?? ""}
                  />
                )}
                {EDITABLE_STATES.has(promo.state) && (
                  <div className="flex flex-wrap justify-end gap-2 pt-2">
                    <Button
                      ref={withdrawTriggerRef}
                      type="button"
                      variant="secondary"
                      onClick={() => {
                        setWithdrawError(null);
                        setWithdrawOpen(true);
                      }}
                    >
                      {m.withdraw}
                    </Button>
                    <Button type="button" onClick={() => startEdit(promo)}>
                      {m.edit}
                    </Button>
                  </div>
                )}

                <dialog
                  ref={withdrawDialogRef}
                  aria-labelledby="withdraw-dialog-title"
                  onCancel={(e) => {
                    e.preventDefault();
                    if (!withdrawing) setWithdrawOpen(false);
                  }}
                  className="m-auto w-full max-w-md rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--surface)] p-5 text-[var(--text)] backdrop:bg-black/60"
                >
                  <h2
                    id="withdraw-dialog-title"
                    className="text-lg font-semibold"
                  >
                    {m.withdrawTitle}
                  </h2>
                  <p className="mt-2 text-sm text-[var(--muted)]">
                    {m.withdrawDescription}
                  </p>
                  {withdrawError && (
                    <p
                      role="alert"
                      className="mt-3 text-sm font-medium text-rose-600 dark:text-rose-400"
                    >
                      {withdrawError}
                    </p>
                  )}
                  <div className="mt-4 flex flex-wrap justify-end gap-2">
                    <Button
                      type="button"
                      variant="secondary"
                      disabled={withdrawing}
                      onClick={() => setWithdrawOpen(false)}
                    >
                      {m.cancelWithdraw}
                    </Button>
                    <Button
                      type="button"
                      disabled={withdrawing}
                      onClick={() => void handleConfirmWithdraw()}
                    >
                      {withdrawing ? m.withdrawing : m.confirmWithdraw}
                    </Button>
                  </div>
                </dialog>
              </>
            )}
          </article>

          <section className="flex flex-col gap-3 rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--surface)] p-5">
            <h2 className="text-lg font-semibold text-[var(--text)]">
              {m.moderationHistory}
            </h2>
            {promo.moderationHistory.length === 0 ? (
              <p className="text-sm text-[var(--muted)]">
                {m.noModerationHistory}
              </p>
            ) : (
              <ul className="flex flex-col gap-3">
                {promo.moderationHistory.map((event) => (
                  <li
                    key={event.id}
                    className="rounded-[var(--radius-control)] border border-[var(--line)]/70 bg-[var(--soft)] p-3 text-sm"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <span className="font-semibold text-[var(--text)]">
                        {m.decisions[event.decision]} ·{" "}
                        {m.revisionLabel.replace(
                          "{revision}",
                          String(event.revision),
                        )}
                      </span>
                      <time
                        dateTime={event.recordedAt}
                        className="text-xs text-[var(--muted)]"
                      >
                        {formatDateTime(event.recordedAt, locale)}
                      </time>
                    </div>
                    {event.reason && (
                      <p className="mt-1 text-[var(--text)]">{event.reason}</p>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </section>
        </>
      )}
    </main>
  );
}
