import { createParser } from "eventsource-parser";
import { ApiError, type HttpClient } from "@/shared/api";
import type { SupportedLocale } from "@/shared/i18n";
import { agentRunSchema, type AgentRun } from "./agentRunSchemas";
import { runPath } from "./agentRunsApi";

/**
 * How a stream ended: the server closed it, the connection broke, the server
 * went silent, or it sent a progress event that cannot be trusted.
 */
export type AgentStreamEnd = "ended" | "interrupted" | "stalled" | "unreadable";

/** The server sends an event or a heartbeat at least every 15 seconds. */
const STALL_MS = 45_000;

// A body that stops anywhere else stops inside an event.
const blankLineAtEnd = /(\n\n|\r\r|\n\r\n)$/;

function readSnapshot(data: string): AgentRun | undefined {
  try {
    return agentRunSchema.safeParse(JSON.parse(data)).data;
  } catch {
    return undefined;
  }
}

/**
 * Follows the saved progress of a run until the stream ends. A refusal before
 * the stream starts rejects with its `ApiError`. Aborting the signal rejects
 * with the abort reason, and no further progress is delivered.
 */
export async function streamAgentRunProgress(
  client: HttpClient,
  sessionId: string,
  runId: string,
  {
    locale,
    signal,
    onProgress,
  }: {
    locale: SupportedLocale;
    signal: AbortSignal;
    /** Receives each saved snapshot; its `progressRevision` is the event id. */
    onProgress: (run: AgentRun) => void;
  },
): Promise<AgentStreamEnd> {
  signal.throwIfAborted();
  const request = new AbortController();
  let reader: ReadableStreamDefaultReader<Uint8Array> | undefined;
  let stopped = undefined as "aborted" | "stalled" | "unreadable" | undefined;
  const stop = (reason: NonNullable<typeof stopped>) => {
    stopped ??= reason;
    request.abort();
    // A cancelled read ends as done, so `stopped` keeps the reason.
    void reader?.cancel().catch(() => {});
  };
  const abort = () => stop("aborted");

  let stallTimer: ReturnType<typeof setTimeout> | undefined;
  const awaitSignOfLife = () => {
    clearTimeout(stallTimer);
    stallTimer = setTimeout(() => stop("stalled"), STALL_MS);
  };

  const parser = createParser({
    onComment: awaitSignOfLife,
    onEvent: ({ event, id, data }) => {
      // One chunk can hold several events; none follows a stop.
      if (stopped) return;
      awaitSignOfLife();
      if (event !== "progress") return;
      const run = readSnapshot(data);
      if (run && id === String(run.progressRevision)) onProgress(run);
      else stop("unreadable");
    },
  });

  let tail = "";
  signal.addEventListener("abort", abort);
  try {
    awaitSignOfLife();
    const response = await client.open(`${runPath(sessionId, runId)}/events`, {
      auth: true,
      headers: { Accept: "text/event-stream", "Accept-Language": locale },
      signal: request.signal,
    });
    awaitSignOfLife();
    reader = response.body?.getReader();
    const decoder = new TextDecoder();
    while (reader && !stopped) {
      const { done, value } = await reader.read();
      const text = decoder.decode(value, { stream: !done });
      tail = (tail + text).slice(-3);
      parser.feed(text);
      if (done) break;
    }
  } catch (error) {
    if (!stopped) {
      if (error instanceof ApiError) throw error;
      return "interrupted";
    }
  } finally {
    clearTimeout(stallTimer);
    signal.removeEventListener("abort", abort);
  }

  if (stopped === "aborted") throw signal.reason;
  if (stopped) return stopped;
  const complete = reader && (tail === "" || blankLineAtEnd.test(tail));
  return complete ? "ended" : "interrupted";
}
