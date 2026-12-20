import { useLocale } from "@/shared/i18n";
import { Button, Panel, StatusChip } from "@/shared/ui";
import type { MatchingCandidate } from "../api/matchingSchemas";
import { formatMatchingMessage, matchingMessages } from "../locales/messages";

export interface CandidateCardProps {
  candidate: MatchingCandidate;
  onViewProfile: (
    candidate: MatchingCandidate,
    trigger: HTMLButtonElement,
  ) => void;
  onBlock: (candidate: MatchingCandidate, trigger: HTMLButtonElement) => void;
  onReport: (candidate: MatchingCandidate, trigger: HTMLButtonElement) => void;
}

export function CandidateCard({
  candidate,
  onViewProfile,
  onBlock,
  onReport,
}: CandidateCardProps) {
  const { locale } = useLocale();
  const msg = matchingMessages[locale].candidates;
  const initial = candidate.displayName.trim().charAt(0).toUpperCase() || "?";

  return (
    <Panel className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex min-w-0 items-center gap-3">
          {candidate.avatarUrl ? (
            <img
              src={candidate.avatarUrl}
              alt=""
              aria-hidden="true"
              className="h-11 w-11 shrink-0 rounded-full border border-[var(--line)] object-cover"
            />
          ) : (
            <span
              aria-hidden="true"
              className="grid h-11 w-11 shrink-0 place-items-center rounded-full border border-[var(--line)] bg-[var(--route)] text-sm font-bold text-[var(--on-route)]"
            >
              {initial}
            </span>
          )}

          <div className="min-w-0 space-y-1">
            <h3 className="truncate text-base font-bold text-[var(--text)]">
              {candidate.displayName}
            </h3>
            <StatusChip
              tone="neutral"
              label={formatMatchingMessage(msg.matchChip, {
                score: candidate.matchScore,
              })}
            />
          </div>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <Button
          type="button"
          variant="secondary"
          onClick={(event) => onViewProfile(candidate, event.currentTarget)}
        >
          {msg.viewProfile}
        </Button>
        <Button
          type="button"
          variant="secondary"
          onClick={(event) => onBlock(candidate, event.currentTarget)}
        >
          {msg.block}
        </Button>
        <Button
          type="button"
          variant="secondary"
          onClick={(event) => onReport(candidate, event.currentTarget)}
        >
          {msg.report}
        </Button>
      </div>
    </Panel>
  );
}
