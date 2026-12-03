import type { ButtonHTMLAttributes } from "react";

export type ButtonVariant = "primary" | "secondary" | "ghost" | "destructive";

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
}

const variantClasses: Record<ButtonVariant, string> = {
  primary:
    "border-[var(--action)] bg-[var(--action)] text-[var(--on-action)] hover:brightness-90",
  secondary:
    "border-[var(--line)] bg-[var(--surface)] text-[var(--text)] hover:bg-[var(--soft)]",
  ghost:
    "border-transparent bg-transparent text-[var(--text)] hover:bg-[var(--soft)]",
  destructive:
    "border-[var(--error)] bg-[var(--surface)] text-[var(--error)] hover:bg-[var(--error-surface)]",
};

/**
 * Accessible button primitive enforcing 44x44 CSS px minimum target size.
 */
export function Button({
  variant = "secondary",
  type = "button",
  className = "",
  children,
  ...props
}: ButtonProps) {
  return (
    <button
      type={type}
      className={`inline-flex min-h-[44px] min-w-[44px] cursor-pointer items-center justify-center gap-2 rounded-[var(--radius-control)] border px-3.5 py-2 font-semibold transition-all duration-[var(--motion)] active:enabled:shadow-[inset_0_0_0_2px_currentColor] disabled:cursor-not-allowed disabled:opacity-55 ${variantClasses[variant]} ${className}`}
      {...props}
    >
      {children}
    </button>
  );
}
