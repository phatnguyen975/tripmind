import type { AgentSelection } from "../api/agentRunSchemas";

export type SelectionChoice = "pin" | "unpin" | "remove" | "restore";

export type SelectionSets = Pick<
  AgentSelection,
  "pinnedPlaceIds" | "removedPlaceIds"
>;

/**
 * The complete sets after one choice on one place. They stay disjoint, as the
 * server requires: removing a place unpins it in the same write.
 */
export function chooseSelection(
  { pinnedPlaceIds, removedPlaceIds }: SelectionSets,
  choice: SelectionChoice,
  placeId: string,
): SelectionSets {
  const others = (ids: string[]) => ids.filter((id) => id !== placeId);
  switch (choice) {
    case "pin":
      return {
        pinnedPlaceIds: [...others(pinnedPlaceIds), placeId],
        removedPlaceIds: others(removedPlaceIds),
      };
    case "unpin":
      return { pinnedPlaceIds: others(pinnedPlaceIds), removedPlaceIds };
    case "remove":
      return {
        pinnedPlaceIds: others(pinnedPlaceIds),
        removedPlaceIds: [...others(removedPlaceIds), placeId],
      };
    case "restore":
      return { pinnedPlaceIds, removedPlaceIds: others(removedPlaceIds) };
  }
}
