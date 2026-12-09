import * as Dialog from "@radix-ui/react-dialog";
import { Bookmark, X } from "lucide-react";
import { useEffect, useId, useRef, useState } from "react";
import { useNavigate } from "react-router";
import type { HttpClient } from "@/shared/api";
import type { SupportedLocale } from "@/shared/i18n";
import { Button, Spinner, StatusChip } from "@/shared/ui";
import {
  PlaceActivityError,
  useCheckInMutation,
  usePlaceActivity,
  useRatePlaceMutation,
  useRemoveSavedPlaceMutation,
  useSavePlaceMutation,
} from "../api/placeActivityApi";
import { formatMessage, type PlaceMessages } from "../locales/messages";
import { setPendingPlaceReturn } from "../model/pendingPlaceReturn";
import {
  formatHcmDate,
  formatHcmDateTime,
  formatHcmTime,
} from "../model/placeActivityPresentation";

export interface PlaceActivityCardProps {
  httpClient: HttpClient;
  placeId: string;
  placeName: string;
  locale: SupportedLocale;
  messages: PlaceMessages;
  sessionStatus?: "restoring" | "loading" | "authenticated" | "unauthenticated";
  sessionUser?: { id: string; role: string } | null;
  className?: string;
}

type PendingAction = "save" | "remove" | "checkIn" | "rate";

