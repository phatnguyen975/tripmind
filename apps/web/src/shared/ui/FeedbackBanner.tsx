import type { ReactNode } from "react";
import { Spinner } from "./Spinner";

export type FeedbackTone = "info" | "success" | "error" | "loading";

export interface FeedbackBannerProps {
  tone?: FeedbackTone;
  /** Names the matter above its explanation. */
  title?: string;
  message?: string | null;
  action?: ReactNode;
  className?: string;
}

const toneClasses: Record<FeedbackTone, string> = {
  info: "border-[var(--route)] bg-[var(--soft)] text-[var(--text)]",
  loading: "border-[var(--route)] bg-[var(--soft)] text-[var(--text)]",
  success:
    "border-[var(--success)] bg-[var(--success-surface)] text-[var(--success)]",
  error: "border-[var(--error)] bg-[var(--error-surface)] text-[var(--error)]",
};

/**
 * Contextual feedback banner for loading, info, success, and error states.
 */
export function FeedbackBanner({
  tone = "info",
  title,
  message,
  action,
  className = "",
}: FeedbackBannerProps) {
  if (!message) return null;

  return (
    <div
      role={tone === "error" ? "alert" : "status"}
      className={`flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius-control)] border-s-4 p-3 text-sm font-medium ${toneClasses[tone]} ${className}`}
    >
      <div className="flex items-center gap-2">
        {tone === "loading" ? <Spinner /> : null}
        <span>
          {title && <strong className="block">{title}</strong>}
          {message}
        </span>
      </div>
      {action ? <div>{action}</div> : null}
    </div>
  );
}
