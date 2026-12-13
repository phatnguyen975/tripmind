import { useLayoutEffect, useRef, type RefObject } from "react";
import { Link } from "react-router";
import { useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import { plansMessages } from "../locales/messages";

/** Work is running; how far it is cannot be measured. */
export function RunProgressBar() {
  const { locale } = useLocale();
  return (
    <div
      role="progressbar"
      aria-label={plansMessages[locale].agentProgressLabel}
      className="tm-progress"
    >
      <span className="tm-progress-bar" />
    </div>
  );
}

interface PausedProps {
  /** The last read of the run failed too. */
  readFailed: boolean;
  onCheck: () => void;
  /** Takes focus when the notice goes away while holding it. */
  fallbackFocus: RefObject<HTMLElement | null>;
}

/** Live updates are lost; the status above is the last saved one. */
export function RunPausedNotice({
  readFailed,
  onCheck,
  fallbackFocus,
}: PausedProps) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const notice = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const shown = notice.current!;
    const fallback = fallbackFocus.current;
    return () => {
      if (shown.contains(document.activeElement)) {
        fallback?.focus({ preventScroll: true });
      }
    };
  }, [fallbackFocus]);
  return (
    <div
      ref={notice}
      role="status"
      className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius-control)] border-s-4 border-[var(--route)] bg-[var(--soft)] p-3 text-sm font-medium"
    >
      <div className="min-w-0">
        <p>{copy.agentPaused}</p>
        {readFailed && <p>{copy.agentReadFailed}</p>}
      </div>
      <Button onClick={onCheck}>{copy.agentCheckAgain}</Button>
    </div>
  );
}

/** The way to the draft, where it can be edited or a proposal requested. */
export function RunAlternatives({ sessionId }: { sessionId: string }) {
  const { locale } = useLocale();
  return (
    <p>
      <Link
        to={`/plans/${encodeURIComponent(sessionId)}`}
        className="inline-flex min-h-11 items-center font-semibold text-[var(--route)] underline underline-offset-4"
      >
        {plansMessages[locale].agentSupersededLink}
      </Link>
    </p>
  );
}

/** The run was replaced, so it offers only the way back to the draft. */
export function RunSupersededNotice({ sessionId }: { sessionId: string }) {
  const { locale } = useLocale();
  return (
    <div className="space-y-1">
      <p>{plansMessages[locale].agentSuperseded}</p>
      <RunAlternatives sessionId={sessionId} />
    </div>
  );
}
