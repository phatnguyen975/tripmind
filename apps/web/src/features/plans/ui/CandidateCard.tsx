import { Dialog } from "radix-ui";
import { useLocale, type SupportedLocale } from "@/shared/i18n";
import { Button, Panel } from "@/shared/ui";
import type { AgentProposal } from "../api/agentRunSchemas";
import type { TripInputs } from "../api/planningSchemas";
import { startingPlaceName } from "../api/plansApi";
import { plansMessages } from "../locales/messages";

type Candidate = AgentProposal["candidates"][number];
type Traveler = TripInputs["participants"][number];

interface Props {
  candidate: Candidate;
  /** The language the rationales are written in. */
  language: AgentProposal["language"];
  /** Whose fit the card shows. */
  traveler: Traveler;
  participants: Traveler[];
}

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
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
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

  return (
    <li className="min-w-0">
      <Panel className="flex h-full flex-col gap-2 break-words">
        <h3 className="text-lg font-bold">{name}</h3>
        <p className="text-[var(--muted)]">
          {place.indoorOutdoor === "indoor"
            ? copy.proposalIndoor
            : copy.proposalOutdoor}
        </p>
        <p className="flex flex-wrap items-baseline justify-between gap-2">
          <span>{traveler.displayName}</span>
          <strong>
            {fit ? formatScore(fit.score, locale) : copy.proposalNoScore}
          </strong>
        </p>
        {fit && <p lang={language}>{fit.rationale}</p>}
        <div className="mt-auto pt-1">
          <Dialog.Root>
            <Dialog.Trigger asChild>
              <Button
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
