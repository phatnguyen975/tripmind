import { useEffect, useState } from "react";

export interface Announcement {
  id: number;
  message: string;
}

// Screen readers often skip a live region inserted with its text, so the
// region stays mounted and each announcement is written shortly after render.
export function LiveAnnouncer({
  announcement,
  testId,
}: {
  announcement: Announcement | null;
  testId?: string;
}) {
  const [shown, setShown] = useState<Announcement | null>(null);
  useEffect(() => {
    if (!announcement) return;
    const timer = window.setTimeout(() => setShown(announcement), 100);
    return () => window.clearTimeout(timer);
  }, [announcement]);
  return (
    <div
      data-testid={testId}
      className="sr-only"
      aria-live="polite"
      aria-atomic="true"
    >
      {shown && <span key={shown.id}>{shown.message}</span>}
    </div>
  );
}
