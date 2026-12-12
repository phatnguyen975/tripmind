import { Dialog } from "radix-ui";
import { useEffect, useId, useRef } from "react";
import { useLocale, type SupportedLocale } from "@/shared/i18n";
import { Button, FeedbackBanner, Panel, StatusChip } from "@/shared/ui";
import type { AgentProposal } from "../api/agentRunSchemas";
import type { TripInputs } from "../api/planningSchemas";
import { startingPlaceName } from "../api/plansApi";
import { plansMessages } from "../locales/messages";
import type { SelectionChoice } from "../model/selectionChoice";
import type { SelectionNotice } from "../model/useAgentSelection";

type Candidate = AgentProposal["candidates"][number];
type Traveler = TripInputs["participants"][number];

interface Props {
  candidate: Candidate;
  /** The language the rationales are written in. */
  language: AgentProposal["language"];
  /** Whose fit the card shows. */
  traveler: Traveler;
  participants: Traveler[];
  /** The saved choice on this place. */
  pinned: boolean;
  removed: boolean;
  /** Present when the creator can change the selection. */
  controls?: {
    /** A write is in flight. */
    held: boolean;
    /** The only place left, which has to stay. */
    last: boolean;
    onChoose: (choice: SelectionChoice) => void;
  };
  /** Why the choice made on this card was not saved. */
  notice: SelectionNotice | null;
}

const heldClass = "aria-disabled:cursor-not-allowed aria-disabled:opacity-55";

function formatScore(score: number, locale: SupportedLocale): string {
  return plansMessages[locale].proposalScore.replace(
    "{score}",
    score.toLocaleString(locale),
  );
}

/** A candidate place with one traveler's fit and the whole group's on demand. */
export function CandidateCard({
  candidate,
  language,
  traveler,
  participants,
  pinned,
  removed,
  controls,
  notice,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const keepId = useId();
  const detailsRef = useRef<HTMLButtonElement>(null);
  // A refusal can take the choice controls away, the pressed one included.
  const dropped = notice !== null && !controls;
  useEffect(() => {
    if (dropped && document.activeElement === document.body) {
      detailsRef.current?.focus();
    }
  }, [dropped]);
  const { place, scores } = candidate;
  const name = startingPlaceName(place, locale);
  const fit = scores.find(
    ({ participantId }) => participantId === traveler.participantId,
  );
  const groupFit = participants.flatMap((person) => {
    const score = scores.find(
      ({ participantId }) => participantId === person.participantId,
    );
    return score ? [{ ...score, displayName: person.displayName }] : [];
  });

  const noticeText: Record<SelectionNotice, string> = {
    stale: copy.selectionStale,
    notEditable: copy.selectionNotEditable,
    inputsChanged: copy.selectionInputsChanged,
    runLimit: copy.selectionRunLimit,
    sessionClosed: copy.selectionSessionClosed,
    failed: copy.selectionFailed,
  };
  const named = (label: string) => label.replace("{place}", name);
  // The only place left cannot be removed.
  const kept = !removed && controls?.last === true;
  const choose = (choice: SelectionChoice, blocked: boolean) => {
    if (!blocked) controls?.onChoose(choice);
  };

  return (
    <li className="min-w-0">
      <Panel
        className={`flex h-full flex-col gap-2 break-words ${removed ? "border-dashed" : ""}`}
      >
        <h3 className="text-lg font-bold">{name}</h3>
        <p className="flex flex-wrap items-center gap-2">
          <span className="text-[var(--muted)]">
            {place.indoorOutdoor === "indoor"
              ? copy.proposalIndoor
              : copy.proposalOutdoor}
          </span>
          {/* The same mark as on a planner stop. */}
          {!place.available && (
            <StatusChip tone="error" label={copy.notAvailable} />
          )}
        </p>
        {(pinned || removed) && (
          <p className="font-bold">
            {removed ? copy.selectionRemoved : copy.selectionPinned}
          </p>
        )}
        <p className="flex flex-wrap items-baseline justify-between gap-2">
          <span>{traveler.displayName}</span>
          <strong>
            {fit ? formatScore(fit.score, locale) : copy.proposalNoScore}
          </strong>
        </p>
        {fit && <p lang={language}>{fit.rationale}</p>}
        {kept && <p id={keepId}>{copy.selectionKeepOne}</p>}
        {notice && <FeedbackBanner tone="error" message={noticeText[notice]} />}
        <div className="mt-auto flex flex-wrap gap-2 pt-1">
          {/* `aria-disabled` keeps focus on a held control. */}
          {controls && !removed && (
            <Button
              aria-label={named(copy.selectionPinFor)}
              aria-pressed={pinned}
              aria-disabled={controls.held || undefined}
              className={`aria-pressed:border-[var(--route)] aria-pressed:bg-[var(--soft)] ${heldClass}`}
              onClick={() => choose(pinned ? "unpin" : "pin", controls.held)}
            >
              {copy.selectionPin}
            </Button>
          )}
          {controls && (
            <Button
              aria-label={named(
                removed ? copy.selectionRestoreFor : copy.selectionRemoveFor,
              )}
              aria-describedby={kept ? keepId : undefined}
              aria-disabled={controls.held || kept || undefined}
              className={heldClass}
              onClick={() =>
                choose(removed ? "restore" : "remove", controls.held || kept)
              }
            >
              {removed ? copy.selectionRestore : copy.selectionRemove}
            </Button>
          )}
          <Dialog.Root>
            <Dialog.Trigger asChild>
              <Button
                ref={detailsRef}
                aria-label={copy.proposalDetailsFor.replace("{place}", name)}
              >
                {copy.proposalDetails}
              </Button>
            </Dialog.Trigger>
            <Dialog.Portal>
              <Dialog.Overlay className="fixed inset-0 z-50 bg-black/50" />
              <Dialog.Content className="fixed top-1/2 left-1/2 z-50 flex max-h-[calc(100dvh-2rem)] w-[min(32rem,calc(100vw-2rem))] -translate-x-1/2 -translate-y-1/2 flex-col rounded-[var(--radius-surface)] bg-[var(--surface)] p-6 text-[var(--text)] shadow-[var(--overlay-shadow)]">
                <div className="flex items-start justify-between gap-3">
                  <Dialog.Title className="min-w-0 text-xl font-bold break-words">
                    {name}
                  </Dialog.Title>
                  <Dialog.Close asChild>
                    <Button aria-label={copy.close} variant="ghost">
                      ×
                    </Button>
                  </Dialog.Close>
                </div>
                <Dialog.Description className="mt-2 text-[var(--muted)]">
                  {copy.proposalDetailsBody}
                </Dialog.Description>
                {/* Focusable so that a keyboard can scroll a long group. */}
                <ul
                  tabIndex={0}
                  className="mt-4 min-h-0 space-y-3 overflow-y-auto break-words"
                >
                  {groupFit.map((entry) => (
                    <li key={entry.participantId}>
                      <p className="flex flex-wrap items-baseline justify-between gap-2">
                        <span className="font-semibold">
                          {entry.displayName}
                        </span>
                        <strong>{formatScore(entry.score, locale)}</strong>
                      </p>
                      <p lang={language}>{entry.rationale}</p>
                    </li>
                  ))}
                </ul>
              </Dialog.Content>
            </Dialog.Portal>
          </Dialog.Root>
        </div>
      </Panel>
    </li>
  );
}
