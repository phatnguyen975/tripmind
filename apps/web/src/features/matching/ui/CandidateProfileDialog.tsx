import { useEffect, useRef } from "react";
import { X } from "lucide-react";
import { useLocale } from "@/shared/i18n";
import { Button, StatusChip } from "@/shared/ui";
import type { MatchingCandidate } from "../api/matchingSchemas";
import { formatMatchingMessage, matchingMessages } from "../locales/messages";

export interface CandidateProfileDialogProps {
  candidate: MatchingCandidate | null;
  onClose: () => void;
  onBlock: (candidate: MatchingCandidate) => void;
  onReport: (candidate: MatchingCandidate) => void;
}

export function CandidateProfileDialog({
  candidate,
  onClose,
  onBlock,
  onReport,
}: CandidateProfileDialogProps) {
  const { locale } = useLocale();
  const msg = matchingMessages[locale];
  const dialogRef = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (candidate) {
      if (!dialog.open) {
        if (typeof dialog.showModal === "function") {
          dialog.showModal();
        } else {
          dialog.setAttribute("open", "");
        }
      }
    } else if (dialog.open) {
      if (typeof dialog.close === "function") {
        dialog.close();
      } else {
        dialog.removeAttribute("open");
      }
    }
  }, [candidate]);

  if (!candidate) return null;

  return (
    <dialog
      ref={dialogRef}
      aria-labelledby="candidate-profile-title"
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
      className="m-auto w-[min(100%-2rem,32rem)] rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-6 text-[var(--text)] shadow-[var(--overlay-shadow)] backdrop:bg-black/40"
    >
      <div className="space-y-4">
        <div className="flex items-start justify-between gap-3">
          <div className="space-y-1">
            <h2
              id="candidate-profile-title"
              className="text-xl font-bold text-[var(--text)]"
            >
              {candidate.displayName}
            </h2>
            <StatusChip
              tone="neutral"
              label={formatMatchingMessage(msg.candidates.matchChip, {
                score: candidate.matchScore,
              })}
            />
          </div>
          <button
            type="button"
            aria-label={msg.profile.close}
            onClick={onClose}
            className="grid h-11 w-11 shrink-0 cursor-pointer place-items-center rounded-[var(--radius-control)] border border-[var(--line)] text-[var(--text)] hover:bg-[var(--soft)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--focus)]"
          >
            <X aria-hidden="true" size={18} />
          </button>
        </div>

        <div className="space-y-1">
          <p className="text-xs font-semibold uppercase tracking-wide text-[var(--muted)]">
            {msg.profile.emailLabel}
          </p>
          <a
            href={`mailto:${candidate.email}`}
            className="inline-flex min-h-[44px] items-center text-sm font-semibold text-[var(--route)] underline underline-offset-4 break-all"
          >
            {candidate.email}
          </a>
        </div>

        <div className="space-y-2">
          <p className="text-xs font-semibold uppercase tracking-wide text-[var(--muted)]">
            {msg.profile.interestsLabel}
          </p>
          <ul className="flex flex-wrap gap-2">
            {candidate.interestTags.map((tag) => (
              <li
                key={tag}
                className="rounded-full border border-[var(--line)] bg-[var(--soft)] px-3 py-1 text-xs font-medium text-[var(--text)]"
              >
                {tag}
              </li>
            ))}
          </ul>
        </div>

        <div className="flex flex-wrap items-center justify-end gap-2 border-t border-[var(--line)]/50 pt-4">
          <Button
            type="button"
            variant="secondary"
            onClick={() => onBlock(candidate)}
          >
            {msg.candidates.block}
          </Button>
          <Button
            type="button"
            variant="secondary"
            onClick={() => onReport(candidate)}
          >
            {msg.candidates.report}
          </Button>
        </div>
      </div>
    </dialog>
  );
}
