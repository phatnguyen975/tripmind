import { useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import defaultPlaceImage from "../assets/default-place.svg";
import {
  useRemoveSavedPlaceFromListMutation,
  useSavedPlaces,
} from "../api/placeActivityApi";
import { formatMessage, getPlaceMessages } from "../locales/messages";
import { formatHcmDate } from "../model/placeActivityPresentation";
import type { SavedPlaceItem } from "../model/placeActivitySchema";
import { placeDisplayName, placeTypeLabel } from "../model/placePresentation";

export interface WantToGoTabProps {
  httpClient: HttpClient;
  accountKey: string;
  onUnauthenticated: () => void;
}

export function WantToGoTab({
  httpClient,
  accountKey,
  onUnauthenticated,
}: WantToGoTabProps) {
  const { locale } = useLocale();
  const messages = getPlaceMessages(locale);
  const [announcement, setAnnouncement] = useState("");
  const [removeError, setRemoveError] = useState<string | null>(null);
  const retryButtonRef = useRef<HTMLButtonElement>(null);
  const cardLinkRefs = useRef<
    Array<HTMLAnchorElement | HTMLSpanElement | null>
  >([]);
  const removeButtonRefs = useRef<Array<HTMLButtonElement | null>>([]);
  const pendingFocusIndexRef = useRef<number | null>(null);
  const pendingRemoveFocusIndexRef = useRef<number | null>(null);

  const query = useSavedPlaces(httpClient, {
    enabled: accountKey.length > 0,
    accountKey,
  });
  const removeMutation = useRemoveSavedPlaceFromListMutation(
    httpClient,
    accountKey,
  );

  const items: SavedPlaceItem[] =
    query.data?.pages.flatMap((page) => page.items) ?? [];

  useEffect(() => {
    if (query.error?.kind === "unauthenticated") {
      onUnauthenticated();
    }
  }, [onUnauthenticated, query.error]);

  useEffect(() => {
    if (query.isError && query.error.kind !== "unauthenticated") {
      retryButtonRef.current?.focus();
    }
  }, [query.isError, query.error]);

  useEffect(() => {
    if (pendingFocusIndexRef.current !== null) {
      const target = cardLinkRefs.current[pendingFocusIndexRef.current];
      if (target) {
        target.focus();
        pendingFocusIndexRef.current = null;
      }
    }
  }, [items.length]);

  useEffect(() => {
    if (pendingRemoveFocusIndexRef.current !== null) {
      const idx = pendingRemoveFocusIndexRef.current;
      pendingRemoveFocusIndexRef.current = null;
      const target =
        removeButtonRefs.current[idx] ??
        removeButtonRefs.current[idx - 1] ??
        null;
      target?.focus();
    }
  }, [items.length]);

  if (query.isPending) {
    return (
      <p role="status" className="text-sm text-[var(--muted)]">
        {messages.loading}
      </p>
    );
  }

  if (query.isError) {
    return (
      <div
        role="alert"
        className="rounded-[var(--radius-surface)] border border-[var(--line)]/50 bg-[var(--surface)] p-4"
      >
        <p className="text-sm font-medium text-[var(--text)]">
          {messages.myPlacesLoadError}
        </p>
        <button
          ref={retryButtonRef}
          type="button"
          onClick={() => {
            if (query.error.kind === "invalidInput") {
              void query.refetch();
            } else {
              void query.refetch();
            }
          }}
          className="mt-3 inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] bg-[var(--route)] px-4 py-2 text-sm font-semibold text-white hover:opacity-90"
        >
          {messages.activityRetry}
        </button>
      </div>
    );
  }

  if (items.length === 0) {
    return (
      <section className="rounded-[var(--radius-surface)] border border-[var(--line)]/50 bg-[var(--surface)] p-6">
        <h2 className="text-xl font-bold text-[var(--text)]">
          {messages.myPlacesEmptySavedTitle}
        </h2>
        <p className="mt-2 text-sm text-[var(--muted)]">
          {messages.myPlacesEmptySavedBody}
        </p>
        <div className="mt-5">
          <Link
            to="/places"
            className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] bg-[var(--route)] px-4 py-2 text-sm font-semibold text-white no-underline hover:opacity-90"
          >
            {messages.myPlacesDiscoverCta}
          </Link>
        </div>
      </section>
    );
  }

  const handleShowMore = () => {
    const firstNewIndex = items.length;
    pendingFocusIndexRef.current = firstNewIndex;
    void query.fetchNextPage();
  };

  const handleRemove = async (item: SavedPlaceItem, index: number) => {
    setRemoveError(null);
    try {
      await removeMutation.mutateAsync(item.id);
      const name = placeDisplayName(item, locale);
      pendingRemoveFocusIndexRef.current = index;
      setAnnouncement(
        formatMessage(messages.removedAnnouncement, { place: name }),
      );
    } catch (error) {
      if (
        error &&
        typeof error === "object" &&
        "kind" in error &&
        error.kind === "unauthenticated"
      ) {
        onUnauthenticated();
        return;
      }
      setRemoveError(messages.myPlacesLoadError);
    }
  };

  const allUnavailable = items.every((item) => !item.available);

  return (
    <div>
      <div aria-live="polite" className="sr-only">
        {announcement}
      </div>

      {allUnavailable ? (
        <p
          role="status"
          className="mb-4 rounded-[var(--radius-surface)] border border-[var(--line)]/50 bg-[var(--surface)] p-3 text-sm text-[var(--text)]"
        >
          {messages.myPlacesNoActiveReleaseNotice}
        </p>
      ) : null}

      {removeError ? (
        <div
          role="alert"
          className="mb-4 rounded-[var(--radius-surface)] border border-[var(--line)]/50 bg-[var(--surface)] p-3 text-sm text-[var(--text)]"
        >
          {removeError}
        </div>
      ) : null}

      <ul className="grid grid-cols-1 gap-4 min-[520px]:grid-cols-2 min-[1200px]:grid-cols-3">
        {items.map((item, index) => {
          const name = placeDisplayName(item, locale);
          const typeLabel = placeTypeLabel(item.type, locale);
          const imageUrl = item.primaryImage?.url ?? defaultPlaceImage;

          return (
            <li
              key={item.id}
              className="flex flex-col overflow-hidden rounded-[var(--radius-surface)] border border-[var(--line)]/50 bg-[var(--surface)]"
            >
              <img src={imageUrl} alt="" className="h-44 w-full object-cover" />
              <div className="flex flex-1 flex-col gap-2 p-4">
                {item.available ? (
                  <Link
                    ref={(el) => {
                      cardLinkRefs.current[index] = el;
                    }}
                    to={`/places/${item.id}`}
                    className="text-base font-bold text-[var(--text)] no-underline hover:underline"
                  >
                    {name}
                  </Link>
                ) : (
                  <span
                    ref={(el) => {
                      cardLinkRefs.current[index] = el;
                    }}
                    tabIndex={-1}
                    className="text-base font-bold text-[var(--text)]"
                  >
                    {name}
                  </span>
                )}

                <p className="text-sm text-[var(--muted)]">
                  {typeLabel} · {item.district}
                </p>

                {!item.available ? (
                  <span className="inline-flex w-fit items-center rounded-full bg-[var(--soft)] px-2.5 py-0.5 text-xs font-semibold text-[var(--muted)]">
                    {messages.myPlacesNoLongerAvailable}
                  </span>
                ) : null}

                <div className="mt-auto flex items-center justify-between gap-2 pt-2">
                  <span className="text-xs text-[var(--muted)]">
                    {formatMessage(messages.activitySavedOn, {
                      date: formatHcmDate(item.savedAt, locale),
                    })}
                  </span>

                  <button
                    ref={(el) => {
                      removeButtonRefs.current[index] = el;
                    }}
                    type="button"
                    disabled={removeMutation.isPending}
                    onClick={() => void handleRemove(item, index)}
                    className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] border border-[var(--line)] px-3 py-1.5 text-sm font-semibold text-[var(--text)] hover:bg-[var(--soft)] disabled:opacity-50"
                  >
                    {messages.myPlacesRemove}
                    <span className="sr-only">: {name}</span>
                  </button>
                </div>
              </div>
            </li>
          );
        })}
      </ul>

      {query.hasNextPage ? (
        <div className="mt-6 flex justify-center">
          <button
            type="button"
            disabled={query.isFetchingNextPage}
            onClick={handleShowMore}
            className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-5 py-2 text-sm font-semibold text-[var(--text)] hover:bg-[var(--soft)] disabled:opacity-50"
          >
            {messages.myPlacesShowMore}
          </button>
        </div>
      ) : (
        <p className="mt-6 text-center text-sm text-[var(--muted)]">
          {messages.myPlacesAllShown}
        </p>
      )}
    </div>
  );
}