export function PlaceActivityCard({
  httpClient,
  placeId,
  placeName,
  locale,
  messages,
  sessionStatus = "unauthenticated",
  sessionUser = null,
  className = "",
}: PlaceActivityCardProps) {
  const status = sessionStatus;
  const user = sessionUser;
  const navigate = useNavigate();
  const headingId = useId();
  const ratingHintId = useId();
  const retryRef = useRef<HTMLButtonElement>(null);
  const actionRetryRef = useRef<HTMLButtonElement>(null);
  const checkInBtnRef = useRef<HTMLButtonElement>(null);
  const firstStarRef = useRef<HTMLInputElement>(null);
  const signInTriggerRef = useRef<HTMLElement | null>(null);
  const [announcement, setAnnouncement] = useState("");
  const [checkInOpen, setCheckInOpen] = useState(false);
  const [signInPromptOpen, setSignInPromptOpen] = useState(false);
  const [draftStars, setDraftStars] = useState<number | null>(null);
  const [actionError, setActionError] = useState<{
    error: PlaceActivityError;
    retryAction: PendingAction;
    stars?: number;
  } | null>(null);

  const isIneligible = user?.role === "business" || user?.role === "admin";
  const isMember = status === "authenticated" && user?.role === "member";
  const isSignedOut = status === "unauthenticated";
  const accountKey = user?.id ?? "anonymous";

  const activity = usePlaceActivity(httpClient, placeId, {
    enabled: isMember,
    accountKey,
  });

  const saveMutation = useSavePlaceMutation(httpClient, placeId, accountKey);
  const removeMutation = useRemoveSavedPlaceMutation(
    httpClient,
    placeId,
    accountKey,
  );
  const checkInMutation = useCheckInMutation(httpClient, placeId, accountKey);
  const rateMutation = useRatePlaceMutation(httpClient, placeId, accountKey);

  const isBusy =
    saveMutation.isPending ||
    removeMutation.isPending ||
    checkInMutation.isPending ||
    rateMutation.isPending;

  const hasReadError =
    activity.isError &&
    activity.error.kind !== "forbidden" &&
    activity.error.kind !== "unauthenticated";
  useEffect(() => {
    if (hasReadError) {
      retryRef.current?.focus();
    }
  }, [hasReadError]);

  useEffect(() => {
    if (
      isMember &&
      activity.isError &&
      activity.error.kind === "unauthenticated"
    ) {
      setPendingPlaceReturn(placeId);
      void navigate("/signin");
    }
  }, [isMember, activity.isError, activity.error, placeId, navigate]);

  useEffect(() => {
    if (actionError) {
      actionRetryRef.current?.focus();
    }
  }, [actionError]);

  if (isIneligible) {
    return null;
  }

  if (isMember && activity.isError && activity.error.kind === "forbidden") {
    return null;
  }

  if (!isMember && !isSignedOut) {
    return null;
  }

  function openSignInPrompt(trigger: HTMLElement | null) {
    signInTriggerRef.current = trigger;
    setSignInPromptOpen(true);
  }

  function proceedToSignIn() {
    setPendingPlaceReturn(placeId);
    setSignInPromptOpen(false);
    void navigate("/signin");
  }

  const data = activity.data;
  const isSaved = Boolean(data?.savedAt);

  async function runSaveToggle(action: PendingAction, stars?: number) {
    setActionError(null);
    try {
      if (action === "save") {
        await saveMutation.mutateAsync();
        setAnnouncement(
          formatMessage(messages.savedAnnouncement, { place: placeName }),
        );
      } else if (action === "remove") {
        await removeMutation.mutateAsync();
        setAnnouncement(
          formatMessage(messages.removedAnnouncement, { place: placeName }),
        );
      } else if (action === "checkIn") {
        const result = await checkInMutation.mutateAsync();
        setCheckInOpen(false);
        setAnnouncement(
          formatMessage(
            result.newVisit
              ? messages.checkInNewAnnouncement
              : messages.checkInAlreadyAnnouncement,
            { place: placeName },
          ),
        );
        queueMicrotask(() => firstStarRef.current?.focus());
      } else if (action === "rate" && typeof stars === "number") {
        await rateMutation.mutateAsync(stars);
        setDraftStars(null);
        setAnnouncement(
          formatMessage(messages.ratingSavedAnnouncement, {
            n: stars,
            place: placeName,
          }),
        );
      }
    } catch (error) {
      const decoded =
        error instanceof PlaceActivityError
          ? error
          : new PlaceActivityError("network", "Request failed");
      if (decoded.kind === "unauthenticated") {
        setPendingPlaceReturn(placeId);
        void navigate("/signin");
        return;
      }
      setActionError({ error: decoded, retryAction: action, stars });
    }
  }

  const visitSummary =
    !data || data.visitCount === 0 || !data.lastCheckedInAt
      ? messages.activityVisitsZero
      : data.visitCount === 1
        ? formatMessage(messages.activityVisitsOne, {
            date: formatHcmDateTime(data.lastCheckedInAt, locale),
          })
        : formatMessage(messages.activityVisitsMany, {
            n: data.visitCount,
            date: formatHcmDateTime(data.lastCheckedInAt, locale),
          });

  return (
    <section
      aria-labelledby={headingId}
      className={`space-y-4 rounded-[var(--radius-surface)] border-2 border-[var(--route)] bg-[var(--surface)] p-5 ${className}`}
    >
      <h2 id={headingId} className="text-lg font-bold tracking-tight">
        {messages.yourActivityTitle}
      </h2>

      {announcement ? (
        <p role="status" aria-live="polite" className="sr-only">
          {announcement}
        </p>
      ) : null}

      {isSignedOut ? (
        <div className="space-y-3 text-sm">
          <div>
            <Button
              variant="secondary"
              aria-pressed={false}
              className="inline-flex min-h-[44px] min-w-[44px] max-w-full items-center gap-2 text-start"
              onClick={(e) => openSignInPrompt(e.currentTarget)}
            >
              <span aria-hidden="true">☆</span>
              <span>{messages.saveToWantToGo}</span>
            </Button>
          </div>
          <div>
            <Button
              variant="secondary"
              onClick={(e) => openSignInPrompt(e.currentTarget)}
            >
              {messages.checkInButton}
            </Button>
          </div>
          <fieldset className="space-y-2 border-0 p-0">
            <legend className="text-[var(--muted)]">
              {messages.activityRatingLegend}: {messages.activityNotRated}
            </legend>
            <div className="flex flex-wrap items-center gap-2">
              {[1, 2, 3, 4, 5].map((star) => (
                <label
                  key={star}
                  className="inline-flex min-h-[44px] min-w-[44px] cursor-pointer items-center justify-center gap-1 rounded-[var(--radius-control)] border border-[var(--line)] px-2.5 py-1.5"
                >
                  <input
                    type="radio"
                    name={`place-rating-signedout-${placeId}`}
                    value={star}
                    checked={false}
                    aria-label={formatMessage(messages.activityRatingStars, {
                      n: star,
                    })}
                    onChange={(e) => openSignInPrompt(e.currentTarget)}
                  />
                  <span aria-hidden="true">{star} ★</span>
                </label>
              ))}
            </div>
          </fieldset>
          <p className="text-xs text-[var(--muted)]">
            {messages.activityPrivacyNote}
          </p>
        </div>
      ) : activity.isPending ? (
        <p role="status">
          <Spinner label={messages.activityLoading} />
        </p>
      ) : hasReadError ? (
        <div
          role="alert"
          className="space-y-3 rounded-[var(--radius-surface)] border-s-4 border-[var(--error)] bg-[var(--error-surface)] p-3 text-sm text-[var(--text)]"
        >
          <p>{messages.activityErrorCopy}</p>
          <button
            ref={retryRef}
            type="button"
            className="inline-flex min-h-[44px] min-w-[44px] cursor-pointer items-center justify-center gap-2 rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3.5 py-2 font-semibold text-[var(--text)] hover:bg-[var(--soft)]"
            onClick={() => void activity.refetch()}
          >
            {messages.activityRetry}
          </button>
        </div>
      ) : data ? (
        <div className="space-y-3 text-sm">
          {actionError ? (
            <div
              role="alert"
              className="space-y-3 rounded-[var(--radius-surface)] border-s-4 border-[var(--error)] bg-[var(--error-surface)] p-3 text-sm text-[var(--text)]"
            >
              <p>
                {actionError.error.kind === "unavailable"
                  ? messages.activityUnavailableCopy
                  : actionError.error.kind === "checkInRequired"
                    ? messages.ratingCheckInRequiredHint
                    : messages.activityErrorCopy}
              </p>
              {actionError.error.kind !== "checkInRequired" ? (
                <button
                  ref={actionRetryRef}
                  type="button"
                  disabled={isBusy}
                  className="inline-flex min-h-[44px] min-w-[44px] cursor-pointer items-center justify-center gap-2 rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3.5 py-2 font-semibold text-[var(--text)] hover:bg-[var(--soft)] disabled:cursor-not-allowed disabled:opacity-55"
                  onClick={() =>
                    void runSaveToggle(
                      actionError.retryAction,
                      actionError.stars,
                    )
                  }
                >
                  {messages.activityRetry}
                </button>
              ) : null}
            </div>
          ) : null}

          <div>
            <Button
              variant={isSaved ? "primary" : "secondary"}
              aria-pressed={isSaved}
              disabled={isBusy}
              className="inline-flex min-h-[44px] min-w-[44px] max-w-full items-center gap-2 text-start"
              onClick={() => void runSaveToggle(isSaved ? "remove" : "save")}
            >
              <Bookmark
                className="h-4 w-4"
                aria-hidden="true"
                fill={isSaved ? "currentColor" : "none"}
              />
              <span>
                {isSaved ? messages.savedToWantToGo : messages.saveToWantToGo}
              </span>
            </Button>
          </div>

          <p className="text-[var(--muted)]">
            {data.savedAt
              ? formatMessage(messages.activitySavedOn, {
                  date: formatHcmDate(data.savedAt, locale),
                })
              : messages.activityNotSaved}
          </p>

          <div className="space-y-2">
            <p className="font-medium text-[var(--text)]">{visitSummary}</p>
            {data.checkedInToday && data.lastCheckedInAt ? (
              <div>
                <StatusChip
                  label={formatMessage(messages.activityCheckedInTodayAt, {
                    time: formatHcmTime(data.lastCheckedInAt, locale),
                  })}
                />
              </div>
            ) : (
              <div>
                <button
                  ref={checkInBtnRef}
                  type="button"
                  disabled={isBusy}
                  className="inline-flex min-h-[44px] min-w-[44px] cursor-pointer items-center justify-center gap-2 rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3.5 py-2 font-semibold text-[var(--text)] hover:bg-[var(--soft)] disabled:cursor-not-allowed disabled:opacity-55"
                  onClick={() => setCheckInOpen(true)}
                >
                  {messages.checkInButton}
                </button>
              </div>
            )}
          </div>

          <Dialog.Root open={checkInOpen} onOpenChange={setCheckInOpen}>
            <Dialog.Portal>
              <Dialog.Overlay className="fixed inset-0 z-40 bg-black/50" />
              <Dialog.Content
                onCloseAutoFocus={(event) => {
                  event.preventDefault();
                  checkInBtnRef.current?.focus();
                }}
                className="fixed top-1/2 left-1/2 z-50 w-[min(92vw,28rem)] -translate-x-1/2 -translate-y-1/2 space-y-4 rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-6 shadow-lg"
              >
                <div className="flex items-center justify-between gap-3">
                  <Dialog.Title className="text-lg font-bold">
                    {formatMessage(messages.checkInDialogTitle, {
                      place: placeName,
                    })}
                  </Dialog.Title>
                  <Dialog.Close asChild>
                    <button
                      type="button"
                      aria-label={messages.close}
                      className="inline-flex h-9 w-9 shrink-0 cursor-pointer items-center justify-center rounded-full text-[var(--muted)] transition-colors hover:bg-[var(--soft)] hover:text-[var(--text)]"
                    >
                      <X className="h-4 w-4" aria-hidden="true" />
                    </button>
                  </Dialog.Close>
                </div>
                <Dialog.Description className="text-sm text-[var(--muted)]">
                  {messages.checkInDialogBody}
                </Dialog.Description>
                <div className="flex flex-wrap justify-end gap-3">
                  <Dialog.Close asChild>
                    <Button variant="secondary" disabled={isBusy}>
                      {messages.checkInCancel}
                    </Button>
                  </Dialog.Close>
                  <Button
                    variant="primary"
                    disabled={isBusy}
                    onClick={() => void runSaveToggle("checkIn")}
                  >
                    {messages.checkInConfirm}
                  </Button>
                </div>
              </Dialog.Content>
            </Dialog.Portal>
          </Dialog.Root>

          <fieldset className="space-y-2 border-0 p-0">
            <legend className="text-[var(--muted)]">
              {messages.activityRatingLegend}:{" "}
              {data.myRating
                ? formatMessage(messages.activityRatingStars, {
                    n: data.myRating.stars,
                  })
                : messages.activityNotRated}
            </legend>
            <div className="flex flex-wrap items-center gap-2">
              {[1, 2, 3, 4, 5].map((star) => {
                const selected = draftStars ?? data.myRating?.stars ?? null;
                return (
                  <label
                    key={star}
                    className="inline-flex min-h-[44px] min-w-[44px] cursor-pointer items-center justify-center gap-1 rounded-[var(--radius-control)] border border-[var(--line)] px-2.5 py-1.5 has-[:disabled]:cursor-not-allowed has-[:disabled]:opacity-55 has-[:checked]:border-[var(--action)] has-[:checked]:bg-[var(--soft)]"
                  >
                    <input
                      ref={star === 1 ? firstStarRef : undefined}
                      type="radio"
                      className="sr-only"
                      name={`place-rating-${placeId}`}
                      value={star}
                      checked={selected === star}
                      disabled={!data.canRate || isBusy}
                      aria-describedby={
                        !data.canRate ? ratingHintId : undefined
                      }
                      aria-label={formatMessage(messages.activityRatingStars, {
                        n: star,
                      })}
                      onChange={() => setDraftStars(star)}
                    />
                    <span aria-hidden="true">{star} ★</span>
                  </label>
                );
              })}
            </div>
            {!data.canRate ? (
              <p id={ratingHintId} className="text-xs text-[var(--muted)]">
                {messages.ratingCheckInRequiredHint}
              </p>
            ) : null}
            {data.canRate &&
            draftStars !== null &&
            draftStars !== data.myRating?.stars ? (
              <div>
                <Button
                  variant="primary"
                  disabled={isBusy}
                  onClick={() => void runSaveToggle("rate", draftStars)}
                >
                  {messages.saveRatingButton}
                </Button>
              </div>
            ) : null}
          </fieldset>

          <p className="text-xs text-[var(--muted)]">
            {messages.activityPrivacyNote}
          </p>
        </div>
      ) : null}

      <Dialog.Root open={signInPromptOpen} onOpenChange={setSignInPromptOpen}>
        <Dialog.Portal>
          <Dialog.Overlay className="fixed inset-0 z-40 bg-black/50" />
          <Dialog.Content
            onCloseAutoFocus={(event) => {
              event.preventDefault();
              signInTriggerRef.current?.focus();
            }}
            className="fixed top-1/2 left-1/2 z-50 w-[min(92vw,28rem)] -translate-x-1/2 -translate-y-1/2 space-y-4 rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-6 shadow-lg"
          >
            <div className="flex items-start justify-between gap-3">
              <Dialog.Title className="text-lg font-bold">
                {messages.signInPromptTitle}
              </Dialog.Title>
              <Dialog.Close asChild>
                <Button variant="secondary" aria-label={messages.close}>
                  ×
                </Button>
              </Dialog.Close>
            </div>
            <Dialog.Description className="text-sm text-[var(--muted)]">
              {messages.signInPromptBody}
            </Dialog.Description>
            <div className="flex flex-wrap justify-end gap-3">
              <Dialog.Close asChild>
                <Button variant="secondary">
                  {messages.signInPromptCancel}
                </Button>
              </Dialog.Close>
              <Button variant="primary" onClick={proceedToSignIn}>
                {messages.signInPromptConfirm}
              </Button>
            </div>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </section>
  );
}
