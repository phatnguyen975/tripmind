import { useEffect } from "react";
import { Navigate, useNavigate } from "react-router";
import { useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import { getAccountMessages } from "../locales/messages";
import {
  clearGoogleContinuation,
  getGoogleContinuation,
  setGoogleLinkingActive,
} from "../model/googleContinuationStore";

export function GoogleLinkPage() {
  const { locale } = useLocale();
  const msg = getAccountMessages(locale);
  const navigate = useNavigate();

  const continuation = getGoogleContinuation("linking");

  useEffect(() => {
    document.title = `${msg.googleLinkTitle} · TripMind`;
  }, [msg.googleLinkTitle]);

  if (!continuation) {
    return <Navigate to="/signin" replace />;
  }

  return (
    <div className="grid gap-5">
      <div className="rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--soft)] p-3.5 text-sm text-[var(--text)]">
        <p>{msg.googleLinkCopy}</p>
      </div>

      <div className="grid gap-2.5">
        <Button
          type="button"
          variant="primary"
          onClick={() => {
            setGoogleLinkingActive(true);
            navigate("/signin");
          }}
          className="w-full"
        >
          {msg.googleLinkAction}
        </Button>

        <Button
          type="button"
          variant="secondary"
          onClick={() => {
            clearGoogleContinuation();
            navigate("/signin", { replace: true });
          }}
          className="w-full"
        >
          {msg.googleLinkCancel}
        </Button>
      </div>
    </div>
  );
}
