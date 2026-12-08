import { useEffect, useRef } from "react";
import { useLocation } from "react-router";

/**
 * Sets the browser title and, after an in-app navigation, moves focus to the
 * page heading. The first page load keeps focus at the document start so the
 * skip link comes first.
 */
export function usePageHeading(title: string) {
  const heading = useRef<HTMLHeadingElement>(null);
  const { key } = useLocation();
  useEffect(() => {
    document.title = `${title} · TripMind`;
  }, [title]);
  useEffect(() => {
    // The router gives the initial entry the key "default".
    if (key !== "default") heading.current?.focus();
  }, [key]);
  return heading;
}
