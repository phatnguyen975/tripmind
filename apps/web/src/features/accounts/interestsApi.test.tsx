import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import type { ReactNode } from "react";
import { describe, expect, it } from "vitest";
import { server } from "../../../tests/support/server";
import {
  ApiError,
  createHttpClient,
  createSessionManager,
  type SessionPayload,
} from "@/shared/api";
import {
  getMyInterests,
  myInterestsQueryKey,
  replaceMyInterests,
  useMyInterestsQuery,
  useReplaceMyInterestsMutation,
} from "./api/accountsApi";

const BASE_URL = "http://127.0.0.1:8080";

function session(accountId: string, accessToken: string): SessionPayload {
  return {
    outcome: "signedIn",
    accessToken,
    expiresIn: 600,
    account: {
      id: accountId,
      role: "member",
      displayName: "Linh",
      avatarUrl: null,
    },
  };
}

function createTestClient(accountId = "account-a", token = "token-a") {
  const sessionManager = createSessionManager({ baseUrl: BASE_URL });
  sessionManager.setSession(session(accountId, token));
  const httpClient = createHttpClient({ baseUrl: BASE_URL, sessionManager });
  return { httpClient, sessionManager };
}

function createQueryClient() {
  return new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
}

function providerWrapper(queryClient: QueryClient) {
  return function Wrapper({ children }: { children: ReactNode }) {
    return (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
  };
}

describe("private interests API", () => {
  it("reads the signed-in member's interests with a bearer token", async () => {
    server.use(
      http.get(`${BASE_URL}/accounts/me/interests`, ({ request }) => {
        expect(request.headers.get("Authorization")).toBe("Bearer token-a");
        return HttpResponse.json({ interestTags: ["architecture"] });
      }),
    );

    const { httpClient } = createTestClient();

    await expect(getMyInterests(httpClient)).resolves.toEqual({
      interestTags: ["architecture"],
    });
  });

  it("replaces the complete list and parses the saved result", async () => {
    let sentBody: unknown;
    server.use(
      http.put(`${BASE_URL}/accounts/me/interests`, async ({ request }) => {
        sentBody = await request.json();
        return HttpResponse.json({
          interestTags: ["architecture", "street food"],
        });
      }),
    );

    const { httpClient } = createTestClient();

    await expect(
      replaceMyInterests(httpClient, ["architecture", "street food"]),
    ).resolves.toEqual({
      interestTags: ["architecture", "street food"],
    });
    expect(sentBody).toEqual({
      interestTags: ["architecture", "street food"],
    });
  });

  it("propagates RFC 9457 access failures", async () => {
    server.use(
      http.get(`${BASE_URL}/accounts/me/interests`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:access-denied",
            title: "Account is not eligible for this operation",
            status: 403,
            detail: "Your account cannot perform this action.",
          },
          {
            status: 403,
            headers: { "Content-Type": "application/problem+json" },
          },
        ),
      ),
    );

    const { httpClient } = createTestClient();

    const error = await getMyInterests(httpClient).catch((err) => err);
    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({ status: 403 });
  });

  it("keeps cached interests scoped to the signed-in account", async () => {
    server.use(
      http.get(`${BASE_URL}/accounts/me/interests`, ({ request }) => {
        const token = request.headers.get("Authorization");
        return HttpResponse.json({
          interestTags:
            token === "Bearer token-a" ? ["architecture"] : ["food"],
        });
      }),
    );

    const queryClient = createQueryClient();
    const { httpClient, sessionManager } = createTestClient();
    const { result, rerender } = renderHook(
      ({ accountId }: { accountId: string }) =>
        useMyInterestsQuery(httpClient, accountId),
      {
        wrapper: providerWrapper(queryClient),
        initialProps: { accountId: "account-a" },
      },
    );

    await waitFor(() => {
      expect(result.current.data).toEqual({ interestTags: ["architecture"] });
    });

    sessionManager.setSession(session("account-b", "token-b"));
    rerender({ accountId: "account-b" });

    await waitFor(() => {
      expect(result.current.data).toEqual({ interestTags: ["food"] });
    });
    expect(queryClient.getQueryData(myInterestsQueryKey("account-a"))).toEqual({
      interestTags: ["architecture"],
    });
    expect(queryClient.getQueryData(myInterestsQueryKey("account-b"))).toEqual({
      interestTags: ["food"],
    });
  });

  it("updates the account-scoped query after a successful replacement", async () => {
    server.use(
      http.put(`${BASE_URL}/accounts/me/interests`, () =>
        HttpResponse.json({ interestTags: ["architecture"] }),
      ),
    );

    const queryClient = createQueryClient();
    const { httpClient } = createTestClient();
    const { result } = renderHook(
      () => useReplaceMyInterestsMutation(httpClient, "account-a"),
      { wrapper: providerWrapper(queryClient) },
    );

    await act(async () => {
      await result.current.mutateAsync(["architecture"]);
    });

    expect(queryClient.getQueryData(myInterestsQueryKey("account-a"))).toEqual({
      interestTags: ["architecture"],
    });
  });
});
