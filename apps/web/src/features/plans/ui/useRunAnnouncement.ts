import { useEffect, useRef, useState } from "react";
import { useLocale } from "@/shared/i18n";
import type { Announcement } from "@/shared/ui";
import type { AgentRun } from "../api/agentRunSchemas";
import { plansMessages } from "../locales/messages";
import { isActiveRun } from "../model/followAgentRun";
import { milestoneLabel } from "./milestoneLabel";

const progressOf = ({ runId, state, milestone }: AgentRun) =>
  `${runId}|${state}|${milestone}`;

/**
 * What to announce when the shown run changes state or milestone. The first
 * snapshot, a new revision of the same progress and a translation are silent.
 */
export function useRunAnnouncement(run: AgentRun | undefined) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const heard = useRef<string | null>(null);
  const [announcement, setAnnouncement] = useState<Announcement | null>(null);

  useEffect(() => {
    if (!run) return;
    const previous = heard.current;
    const progress = progressOf(run);
    heard.current = progress;
    if (!previous?.startsWith(`${run.runId}|`) || previous === progress) return;
    const { outcome } = run;
    const message = [
      copy[`agent.state.${run.state}`],
      milestoneLabel(copy, run.milestone),
      // A paused or ended run also says why.
      isActiveRun(run) ? undefined : outcome?.message,
    ]
      .filter(Boolean)
      .join(". ");
    setAnnouncement((last) => ({ id: (last?.id ?? 0) + 1, message }));
  }, [run, copy]);

  return {
    announcement,
    /** Marks a snapshot that another announcement already speaks for. */
    markHeard: (next: AgentRun) => {
      heard.current = progressOf(next);
    },
  };
}
