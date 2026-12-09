import { useEffect, useRef, useState } from "react";
import { useLocation } from "react-router";

/**
 * Sets the browser title and, after an in-app navigation, moves focus to the
 * page heading. The first page load keeps focus at the document start so the
 * skip link comes first.
 *
 * Pass `ready: false` while the heading is not rendered yet, such as during
 * a page's first read; focus moves once it is.
 */
export function usePageHeading(title: string, ready = true) {
  const heading = useRef<HTMLHeadingElement>(null);
  const { key } = useLocation();
  // The router gives the initial entry the key "default". Only arriving on
  // the page counts, so later changes within it keep focus where it is.
  const [navigated] = useState(() => key !== "default");
  const focused = useRef(false);
  useEffect(() => {
    document.title = `${title} · TripMind`;
  }, [title]);
  useEffect(() => {
    if (!navigated || !ready || focused.current) return;
    focused.current = true;
    heading.current?.focus();
  }, [navigated, ready]);
  return heading;
}
