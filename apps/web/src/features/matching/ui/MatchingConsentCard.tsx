import { Link } from "react-router";
import { useLocale } from "@/shared/i18n";
import {
  Button,
  FeedbackBanner,
  Panel,
  Spinner,
  StatusChip,
} from "@/shared/ui";
import type { MatchingConsent } from "../api/matchingSchemas";
import { formatMatchingMessage, matchingMessages } from "../locales/messages";
import { formatMatchingTimestamp } from "../model/formatTimestamp";

export interface MatchingConsentCardProps {
  consent: MatchingConsent;
  isUpdating: boolean;
  updateError: string | null;
  onOptIn: () => void;
  onOptOut: () => void;
}

export function MatchingConsentCard({
  consent,
  isUpdating,
  updateError,
  onOptIn,
  onOptOut,
}: MatchingConsentCardProps) {
  const { locale } = useLocale();
  const msg = matchingMessages[locale].consent;

  const optedInSince =
    consent.optedIn && consent.optedInAt
      ? formatMatchingMessage(msg.optedInSince, {
          time: formatMatchingTimestamp(consent.optedInAt, locale),
        })
      : null;

  return (
    <Panel className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="space-y-1">
          <h2 className="text-lg font-bold text-[var(--text)]">
            {msg.heading}
          </h2>
          <StatusChip
            tone={consent.optedIn ? "success" : "pending"}
            label={consent.optedIn ? msg.optedIn : msg.optedOut}
          />
        </div>

        {consent.optedIn ? (
          <Button
            type="button"
            variant="secondary"
            disabled={isUpdating}
            onClick={onOptOut}
          >
            {isUpdating ? <Spinner label={msg.optingOut} /> : msg.optOutAction}
          </Button>
        ) : (
          <Button
            type="button"
            variant="primary"
            disabled={!consent.hasInterests || isUpdating}
            onClick={onOptIn}
          >
            {isUpdating ? <Spinner label={msg.optingIn} /> : msg.optInAction}
          </Button>
        )}
      </div>

      <p className="text-sm text-[var(--muted)]">
        {consent.optedIn
          ? (optedInSince ?? msg.optedIn)
          : msg.optedOutDescription}
      </p>

      {consent.optedIn ? (
        <p className="text-xs text-[var(--muted)]">{msg.optOutBlocksNote}</p>
      ) : null}

      {!consent.hasInterests ? (
        <FeedbackBanner
          tone="info"
          message={msg.missingInterests}
          action={
            <Link
              to="/account"
              className="inline-flex min-h-[44px] min-w-[44px] items-center justify-center rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3.5 py-2 font-semibold text-[var(--text)] no-underline hover:bg-[var(--soft)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--focus)]"
            >
              {msg.updateInterests}
            </Link>
          }
        />
      ) : null}

      {updateError ? (
        <FeedbackBanner tone="error" message={updateError} />
      ) : null}
    </Panel>
  );
}
