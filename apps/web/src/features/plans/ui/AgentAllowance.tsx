import { RefreshCw } from "lucide-react";
import { useId, useRef } from "react";
import { useLocale, type SupportedLocale } from "@/shared/i18n";
import { Button, FeedbackBanner, StatusChip, Tooltip } from "@/shared/ui";
import { agentAllowanceMessages } from "../locales/agentAllowanceMessages";
import { plansMessages } from "../locales/messages";
import type { AgentAllowanceView } from "../model/agentAllowance";
import { formatAgentLimitTime } from "../model/agentUsageLimits";
import { AgentLimitTime } from "./AgentLimitTime";

interface Props {
  /** The last values read; absent until a read succeeds. */
  view: AgentAllowanceView | undefined;
  /** When the counts of `view` reset. */
  resetAt: string | undefined;
  /** The latest read failed. */
  failed: boolean;
  onRefresh: () => void;
}

/**
 * A sentence naming the reset time. The formatted time holds together with
 * non-breaking spaces, so it is set apart to let narrow, large text wrap it.
 */
export function ResetTimeText({
  text,
  resetAt,
  locale,
}: {
  text: string;
  resetAt: string;
  locale: SupportedLocale;
}) {
  const [before, after] = text.split(formatAgentLimitTime(resetAt, locale));
  if (after === undefined) return text;
  return (
    <>
      {before}
      <AgentLimitTime iso={resetAt} locale={locale} />
      {after}
    </>
  );
}

/** The runs left today for new Agent Mode work, with a way to read again. */
export function AgentAllowance({ view, resetAt, failed, onRefresh }: Props) {
  const { locale } = useLocale();
  const copy = agentAllowanceMessages[locale];
  const heading = useId();
  const refreshRef = useRef<HTMLButtonElement>(null);
  /** Try again goes away once a read succeeds, so focus leaves it first. */
  const retry = () => {
    refreshRef.current?.focus();
    onRefresh();
  };

  return (
    <div
      role="group"
      aria-labelledby={heading}
      className="space-y-1 rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--bg)] p-3 sm:p-4"
    >
      <div className="flex flex-wrap items-center gap-2">
        <h3 id={heading} className="font-bold">
          {copy.title}
        </h3>
        {view && <StatusChip tone={view.tone} label={view.chip} />}
        <Tooltip label={copy.refresh}>
          <Button
            ref={refreshRef}
            variant="ghost"
            aria-label={copy.refresh}
            className="ms-auto"
            onClick={onRefresh}
          >
            <RefreshCw aria-hidden="true" className="size-5" />
          </Button>
        </Tooltip>
      </div>
      {view && resetAt && (
        <p>
          <ResetTimeText
            text={view.sentence}
            resetAt={resetAt}
            locale={locale}
          />
        </p>
      )}
      {failed && (
        <FeedbackBanner
          tone="error"
          message={copy.readFailed}
          action={
            <Button onClick={retry}>{plansMessages[locale].tryAgain}</Button>
          }
        />
      )}
    </div>
  );
}
