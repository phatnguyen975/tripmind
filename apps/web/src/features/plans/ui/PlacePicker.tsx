import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Dialog } from "radix-ui";
import { useEffect, useId, useRef, useState } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, FeedbackBanner, inputBaseClasses } from "@/shared/ui";
import {
  plansQueryKeys,
  searchPlannerPlaces,
  startingPlaceName,
  type PickerPlace,
} from "../api/plansApi";
import { plansMessages } from "../locales/messages";

const SEARCH_DELAY_MS = 200;

/** Why a choice wrote nothing; the picker stays open to choose again. */
export type PickNotice =
  | "placeGone"
  | "dateFull"
  | "writeRejected"
  | "writeUnavailable"
  | "writeError";

interface Props {
  client: HttpClient;
  /** The dialog's heading: adding to a date or changing a stop's place. */
  title: string;
  /** The control that opened the picker, focused again when it closes. */
  openerFocusKey: string;
  /**
   * Starts the write for the chosen place, or explains why nothing was
   * written. Once a write starts, the planner moves focus.
   */
  onPick: (place: PickerPlace) => Promise<PickNotice | null>;
  onClose: () => void;
}

/**
 * The place picker: a modal dialog that searches the active release as the
 * user types. The planner renders it only while it is open.
 */
export function PlacePicker({
  client,
  title,
  openerFocusKey,
  onPick,
  onClose,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const hintId = useId();
  const search = useRef<HTMLInputElement>(null);
  const [text, setText] = useState("");
  const [query, setQuery] = useState("");
  const [choosing, setChoosing] = useState(false);
  const [notice, setNotice] = useState<PickNotice | null>(null);
  // Set when a choice starts a write: the planner then moves focus.
  const picked = useRef(false);

  useEffect(() => {
    const timer = window.setTimeout(
      () => setQuery(text.trim()),
      SEARCH_DELAY_MS,
    );
    return () => window.clearTimeout(timer);
  }, [text]);

  const places = useQuery({
    queryKey: plansQueryKeys.placeSearch(query, locale),
    queryFn: ({ signal }) => searchPlannerPlaces(client, query, locale, signal),
    placeholderData: keepPreviousData,
    retry: false,
  });

  const choose = async (place: PickerPlace) => {
    if (choosing) return;
    setChoosing(true);
    setNotice(null);
    const result = await onPick(place);
    if (result === null) {
      picked.current = true;
      onClose();
      return;
    }
    setChoosing(false);
    setNotice(result);
  };

  const items = places.data ?? [];
  const status = places.isError
    ? ""
    : places.data === undefined
      ? copy.combobox.searching
      : items.length === 0
        ? copy.noMatches
        : copy.placesFound.replace("{count}", String(items.length));

  return (
    <Dialog.Root
      open
      onOpenChange={(open) => {
        if (!open && !choosing) onClose();
      }}
    >
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/50" />
        <Dialog.Content
          aria-describedby={undefined}
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            search.current?.focus();
          }}
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            if (picked.current) return;
            document
              .querySelector<HTMLElement>(
                `[data-focus-key="${openerFocusKey}"]`,
              )
              ?.focus();
          }}
          onEscapeKeyDown={(event) => {
            if (choosing) event.preventDefault();
          }}
          className="fixed top-1/2 left-1/2 z-50 flex max-h-[calc(100dvh-2rem)] w-[min(36rem,calc(100vw-2rem))] -translate-x-1/2 -translate-y-1/2 flex-col gap-4 overflow-y-auto rounded-[var(--radius-surface)] bg-[var(--surface)] p-6 text-[var(--text)] shadow-[var(--overlay-shadow)]"
        >
          <div className="flex items-start justify-between gap-3">
            <Dialog.Title className="text-xl font-bold">{title}</Dialog.Title>
            <Dialog.Close asChild>
              <Button
                aria-label={copy.close}
                variant="ghost"
                disabled={choosing}
              >
                ×
              </Button>
            </Dialog.Close>
          </div>
          <div className="grid gap-1.5">
            <label htmlFor="picker-search" className="text-sm font-semibold">
              {copy.search}
            </label>
            <input
              ref={search}
              id="picker-search"
              type="search"
              autoComplete="off"
              maxLength={100}
              aria-describedby={hintId}
              value={text}
              onChange={(event) => setText(event.target.value)}
              className={inputBaseClasses}
            />
            <p id={hintId} className="text-sm text-[var(--muted)]">
              {copy.searchHint}
            </p>
          </div>
          {notice && <FeedbackBanner tone="error" message={copy[notice]} />}
          {places.isError && (
            <FeedbackBanner
              tone="error"
              message={copy.placesUnavailable}
              action={
                <Button onClick={() => void places.refetch()}>
                  {copy.tryAgain}
                </Button>
              }
            />
          )}
          {/* The planner's live region is hidden while the dialog is open. */}
          <p role="status" className="sr-only">
            {status}
          </p>
          {items.length > 0 && (
            <ul className="space-y-2">
              {items.map((place) => (
                <li key={place.id}>
                  <button
                    type="button"
                    // Not disabled, so the chosen place keeps focus while
                    // its details load and after a notice.
                    aria-disabled={choosing}
                    onClick={() => void choose(place)}
                    className="flex min-h-11 w-full cursor-pointer flex-col items-start rounded-[var(--radius-control)] border border-[var(--line)] px-3.5 py-2 text-start hover:bg-[var(--soft)] aria-disabled:cursor-not-allowed aria-disabled:opacity-55"
                  >
                    <span className="font-semibold">
                      {startingPlaceName(place, locale)}
                      <span className="sr-only">, </span>
                    </span>
                    <span className="text-sm text-[var(--muted)]">
                      {place.district}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          )}
          {places.data !== undefined && items.length === 0 && (
            <p className="text-[var(--muted)]">{copy.noMatches}</p>
          )}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
