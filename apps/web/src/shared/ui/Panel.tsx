import type { HTMLAttributes } from "react";

export function Panel({
  className = "",
  children,
  ...props
}: HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={`min-w-0 rounded-[var(--radius-surface)] border border-[var(--line)]/40 bg-[var(--surface)] p-5 sm:p-7 ${className}`}
      {...props}
    >
      {children}
    </div>
  );
}
