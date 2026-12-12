import type { AgentProposal } from "../api/agentRunSchemas";

/**
 * Whether a proposal may offer confirmation: it is complete and every session
 * participant has exactly one score on every candidate.
 */
export function isProposalConfirmable(
  proposal: AgentProposal,
  participantIds: string[],
): boolean {
  return (
    proposal.kind === "complete" &&
    proposal.candidates.length > 0 &&
    proposal.candidates.every(({ scores }) =>
      participantIds.every(
        (id) =>
          scores.filter((score) => score.participantId === id).length === 1,
      ),
    )
  );
}
