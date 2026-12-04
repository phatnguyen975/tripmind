import { Button } from "@/shared/ui";
import type { PlaceMessages } from "../locales/messages";

export interface NoResultsProps {
  messages: PlaceMessages;
  /** Offer to clear when a keyword or filter is active. */
  canClear: boolean;
  onClear: () => void;
}

export function NoResults({ messages, canClear, onClear }: NoResultsProps) {
  return (
    <div className="space-y-2 rounded-[var(--radius-surface)] border border-[var(--line)]/60 bg-[var(--surface)] p-6 text-center">
      <h3 className="text-lg font-bold">{messages.emptyTitle}</h3>
      <p className="text-[var(--muted)]">{messages.emptyCopy}</p>
      {canClear ? (
        <Button onClick={onClear}>{messages.clearFilters}</Button>
      ) : null}
    </div>
  );
}
