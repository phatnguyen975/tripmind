import type { ReactNode } from "react";
import { Link } from "react-router";
import { useLocale } from "@/shared/i18n";
import { Panel } from "@/shared/ui";
import { plansMessages } from "../locales/messages";

/**
 * The frame of every surface of a session's run route: the way back to the
 * workspace, which keeps the session open, then the surface itself. `below`
 * holds content that brings its own panels.
 */
export function AgentRunLayout({
  sessionId,
  children,
  below,
}: {
  sessionId: string;
  children: ReactNode;
  below?: ReactNode;
}) {
  const { locale } = useLocale();
  return (
    <div className="space-y-4">
      <p>
        <Link
          to={`/plans/${encodeURIComponent(sessionId)}`}
          className="inline-flex min-h-11 items-center font-semibold text-[var(--route)] underline underline-offset-4"
        >
          {plansMessages[locale].agentBackToPlanner}
        </Link>
      </p>
      <Panel className="space-y-3">{children}</Panel>
      {below}
    </div>
  );
}
