import type { PromotionState } from "../api/publishingSchemas";

const STATE_CLASSES: Record<PromotionState, string> = {
  pending_review:
    "border border-amber-700/30 bg-amber-100 text-amber-950 dark:border-amber-400/40 dark:bg-amber-950/70 dark:text-amber-100",
  published:
    "border border-emerald-700/30 bg-emerald-100 text-emerald-950 dark:border-emerald-400/40 dark:bg-emerald-950/70 dark:text-emerald-100",
  rejected:
    "border border-rose-700/30 bg-rose-100 text-rose-950 dark:border-rose-400/40 dark:bg-rose-950/70 dark:text-rose-100",
  withdrawn: "border border-[var(--line)] bg-[var(--soft)] text-[var(--text)]",
  removed:
    "border border-rose-700/30 bg-rose-100 text-rose-950 dark:border-rose-400/40 dark:bg-rose-950/70 dark:text-rose-100",
};

export interface PromotionStatusChipProps {
  state: PromotionState;
  label: string;
}

export function PromotionStatusChip({
  state,
  label,
}: PromotionStatusChipProps) {
  return (
    <span
      className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-semibold ${STATE_CLASSES[state]}`}
    >
      {label}
    </span>
  );
}
