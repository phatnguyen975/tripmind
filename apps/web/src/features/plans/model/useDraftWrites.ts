import { useCallback, useEffect, useRef, useState } from "react";
import type { FieldError } from "@/shared/api";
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
  /**
   * The control focused after a rejection, when the stored draft would
   * have put focus on a stop that the rejected draft does not have.
   */
  rejectedFocusKey?: string;
  /** What the polite live region says after the write. */
  message: string;
  /**
   * The caller shows a rejection or a failure itself, as a dialog does, so
   * the planner shows no notice and offers no Try again for it.
   */
  inline?: boolean;
}

/** What happened to one write. */
export type WriteOutcome =
  | { kind: "stored" }
  | { kind: "rejected"; errors: FieldError[] }
  | { kind: "failed"; unavailable: boolean }
  | { kind: "stale" }
  | { kind: "closed" }
  | { kind: "sessionProblem" }
  | { kind: "skipped" };

export type WriteNotice =
  | { kind: "stale" }
  | { kind: "failed"; unavailable: boolean }
  | { kind: "rejected" };

export interface FocusRequest {
  id: number;
  key: string;
  /**
   * The revisions of a stored write's response. Focus waits until the shown
   * session has them, because the target may be a stop that the response
   * renders anew.
   */
  revisions?: { input: number; draft: number };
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
  // The control of the last rejected write, for fields that keep a value.
  const [rejected, setRejected] = useState<{ count: number; key: string }>({
    count: 0,
    key: "",
  });
  // The session shown when the last write was stored. The response reaches
  // the page a moment after the write ends, and an edit in between would
  // start from this older session, so writes wait until the page shows any
  // other session: the response, or a read such as one in a new language.
  const [storedOver, setStoredOver] = useState<PlanningSession | null>(null);
  const storedOverRef = useRef<PlanningSession | null>(null);
  const shown = useRef(session);

  useEffect(() => {
    latest.current = session;
    shown.current = session;
  }, [session]);

  const waiting = storedOver === session;

  /**
   * The problems every kind of write handles alike: a stale revision, a
   * closed session, a denial and an expiry. Null for any other problem.
   */
  const applySharedProblem = useCallback(
    (problem: PlanningProblem): WriteOutcome | null => {
      switch (problem.kind) {
        case "revisionStale":
          halted.current = true;
          setNotice({ kind: "stale" });
          return { kind: "stale" };
        case "sessionClosed":
          halted.current = true;
          setNotice(null);
          onClosed(problem.state, problem.scheduleId);
          return { kind: "closed" };
        case "accessDenied":
        case "unauthenticated":
          halted.current = true;
          onSessionProblem(problem);
          return { kind: "sessionProblem" };
        default:
          return null;
      }
    },
    [onClosed, onSessionProblem],
  );

  /**
   * Applies the session outcome of a request that is not a draft write, such
   * as Save. A missing session also ends the page. True when handled.
   */
  const reportProblem = useCallback(
    (problem: PlanningProblem): boolean => {
      if (problem.kind === "sessionNotFound") {
        halted.current = true;
        onSessionProblem(problem);
        return true;
      }
      return applySharedProblem(problem) !== null;
    },
    [applySharedProblem, onSessionProblem],
  );

  const execute = useCallback(
    async ({ run, write }: Attempt): Promise<WriteOutcome> => {
      try {
        beforeSend?.();
        const next = await run();
        if (!isCurrent()) return { kind: "skipped" };
        latest.current = next;
        failed.current = null;
        storedOverRef.current = shown.current;
        setStoredOver(shown.current);
        onStored(next);
        setNotice(null);
        counter.current += 1;
        setFocusRequest({
          id: counter.current,
          key: write.focusKey,
          revisions: {
            input: next.inputRevision,
            draft: next.draft.draftRevision,
          },
        });
        setAnnouncement({ id: counter.current, message: write.message });
        return { kind: "stored" };
      } catch (error) {
        if (!isCurrent()) return { kind: "skipped" };
        const problem = describePlanningProblem(error);
        const shared = applySharedProblem(problem);
        if (shared) return shared;
        switch (problem.kind) {
          case "invalidInput":
            if (!write.inline) {
              setNotice({ kind: "rejected" });
              setRejections((count) => count + 1);
              const key = write.rejectedFocusKey ?? write.focusKey;
              setRejected(({ count }) => ({ count: count + 1, key }));
              counter.current += 1;
              setFocusRequest({
                id: counter.current,
                key: write.rejectedFocusKey ?? write.focusKey,
              });
            }
            return { kind: "rejected", errors: problem.errors };
          default: {
            const unavailable = problem.kind === "unavailable";
            if (!write.inline) {
              failed.current = { run, write };
              setNotice({ kind: "failed", unavailable });
            }
            return { kind: "failed", unavailable };
          }
        }
      }
    },
    [isCurrent, onStored, applySharedProblem, beforeSend],
  );

  const enqueue = useCallback(
    (task: () => Promise<WriteOutcome>): Promise<WriteOutcome> => {
      running.current += 1;
      setPending((count) => count + 1);
      const done = queue.current.then(task).finally(() => {
        running.current -= 1;
        setPending((count) => count - 1);
      });
      queue.current = done.then(
        () => undefined,
        () => undefined,
      );
      return done;
    },
    [],
  );

  const submit = useCallback(
    (write: DraftWrite) =>
      enqueue(async () => {
        if (halted.current) return { kind: "skipped" };
        const current = latest.current;
        return execute({ run: () => write.send(current), write });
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
  const isBusy = useCallback(
    () => running.current > 0 || storedOverRef.current === shown.current,
    [],
  );

  return {
    submit,
    retry,
    resume,
    reportProblem,
    isBusy,
    /** A write runs, or its response is not shown yet. */
    busy: pending > 0 || waiting,
    notice,
    focusRequest,
    announcement,
    /** Counts rejected writes, so edited fields can return to stored values. */
    rejections,
    rejected,
  };
}
