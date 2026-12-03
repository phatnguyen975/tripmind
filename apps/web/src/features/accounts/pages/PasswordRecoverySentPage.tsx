import { useEffect } from "react";
import { Link } from "react-router";
import { useLocale } from "@/shared/i18n";
import { FeedbackBanner } from "@/shared/ui";
import { getAccountMessages } from "../locales/messages";

/**
 * Uniform recovery acknowledgement. The surrounding page owns the shared
 * message, so this view never names the submitted address or claims that an
 * email was delivered.
 */
export function PasswordRecoverySentPage() {
  const { locale } = useLocale();
  const msg = getAccountMessages(locale);

  useEffect(() => {
    document.title = `${msg.recoveryAckTitle} · TripMind`;
  }, [msg.recoveryAckTitle]);

  return (
    <div className="grid gap-5">
      <FeedbackBanner tone="info" message={msg.recoveryAckMessage} />
      <p className="text-sm text-[var(--muted)]">{msg.recoveryAckNext}</p>

      <div className="grid gap-3">
        <Link
          to="/forgot-password"
          className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] border border-[var(--action)] px-4 py-2 text-center font-semibold text-[var(--action)] underline-offset-4 hover:bg-[var(--soft)]"
        >
          {msg.recoverySendAnother}
        </Link>
        <Link
          to="/signin"
          className="text-center text-sm font-semibold text-[var(--route)] underline-offset-4 hover:underline"
        >
          {msg.recoveryBackToSignIn}
        </Link>
      </div>
    </div>
  );
}
