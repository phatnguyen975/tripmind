import { useEffect, useRef } from "react";
import { Link } from "react-router";
import { Button, FeedbackBanner } from "@/shared/ui";
import type { PlaceMessages } from "../locales/messages";

export interface PlaceLoadNoticeProps {
  messages: PlaceMessages;
  onReload: () => void;
}

/**
 * The page of a place whose code could not be loaded. The application shell
 * stays in place, the notice is announced and its heading takes focus, and the
 * traveler can load the page again or go to Discover.
 */
export function PlaceLoadNotice({ messages, onReload }: PlaceLoadNoticeProps) {
  const headingRef = useRef<HTMLHeadingElement>(null);
  const title = messages.detailsErrorTitle;

  useEffect(() => {
    headingRef.current?.focus();
    document.title = `${title} · TripMind`;
  }, [title]);

  return (
    <div className="mx-auto w-full max-w-[44rem] space-y-3 self-start">
      <h1 ref={headingRef} tabIndex={-1} className="text-xl font-bold">
        {title}
      </h1>
      <FeedbackBanner
        tone="error"
        message={messages.detailsErrorCopy}
        action={
          <>
            <Button onClick={onReload}>{messages.retry}</Button>
            <Link to="/places" className="ms-3 inline-block py-3">
              {messages.backToDiscover}
            </Link>
          </>
        }
      />
    </div>
  );
}
