import { z } from "zod";

export const accountRoleSchema = z.enum(["member", "business", "admin"]);
export type AccountRole = z.infer<typeof accountRoleSchema>;

export const sessionAccountSchema = z.object({
  id: z.string(),
  role: accountRoleSchema,
  displayName: z.string(),
  email: z.string().email().optional(),
  avatarUrl: z.string().nullable(),
});

export const sessionPayloadSchema = z.object({
  outcome: z.literal("signedIn"),
  accessToken: z.string().min(1),
  expiresIn: z.number().int().positive(),
  account: sessionAccountSchema,
});

export type SessionAccount = z.infer<typeof sessionAccountSchema>;
export type SessionPayload = z.infer<typeof sessionPayloadSchema>;

export interface SessionSnapshot {
  accessToken: string | null;
  expiresAt: number | null;
  account: SessionAccount | null;
  generation: number;
}

type SessionChange = "fresh" | "renewal";
type SessionListener = (
  snapshot: SessionSnapshot,
  change: SessionChange,
) => void;

type BroadcastMessage =
  | { type: "session"; payload: SessionPayload; change?: SessionChange }
  | { type: "signedOut" };

const CHANNEL_NAME = "tripmind-session-sync";
const LOCK_NAME = "tripmind-session-renewal";

export interface SessionManagerOptions {
  baseUrl: string;
  onSessionLost?: () => void;
  fetchImpl?: typeof fetch;
}

export interface SessionManager {
  getSnapshot: () => SessionSnapshot;
  subscribe: (listener: SessionListener) => () => void;
  setSession: (payload: SessionPayload) => void;
  clearSession: (options?: {
    broadcast?: boolean;
    notifyLost?: boolean;
  }) => void;
  renewSession: (options?: {
    silent?: boolean;
  }) => Promise<SessionPayload | null>;
  destroy: () => void;
}

/**
 * Coordinates in-memory access tokens, Web Locks + BroadcastChannel renewal,
 * and cross-tab sign-out state cleanup.
 */
export function createSessionManager({
  baseUrl,
  onSessionLost,
  fetchImpl = fetch,
}: SessionManagerOptions): SessionManager {
  let snapshot: SessionSnapshot = {
    accessToken: null,
    expiresAt: null,
    account: null,
    generation: 0,
  };

  const listeners = new Set<SessionListener>();
  let inflightRenewal: {
    generation: number;
    promise: Promise<SessionPayload | null>;
  } | null = null;

  const channel =
    typeof BroadcastChannel !== "undefined"
      ? new BroadcastChannel(CHANNEL_NAME)
      : null;

  const notify = (change: SessionChange) => {
    for (const listener of listeners) {
      listener(snapshot, change);
    }
  };

  const applySession = (
    payload: SessionPayload,
    broadcast: boolean,
    change: SessionChange,
  ) => {
    snapshot = {
      accessToken: payload.accessToken,
      expiresAt: Date.now() + payload.expiresIn * 1000,
      account: payload.account,
      generation:
        snapshot.generation +
        (change === "fresh" ||
        (snapshot.account !== null &&
          snapshot.account.id !== payload.account.id)
          ? 1
          : 0),
    };
    notify(change);
    if (broadcast && channel) {
      const msg: BroadcastMessage = { type: "session", payload, change };
      channel.postMessage(msg);
    }
  };

  const clearSession: SessionManager["clearSession"] = (options) => {
    const broadcast = options?.broadcast ?? true;
    const notifyLost = options?.notifyLost ?? false;

    snapshot = {
      accessToken: null,
      expiresAt: null,
      account: null,
      generation: snapshot.generation + 1,
    };
    notify("fresh");

    if (broadcast && channel) {
      const msg: BroadcastMessage = { type: "signedOut" };
      channel.postMessage(msg);
    }
    if (notifyLost) {
      onSessionLost?.();
    }
  };

  if (channel) {
    channel.addEventListener("message", (event: MessageEvent<unknown>) => {
      const data = event.data as BroadcastMessage | null;
      if (!data || typeof data !== "object") return;
      if (data.type === "session") {
        const parsed = sessionPayloadSchema.safeParse(data.payload);
        if (parsed.success) {
          applySession(
            parsed.data,
            false,
            data.change === "renewal" ? "renewal" : "fresh",
          );
        }
      } else if (data.type === "signedOut") {
        clearSession({ broadcast: false, notifyLost: true });
      }
    });
  }

  const performRenewal = async (
    silent = false,
    generation: number,
  ): Promise<SessionPayload | null> => {
    if (snapshot.generation !== generation) return null;
    const hadSession = snapshot.accessToken !== null;
    try {
      const response = await fetchImpl(`${baseUrl}/accounts/session/renewal`, {
        method: "POST",
        credentials: "include",
      });

      if (snapshot.generation !== generation) return null;

      if (!response.ok) {
        clearSession({
          broadcast: hadSession,
          notifyLost: !silent && hadSession,
        });
        return null;
      }

      const json: unknown = await response.json();
      if (snapshot.generation !== generation) return null;
      const parsed = sessionPayloadSchema.safeParse(json);
      if (!parsed.success) {
        clearSession({
          broadcast: hadSession,
          notifyLost: !silent && hadSession,
        });
        return null;
      }

      applySession(parsed.data, true, "renewal");
      return parsed.data;
    } catch {
      if (snapshot.generation !== generation) return null;
      clearSession({
        broadcast: hadSession,
        notifyLost: !silent && hadSession,
      });
      return null;
    }
  };

  const renewSession = (options?: {
    silent?: boolean;
  }): Promise<SessionPayload | null> => {
    const generation = snapshot.generation;
    if (inflightRenewal?.generation === generation) {
      return inflightRenewal.promise;
    }

    const runWithLock = async (): Promise<SessionPayload | null> => {
      if (typeof navigator !== "undefined" && navigator.locks?.request) {
        return navigator.locks.request(LOCK_NAME, () =>
          performRenewal(options?.silent, generation),
        );
      }
      return performRenewal(options?.silent, generation);
    };

    const promise = runWithLock().finally(() => {
      if (inflightRenewal?.promise === promise) inflightRenewal = null;
    });
    inflightRenewal = { generation, promise };

    return promise;
  };

  return {
    getSnapshot: () => snapshot,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    setSession: (payload) => applySession(payload, true, "fresh"),
    clearSession,
    renewSession,
    destroy: () => {
      listeners.clear();
      channel?.close();
    },
  };
}
