import { SlidersHorizontal, X } from "lucide-react";
import { Dialog } from "radix-ui";
import { useState, type FormEvent, type ReactNode } from "react";
import type { SupportedLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import { formatMessage, type PlaceMessages } from "../locales/messages";
import {
  activeFilterCount,
  withoutFilters,
  type DiscoveryQuery,
} from "../model/discoveryQuery";
import type { PlaceFilterOptions } from "../model/placeSchema";
import { FilterForm } from "./FilterForm";

export interface FilterDialogProps {
  query: DiscoveryQuery;
  options: PlaceFilterOptions | undefined;
  /** Shown in place of the controls while the options are not available. */
  fallback: ReactNode;
  messages: PlaceMessages;
  locale: SupportedLocale;
  onApply: (next: DiscoveryQuery) => void;
}

/**
 * Narrow layouts: the filters open in a modal dialog and change the results
 * only when applied.
 */
export function FilterDialog({
  query,
  options,
  fallback,
  messages,
  locale,
  onApply,
}: FilterDialogProps) {
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState(query);
  const count = activeFilterCount(query);

  const handleOpenChange = (next: boolean) => {
    if (next) setDraft(query);
    setOpen(next);
  };

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setOpen(false);
    onApply(draft);
  };

  return (
    <Dialog.Root open={open} onOpenChange={handleOpenChange}>
      <Dialog.Trigger asChild>
        <Button>
          <SlidersHorizontal size={18} aria-hidden="true" />
          <span>
            {count > 0
              ? formatMessage(messages.filtersCount, { n: count })
              : messages.filters}
          </span>
        </Button>
      </Dialog.Trigger>

      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-black/50" />
        <Dialog.Content
          aria-describedby={undefined}
          className="fixed inset-0 z-50 mx-auto flex max-w-[40rem] flex-col bg-[var(--surface)] text-[var(--text)] shadow-[var(--overlay-shadow)] sm:inset-y-4 sm:rounded-[var(--radius-surface)] sm:border sm:border-[var(--line)]"
        >
          <form
            onSubmit={handleSubmit}
            className="flex min-h-0 flex-1 flex-col"
          >
            <div className="flex items-center justify-between gap-2 border-b border-[var(--line)]/50 px-4 py-2">
              <Dialog.Title className="text-lg font-bold">
                {messages.filtersDialogTitle}
              </Dialog.Title>
              <Dialog.Close asChild>
                <button
                  type="button"
                  aria-label={messages.close}
                  className="inline-flex h-11 w-11 cursor-pointer items-center justify-center rounded-full hover:bg-[var(--soft)]"
                >
                  <X size={20} aria-hidden="true" />
                </button>
              </Dialog.Close>
            </div>

            <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4">
              {options ? (
                <FilterForm
                  idPrefix="dialog-filter"
                  values={draft}
                  options={options}
                  messages={messages}
                  locale={locale}
                  commitTimeOn="change"
                  onChange={setDraft}
                />
              ) : (
                fallback
              )}
            </div>

            <div className="flex flex-wrap justify-end gap-2 border-t border-[var(--line)]/50 px-4 py-3">
              <Button onClick={() => setDraft(withoutFilters(draft))}>
                {messages.clearFilters}
              </Button>
              <Button type="submit" variant="primary">
                {messages.apply}
              </Button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
