import { Button, Spinner } from "@/shared/ui";

export interface GoogleAuthSectionProps {
  orLabel: string;
  buttonLabel: string;
  loadingLabel: string;
  isPending: boolean;
  disabled?: boolean;
  onContinueWithGoogle: () => void;
}

export function GoogleAuthSection({
  orLabel,
  buttonLabel,
  loadingLabel,
  isPending,
  disabled = false,
  onContinueWithGoogle,
}: GoogleAuthSectionProps) {
  return (
    <div className="grid gap-4">
      <div className="flex items-center gap-3 text-xs font-medium tracking-wide text-[var(--muted)] uppercase">
        <span className="h-px flex-1 bg-[var(--line)]" aria-hidden="true" />
        <span>{orLabel}</span>
        <span className="h-px flex-1 bg-[var(--line)]" aria-hidden="true" />
      </div>

      <Button
        type="button"
        variant="secondary"
        disabled={isPending || disabled}
        onClick={onContinueWithGoogle}
        className="w-full"
      >
        {isPending ? (
          <Spinner label={loadingLabel} />
        ) : (
          <>
            <svg
              aria-hidden="true"
              viewBox="0 0 48 48"
              className="h-4 w-4 shrink-0"
            >
              <path
                fill="#4285F4"
                d="M43.6 24.5c0-1.4-.1-2.8-.4-4.1H24v7.8h11a9.4 9.4 0 0 1-4.1 6.2v5h6.6c3.9-3.6 6.1-8.9 6.1-14.9z"
              />
              <path
                fill="#34A853"
                d="M24 44c5.5 0 10.1-1.8 13.5-4.9l-6.6-5c-1.8 1.2-4.2 1.9-6.9 1.9-5.3 0-9.8-3.6-11.4-8.4H5.8v5.2A20 20 0 0 0 24 44z"
              />
              <path
                fill="#FBBC05"
                d="M12.6 27.6a12 12 0 0 1 0-7.2v-5.2H5.8a20 20 0 0 0 0 17.6z"
              />
              <path
                fill="#EA4335"
                d="M24 12c3 0 5.7 1 7.8 3l5.8-5.8A19.3 19.3 0 0 0 24 4 20 20 0 0 0 5.8 15.2l6.8 5.2C14.2 15.6 18.7 12 24 12z"
              />
            </svg>
            <span>{buttonLabel}</span>
          </>
        )}
      </Button>
    </div>
  );
}
