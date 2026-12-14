import type { ReactNode, Ref } from "react";
import { Spinner } from "./Spinner";

export type FeedbackTone = "info" | "success" | "error" | "loading";

export interface FeedbackBannerProps {
  tone?: FeedbackTone;
  /** Names the matter above its explanation. */
  title?: string;
  message?: ReactNode;
  action?: ReactNode;
  className?: string;
  /** The element with the role, so that a caller can move focus to it. */
  ref?: Ref<HTMLDivElement>;
  tabIndex?: number;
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
  ref,
  tabIndex,
}: FeedbackBannerProps) {
  if (!message) return null;

  return (
    <div
      ref={ref}
      tabIndex={tabIndex}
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
