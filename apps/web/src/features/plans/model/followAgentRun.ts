import { ApiError } from "@/shared/api";
import type { AgentRun } from "../api/agentRunSchemas";
import { describePlanningProblem } from "./planningProblem";

/** Failed connections in a row before the run is polled instead. */
const MAX_FAILURES = 3;
/** Seconds before each poll; the last one repeats. */
const POLL_SECONDS = [2, 4, 8, 16, 30];

export const isActiveRun = (run: AgentRun | undefined): run is AgentRun =>
  run?.state === "queued" || run?.state === "processing";

/** No later read can recover from these; the read's screen explains them. */
function accessLost(error: unknown) {
  const { kind } = describePlanningProblem(error);
  return (
    kind === "unauthenticated" ||
    kind === "accessDenied" ||
    kind === "sessionNotFound" ||
    kind === "runNotFound"
  );
}

const retryAfterOf = (error: unknown) =>
  error instanceof ApiError ? (error.retryAfterSeconds ?? 0) : 0;

/** Ends the current wait between polls; null when no poll is waiting. */
export interface Wake {
  current: (() => void) | null;
}

/** Waits, until aborted or woken; true when woken. */
function pause(seconds: number, signal: AbortSignal, wake?: Wake) {
  return new Promise<boolean>((resolve) => {
    const finish = (woken: boolean) => {
      clearTimeout(timer);
      signal.removeEventListener("abort", abort);
      if (wake) wake.current = null;
      resolve(woken);
    };
    const abort = () => finish(false);
    const timer = setTimeout(() => finish(false), seconds * 1000);
    signal.addEventListener("abort", abort);
    if (wake) wake.current = () => finish(true);
  });
}

interface Follow {
  controller: AbortController;
  /** The shown snapshot's run and revision when following starts. */
  runId: string;
  revision: number;
  /** Opens one progress stream and resolves when it ends. */
  connect: (onProgress: (run: AgentRun) => void) => Promise<unknown>;
  apply: (run: AgentRun) => void;
  /** True once a stream is lost, false when a stream answers again. */
  onRecovering: (recovering: boolean) => void;
  /** Reads the saved snapshot, renewing the session when it expired. */
  read: () => Promise<{ data?: AgentRun; error: unknown }>;
  wake: Wake;
  isCurrent: () => boolean;
}

/**
 * Follows an active run until it pauses or ends, access is lost, or the
 * controller aborts. Each closed stream is followed by a read, and the run is
 * polled after repeated connections that brought no progress. It only reads.
 */
export async function followAgentRun({
  controller,
  runId,
  revision,
  connect,
  apply,
  onRecovering,
  read,
  wake,
  isCurrent,
}: Follow) {
  const { signal } = controller;
  let shown = revision;
  let retryAfter = 0;
  let recovering = false;

  // Only a change is reported, so a live stream renders nothing extra.
  const report = (next: boolean) => {
    if (next === recovering) return;
    recovering = next;
    onRecovering(next);
  };

  /** True while the read leaves a run that is still worth following. */
  const reread = async () => {
    const { data, error } = await read();
    // Signing out cancels the read, which then answers with the old snapshot.
    if (signal.aborted || !isCurrent()) return false;
    if ((error && accessLost(error)) || !isActiveRun(data)) return false;
    shown = Math.max(shown, data.progressRevision);
    retryAfter = Math.max(retryAfter, retryAfterOf(error));
    return true;
  };

  let failures = 0;
  while (failures < MAX_FAILURES) {
    let advanced = false;
    try {
      await connect((next) => {
        if (next.runId !== runId) return;
        // A repeat of the shown snapshot also proves the stream is back.
        report(false);
        if (next.progressRevision <= shown) return;
        apply(next);
        shown = next.progressRevision;
        advanced = true;
        // The run paused or ended: nothing is left to follow or to read.
        if (!isActiveRun(next)) controller.abort();
      });
    } catch (error) {
      retryAfter = retryAfterOf(error);
    }
    if (signal.aborted) return;
    failures = advanced ? 0 : failures + 1;
    if (!(await reread())) return;
    report(true);
    if (failures < MAX_FAILURES && retryAfter > 0) {
      await pause(retryAfter, signal);
      if (signal.aborted) return;
      retryAfter = 0;
    }
  }

  for (let step = 0; ; step++) {
    const backoff = POLL_SECONDS[Math.min(step, POLL_SECONDS.length - 1)]!;
    const woken = await pause(Math.max(backoff, retryAfter), signal, wake);
    if (signal.aborted) return;
    // A manual check starts the schedule over after its own read.
    if (woken) step = -1;
    retryAfter = 0;
    if (!(await reread())) return;
  }
}
