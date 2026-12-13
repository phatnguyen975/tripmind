import type { plansMessages } from "../locales/messages";

/** The label of a known progress code; any other code is generic progress. */
export function milestoneLabel(
  copy: (typeof plansMessages)["vi"],
  milestone: string,
): string {
  const known: Record<string, string> = {
    queued: copy["agent.milestone.queued"],
    findingCandidates: copy["agent.milestone.findingCandidates"],
    buildingSchedule: copy["agent.milestone.buildingSchedule"],
    checkingSchedule: copy["agent.milestone.checkingSchedule"],
    repairingDraft: copy["agent.milestone.repairingDraft"],
    finished: copy["agent.milestone.finished"],
  };
  return known[milestone] ?? copy["agent.milestone.other"];
}
