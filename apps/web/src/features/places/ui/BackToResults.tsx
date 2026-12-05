import { Link } from "react-router";
import type { PlaceMessages } from "../locales/messages";
import type { DiscoverReturn } from "../model/discoverOrigin";

export interface BackToResultsProps {
  to: { pathname: string; search: string };
  state: DiscoverReturn;
  messages: PlaceMessages;
}

/** Returns to the Discover address the place was opened from. */
export function BackToResults({ to, state, messages }: BackToResultsProps) {
  return (
    <Link
      to={to}
      state={state}
      className="inline-flex min-h-[44px] items-center gap-1 font-semibold"
    >
      <span aria-hidden="true">←</span>
      {messages.back}
    </Link>
  );
}
