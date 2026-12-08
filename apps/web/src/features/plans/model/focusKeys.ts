import type { StopPosition } from "./draftEdits";

/**
 * The focus key of a stop control, by date and visit order. Stops are found
 * by position because a new stop or a changed place gets a new identity.
 */
export const stopFocusKey = ({ date, index }: StopPosition, control: string) =>
  `stop:${date}:${index}:${control}`;
