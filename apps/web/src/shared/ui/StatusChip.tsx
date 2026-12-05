import type { ReactNode } from "react";

export type StatusTone = "neutral" | "pending" | "success" | "error";

const toneClasses: Record<StatusTone, string> = {
  neutral: "border-[var(--line)] bg-[var(--soft)] text-[var(--text)]",
  pending:
    "border-[var(--pending)] bg-[var(--pending-surface)] text-[var(--pending)]",
  success:
    "border-[var(--success)] bg-[var(--success-surface)] text-[var(--success)]",
  error: "border-[var(--error)] bg-[var(--error-surface)] text-[var(--error)]",
};

export function StatusChip({
  label,
  tone = "neutral",
}: {
  label: ReactNode;
  tone?: StatusTone;
}) {
  return (
    <span
      className={`inline-block rounded-[var(--radius-pill)] border px-2.5 py-0.5 text-sm font-bold ${toneClasses[tone]}`}
    >
      {label}
    </span>
  );
}
