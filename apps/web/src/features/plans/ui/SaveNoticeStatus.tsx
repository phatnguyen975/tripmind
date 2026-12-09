import { useEffect, useState } from "react";
import { useLocale } from "@/shared/i18n";
import { plansMessages } from "../locales/messages";

/**
 * The one-time confirmation after a Save, in a polite status region. The
 * region is mounted first and written shortly after, because screen readers
 * often skip a live region that is inserted with its text.
 */
export function SaveNoticeStatus({ groupName }: { groupName: string | null }) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const message =
    groupName === null
      ? copy.saveNotice
      : copy.saveNoticeGroup.replace("{name}", groupName);
  const [shown, setShown] = useState(false);
  useEffect(() => {
    const timer = window.setTimeout(() => setShown(true), 100);
    return () => window.clearTimeout(timer);
  }, []);
  return (
    <div role="status">
      {shown && (
        <p className="rounded-[var(--radius-control)] border-s-4 border-[var(--success)] bg-[var(--success-surface)] p-3 font-semibold text-[var(--success)]">
          {message}
        </p>
      )}
    </div>
  );
}
