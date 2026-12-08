import { useEffect, useRef, useState } from "react";
import { useLocation } from "react-router";

/**
 * Sets the browser title and, after an in-app navigation, moves focus to the
 * page heading. The first page load keeps focus at the document start so the
 * skip link comes first.
 */
export function usePageHeading(title: string) {
  const heading = useRef<HTMLHeadingElement>(null);
  const { key } = useLocation();
  // The router gives the initial entry the key "default". Only arriving on
  // the page counts: switching its tabs keeps focus on the chosen tab.
  const [navigated] = useState(() => key !== "default");
  useEffect(() => {
    document.title = `${title} · TripMind`;
  }, [title]);
  useEffect(() => {
    if (navigated) heading.current?.focus();
  }, [navigated]);
  return heading;
}
