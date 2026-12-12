import { useId, useRef, useState } from "react";
import { Link } from "react-router";
import { useLocale } from "@/shared/i18n";
import { Panel, Select } from "@/shared/ui";
import type { AgentProposal, AgentRun } from "../api/agentRunSchemas";
import type { TripInputs } from "../api/planningSchemas";
import { plansMessages } from "../locales/messages";
import { journeyStep } from "../model/journeyStep";
import { isProposalConfirmable } from "../model/proposalConfirmability";
import type { AgentConfirmationControls } from "../model/useAgentConfirmation";
import type { AgentSelectionControls } from "../model/useAgentSelection";
import { CandidateCard } from "./CandidateCard";
import { ConfirmSelection } from "./ConfirmSelection";
import { DayOutline } from "./DayOutline";
import { JourneySteps } from "./JourneySteps";
import { SelectionSummary } from "./SelectionSummary";
import { TripBrief } from "./TripBrief";

interface Props {
  sessionId: string;
  proposal: AgentProposal;
  run: AgentRun;
  /** The trip, whose participants' scores the proposal carries. */
  inputs: TripInputs;
  /** The budget of the trip; null when it cannot be read. */
  budgetVnd: number | null;
  selections: AgentSelectionControls;
  confirmation: AgentConfirmationControls;
  /** The run is being read, so what it allows is not settled. */
  reading: boolean;
}

/**
 * The checked candidates of a run, scored for one traveler at a time, with
 * the suggested day outline beside them.
 */
export function ProposalReview({
  sessionId,
  proposal,
  run,
  inputs,
  budgetVnd,
  selections,
  confirmation,
  reading,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const { participants } = inputs;
  const titleId = useId();
  const travelerLabel = useId();
  const travelerSelect = useId();
  const shortfallId = useId();
  const selectionId = useId();
  const selectionRef = useRef<HTMLElement>(null);
  const [chosen, setChosen] = useState<string | null>(null);
  const traveler =
    participants.find(({ participantId }) => participantId === chosen) ??
    participants.find(({ isCreator }) => isCreator) ??
    participants[0]!;

  const { candidates } = proposal;
  const confirmable = isProposalConfirmable(
    proposal,
    participants.map(({ participantId }) => participantId),
  );
  const partial = proposal.kind === "partial";
  const { selection } = proposal;
  const pinnedIds = selection?.pinnedPlaceIds ?? [];
  const removedIds = selection?.removedPlaceIds ?? [];
  const remaining = candidates.filter(
    ({ place }) => !removedIds.includes(place.placeId),
  );
  // Only a complete proposal has a selection, and the run says if it is open.
  const editable = selection !== null && run.actions.editSelection;
  // Confirmation needs a confirmable proposal, a run that allows it and at
  // least one place to build from.
  const offered =
    confirmable && run.actions.confirmSelection && remaining.length > 0;
  const shortfall = confirmable
    ? null
    : {
        title:
          candidates.length === 0
            ? copy.proposalEmptyTitle
            : partial
              ? copy.proposalShortTitle
              : copy.proposalUnconfirmableTitle,
        // The run status above already shows the run's own explanation.
        body: run.outcome
          ? null
          : partial
            ? copy.proposalShortBody
            : copy.proposalUnconfirmableBody,
      };

  return (
    <div className="space-y-4">
      <TripBrief inputs={inputs} budgetVnd={budgetVnd} />
      <JourneySteps current={journeyStep(run)} />
      {selection && confirmable && (
        <p className="lg:hidden">
          <a
            href={`#${selectionId}`}
            className="inline-flex min-h-11 items-center font-semibold text-[var(--route)] underline underline-offset-4"
            onClick={(event) => {
              // Focus moves without a change of address.
              event.preventDefault();
              selectionRef.current?.focus();
            }}
          >
            {copy.confirmJump}
          </a>
        </p>
      )}
      {shortfall && (
        <section aria-labelledby={shortfallId}>
          <Panel className="space-y-2">
            <h2 id={shortfallId} className="text-xl font-bold">
              {shortfall.title}
            </h2>
            {shortfall.body && <p>{shortfall.body}</p>}
            <p>
              <Link
                to={`/plans/${encodeURIComponent(sessionId)}`}
                className="inline-flex min-h-11 items-center font-semibold text-[var(--route)] underline underline-offset-4"
              >
                {copy.proposalOpenPlanner}
              </Link>
            </p>
          </Panel>
        </section>
      )}
      {candidates.length > 0 && (
        <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(16rem,22rem)] lg:items-start">
          <div className="min-w-0 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <h2 id={titleId} className="text-xl font-bold">
                {copy.proposalTitle}
              </h2>
              <div className="flex flex-wrap items-center gap-2">
                <span id={travelerLabel} className="font-semibold">
                  {copy.proposalTraveler}
                </span>
                <div className="w-44">
                  <Select
                    id={travelerSelect}
                    labelledBy={travelerLabel}
                    variant="field"
                    value={traveler.participantId}
                    options={participants.map((person) => ({
                      value: person.participantId,
                      label: person.displayName,
                    }))}
                    onValueChange={setChosen}
                  />
                </div>
              </div>
            </div>
            <ul aria-labelledby={titleId} className="grid gap-4 sm:grid-cols-2">
              {candidates.map((candidate) => (
                <CandidateCard
                  key={candidate.place.placeId}
                  candidate={candidate}
                  language={proposal.language}
                  traveler={traveler}
                  participants={participants}
                  pinned={pinnedIds.includes(candidate.place.placeId)}
                  removed={removedIds.includes(candidate.place.placeId)}
                  controls={
                    editable && selection
                      ? {
                          held: selections.pending || confirmation.pending,
                          last: remaining.length === 1,
                          onChoose: (choice) => {
                            confirmation.clear();
                            void selections.choose(
                              choice,
                              candidate.place.placeId,
                              selection,
                            );
                          },
                        }
                      : undefined
                  }
                  notice={
                    selections.failure?.placeId === candidate.place.placeId
                      ? selections.failure.notice
                      : null
                  }
                />
              ))}
            </ul>
          </div>
          {(selection || proposal.dayFrame.length > 0) && (
            <aside
              aria-label={copy.proposalSummary}
              className="min-w-0 space-y-4"
            >
              {selection && (
                <SelectionSummary
                  ref={selectionRef}
                  id={selectionId}
                  selection={selection}
                  candidates={candidates}
                >
                  <ConfirmSelection
                    sessionId={sessionId}
                    confirmed={selection.confirmed}
                    shown={offered || (confirmation.pressed && confirmable)}
                    held={
                      !offered ||
                      selections.pending ||
                      confirmation.pending ||
                      reading
                    }
                    pending={confirmation.pending}
                    notice={confirmation.notice}
                    onConfirm={() => {
                      selections.clear();
                      void confirmation.confirm(selection.selectionRevision);
                    }}
                  />
                </SelectionSummary>
              )}
              {proposal.dayFrame.length > 0 && (
                <DayOutline
                  dayFrame={proposal.dayFrame}
                  candidates={candidates}
                  removedPlaceIds={removedIds}
                />
              )}
            </aside>
          )}
        </div>
      )}
    </div>
  );
}
