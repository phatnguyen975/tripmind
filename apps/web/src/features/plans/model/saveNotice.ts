import { z } from "zod";

// The confirmation after a Save travels in router state, so a direct visit
// to the schedule shows none. The group name is shown in the language that
// is selected when the schedule opens.
const saveNoticeState = z.object({
  saveNotice: z.object({ groupName: z.string().nullable() }),
});

export interface SaveNotice {
  /** The group the schedule was shared with, or null for an individual trip. */
  groupName: string | null;
}

/** The router state that carries the one-time Save confirmation. */
export const saveNoticeFor = (groupName: string | null) => ({
  saveNotice: { groupName },
});

/** Reads the confirmation from router state; null when there is none. */
export function readSaveNotice(state: unknown): SaveNotice | null {
  const parsed = saveNoticeState.safeParse(state);
  return parsed.success ? parsed.data.saveNotice : null;
}
