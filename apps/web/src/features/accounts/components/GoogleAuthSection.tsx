import {
  GoogleAuthButton,
  type GoogleAuthButtonProps,
} from "./GoogleAuthButton";

interface GoogleAuthSectionProps extends GoogleAuthButtonProps {
  orLabel: string;
}

export function GoogleAuthSection({
  orLabel,
  ...buttonProps
}: GoogleAuthSectionProps) {
  return (
    <div className="grid min-w-0 gap-4">
      <div className="flex items-center gap-3 text-xs font-medium tracking-wide text-[var(--muted)] uppercase">
        <span className="h-px flex-1 bg-[var(--line)]" aria-hidden="true" />
        <span>{orLabel}</span>
        <span className="h-px flex-1 bg-[var(--line)]" aria-hidden="true" />
      </div>

      <GoogleAuthButton {...buttonProps} />
    </div>
  );
}
