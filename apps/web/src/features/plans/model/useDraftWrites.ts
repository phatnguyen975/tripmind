import { useCallback, useEffect, useRef, useState } from "react";
import type { Announcement } from "@/shared/ui";
import type { PlanningSession } from "../api/planningSchemas";
import {
  describePlanningProblem,
  type PlanningProblem,
} from "./planningProblem";

/** One draft or input write, built when it runs from the latest session. */
export interface DraftWrite {
  send: (session: PlanningSession) => Promise<PlanningSession>;
  /** The control that gets focus back once the controls are enabled. */
  focusKey: string;
  /** What the polite live region says after the write. */
  message: string;
}

export type WriteNotice =
  | { kind: "stale" }
  | { kind: "failed"; unavailable: boolean }
  | { kind: "rejected" };

export interface FocusRequest {
  id: number;
  key: string;
}

interface Options {
  session: PlanningSession;
  /** The response session replaces the shown one. */
  onStored: (session: PlanningSession) => void;
  onClosed: (state: "saved" | "cancelled", scheduleId: string | null) => void;
  onSessionProblem: (problem: PlanningProblem) => void;
  isCurrent: () => boolean;
  /** Runs before each request, for example to stop an older read landing. */
  beforeSend?: () => void;
}

interface Attempt {
  run: () => Promise<PlanningSession>;
  write: DraftWrite;
}

/**
 * Runs draft writes (PUT) and input changes (PATCH) one at a time. Each
 * write is built from the latest stored session, so a write queued behind
 * another uses the revisions of that write's response. After a stale
 * revision or a closed session, queued writes are dropped.
 */
export function useDraftWrites({
  session,
  onStored,
  onClosed,
  onSessionProblem,
  isCurrent,
  beforeSend,
}: Options) {
  const latest = useRef(session);
  const queue = useRef<Promise<void>>(Promise.resolve());
  const running = useRef(0);
  const halted = useRef(false);
  const failed = useRef<Attempt | null>(null);
  const counter = useRef(0);
  const [pending, setPending] = useState(0);
  const [notice, setNotice] = useState<WriteNotice | null>(null);
  const [focusRequest, setFocusRequest] = useState<FocusRequest | null>(null);
  const [announcement, setAnnouncement] = useState<Announcement | null>(null);
  const [rejections, setRejections] = useState(0);

  useEffect(() => {
    latest.current = session;
  }, [session]);

  const execute = useCallback(
    async ({ run, write }: Attempt) => {
      try {
        beforeSend?.();
        const next = await run();
        if (!isCurrent()) return;
        latest.current = next;
        failed.current = null;
        onStored(next);
        setNotice(null);
        counter.current += 1;
        setFocusRequest({ id: counter.current, key: write.focusKey });
        setAnnouncement({ id: counter.current, message: write.message });
      } catch (error) {
        if (!isCurrent()) return;
        const problem = describePlanningProblem(error);
        switch (problem.kind) {
          case "revisionStale":
            halted.current = true;
            setNotice({ kind: "stale" });
            break;
          case "sessionClosed":
            halted.current = true;
            setNotice(null);
            onClosed(problem.state, problem.scheduleId);
            break;
          case "invalidInput":
            setNotice({ kind: "rejected" });
            setRejections((count) => count + 1);
            counter.current += 1;
            setFocusRequest({ id: counter.current, key: write.focusKey });
            break;
          case "accessDenied":
          case "unauthenticated":
            halted.current = true;
            onSessionProblem(problem);
            break;
          default:
            failed.current = { run, write };
            setNotice({
              kind: "failed",
              unavailable: problem.kind === "unavailable",
            });
        }
      }
    },
    [isCurrent, onStored, onClosed, onSessionProblem, beforeSend],
  );

  const enqueue = useCallback((task: () => Promise<void>) => {
    running.current += 1;
    setPending((count) => count + 1);
    const done = queue.current.then(task).finally(() => {
      running.current -= 1;
      setPending((count) => count - 1);
    });
    queue.current = done.catch(() => undefined);
    return done;
  }, []);

  const submit = useCallback(
    (write: DraftWrite) =>
      enqueue(async () => {
        if (halted.current) return;
        const current = latest.current;
        await execute({ run: () => write.send(current), write });
      }),
    [enqueue, execute],
  );

  /** Resends the failed request unchanged, once however often it is asked. */
  const retry = useCallback(() => {
    const attempt = failed.current;
    if (!attempt || running.current > 0) return;
    failed.current = null;
    void enqueue(() => execute(attempt));
  }, [enqueue, execute]);

  /** Clears a stale state once the latest session is shown. */
  const resume = useCallback(() => {
    halted.current = false;
    failed.current = null;
    setNotice(null);
  }, []);

  // Commits read this synchronously, so a blur that follows Enter, or the
  // blur of a control being disabled, never starts a second write.
  const isBusy = useCallback(() => running.current > 0, []);

  return {
    submit,
    retry,
    resume,
    isBusy,
    busy: pending > 0,
    notice,
    focusRequest,
    announcement,
    /** Counts rejected writes, so edited fields can return to stored values. */
    rejections,
  };
}
