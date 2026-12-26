import {
  onlineManager,
  QueryClient,
  QueryClientProvider,
} from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { delay, http, HttpResponse } from "msw";
import type { ReactNode } from "react";
import toast from "react-hot-toast";
import { describe, expect, it, vi } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { server } from "../../../../tests/support/server";
import { useReleaseRevision } from "./useReleaseRevision";

const api = "http://127.0.0.1:8080";
const SHA = "07f990eff2e17a8e1ce24cb2ddcb896e39bc8903";
const OTHER = "e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4";

const buildOf = (apiVersion: string, revision = SHA) => ({
  apiVersion,
  revision,
  shortRevision: revision === "dev" ? "dev" : revision.slice(0, 8),
  builtAt: revision === "dev" ? null : "2026-12-19T12:20:00Z",
});

const answers =
  (apiVersion: string, revision = SHA) =>
  () =>
    HttpResponse.json(buildOf(apiVersion, revision));
const failsWith500 = () => new HttpResponse(null, { status: 500 });

/** Serves GET /version with `respond` and counts the requests. */
function serve(respond: () => Response) {
  const requests = { count: 0 };
  server.use(
    http.get(`${api}/version`, () => {
      requests.count++;
      return respond();
    }),
  );
  return requests;
}

/**
 * Renders the hook on a Query Client with the library defaults, which retry,
 * so the hook's own settings are what is under test.
 */
function renderRevision(webApiVersion: string, fetchImpl?: typeof fetch) {
  const client = createHttpClient({
    baseUrl: api,
    sessionManager: createSessionManager({ baseUrl: api }),
    fetchImpl,
  });
  const queryClient = new QueryClient();
  return renderHook(() => useReleaseRevision({ client, webApiVersion }), {
    wrapper: ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    ),
  });
}

describe("useReleaseRevision", () => {
  it.each([
    ["the same API version and SHA", "0.1.0", "0.1.0", SHA, "matched"],
    [
      "the same API version with different SHAs",
      "0.1.0",
      "0.1.0",
      OTHER,
      "matched",
    ],
    [
      "the same API version with an unbuilt backend",
      "0.1.0",
      "0.1.0",
      "dev",
      "matched",
    ],
    ["a different API version", "0.2.0", "0.1.0", SHA, "mismatch"],
    [
      "a different API version and different SHA",
      "0.2.0",
      "0.1.0",
      OTHER,
      "mismatch",
    ],
  ])("compares %s", async (_case, webApi, backendApi, backendRev, status) => {
    serve(answers(backendApi, backendRev));

    const { result } = renderRevision(webApi);

    await waitFor(() => expect(result.current.status).toBe(status));
    expect(result.current.backend).toEqual(buildOf(backendApi, backendRev));
  });

  it.each<[string, () => Response]>([
    ["a network error", () => HttpResponse.error()],
    ["a 500", failsWith500],
    ["a body outside the contract", () => HttpResponse.json({ revision: 1 })],
  ])("is unavailable after %s, without retry or toast", async (_case, fail) => {
    const toastError = vi.spyOn(toast, "error");
    const requests = serve(fail);

    const { result } = renderRevision("0.1.0");

    await waitFor(() => expect(result.current.status).toBe("unavailable"));
    expect(result.current.backend).toBeNull();
    expect(requests.count).toBe(1);
    expect(toastError).not.toHaveBeenCalled();
    toastError.mockRestore();
  });

  it("gives up on a silent backend, so that recheck reads it again", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      let requests = 0;
      server.use(
        http.get(`${api}/version`, async () => {
          requests++;
          await delay("infinite");
          return new HttpResponse(null);
        }),
      );
      const { result } = renderRevision("0.1.0");

      await act(() => vi.advanceTimersByTimeAsync(9_000));
      expect(result.current.status).toBeNull();
      await act(() => vi.advanceTimersByTimeAsync(1_000));
      await waitFor(() => expect(result.current.status).toBe("unavailable"));
      expect(result.current.backend).toBeNull();
      expect(requests).toBe(1);

      const later = serve(answers("0.1.0"));
      act(() => void result.current.recheck());

      await waitFor(() => expect(result.current.status).toBe("matched"));
      expect(later.count).toBe(1);
    } finally {
      vi.useRealTimers();
    }
  });

  it("aborts the read when nothing waits for it any more", async () => {
    server.use(
      http.get(`${api}/version`, async () => {
        await delay("infinite");
        return new HttpResponse(null);
      }),
    );
    const fetchImpl = vi.fn<typeof fetch>((...args) => fetch(...args));
    const { unmount } = renderRevision("0.1.0", fetchImpl);
    await waitFor(() => expect(fetchImpl).toHaveBeenCalledTimes(1));
    const signal = fetchImpl.mock.calls[0][1]?.signal;
    expect(signal?.aborted).toBe(false);

    unmount();

    expect(signal?.aborted).toBe(true);
  });

  // The network mode of a query decides what it does while the browser says it
  // is offline; the request itself then fails as any other network error.
  it("is unavailable when the first read is made offline", async () => {
    onlineManager.setOnline(false);
    try {
      serve(() => HttpResponse.error());

      const { result } = renderRevision("0.1.0");

      await waitFor(() => expect(result.current.status).toBe("unavailable"));
      expect(result.current.backend).toBeNull();
    } finally {
      onlineManager.setOnline(true);
    }
  });

  it("drops the earlier answer on a recheck made offline", async () => {
    serve(answers("0.1.0"));
    const { result } = renderRevision("0.1.0");
    await waitFor(() => expect(result.current.status).toBe("matched"));
    onlineManager.setOnline(false);
    try {
      serve(() => HttpResponse.error());

      act(() => void result.current.recheck());

      await waitFor(() => expect(result.current.status).toBe("unavailable"));
      expect(result.current.backend).toBeNull();
    } finally {
      onlineManager.setOnline(true);
    }
  });

  it("reads again on recheck and updates from the new answer", async () => {
    serve(failsWith500);
    const { result } = renderRevision("0.1.0");
    expect(result.current.status).toBeNull();
    await waitFor(() => expect(result.current.status).toBe("unavailable"));

    const requests = serve(answers("0.1.0"));
    act(() => void result.current.recheck());

    await waitFor(() => expect(result.current.status).toBe("matched"));
    expect(requests.count).toBe(1);
  });

  it("drops the earlier backend revision when a recheck fails", async () => {
    serve(answers("0.1.0"));
    const { result } = renderRevision("0.1.0");
    await waitFor(() => expect(result.current.status).toBe("matched"));

    serve(failsWith500);
    act(() => void result.current.recheck());

    await waitFor(() => expect(result.current.status).toBe("unavailable"));
    expect(result.current.backend).toBeNull();
  });

  it.each<[string, () => Response, string]>([
    ["the same API version", answers("0.1.0", OTHER), "matched"],
    ["a different API version", answers("0.2.0", SHA), "mismatch"],
    ["a failure", failsWith500, "unavailable"],
  ])(
    "resolves a recheck with the parity of %s",
    async (_case, next, status) => {
      serve(answers("0.1.0"));
      const { result } = renderRevision("0.1.0");
      await waitFor(() => expect(result.current.status).toBe("matched"));

      serve(next);
      let found: unknown;
      await act(async () => {
        found = await result.current.recheck();
      });

      expect(found).toBe(status);
    },
  );
});
