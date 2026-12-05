import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { beforeEach, describe, expect, it } from "vitest";
import {
  placeDetails,
  PLACES_BASE_URL,
  problemBody,
} from "../../../tests/support/places";
import { server } from "../../../tests/support/server";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { placesQueryKeys } from "./api/placesApi";
import { PlaceDetailsPage } from "./pages/PlaceDetailsPage";

// A place that was shown before is read again: by reopening it, or by a read
// that the test starts while the page is open. The latest read decides.

const PLACE_ID = "p002";

function setup() {
  localStorage.clear();
  localStorage.setItem("tripmind-locale", "en");
  const httpClient = createHttpClient({
    baseUrl: PLACES_BASE_URL,
    sessionManager: createSessionManager({ baseUrl: PLACES_BASE_URL }),
  });
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const open = () =>
    render(
      <QueryClientProvider client={queryClient}>
        <LocaleProvider>
          <MemoryRouter>
            <PlaceDetailsPage
              httpClient={httpClient}
              placeId={PLACE_ID}
              mapTileUrl="https://tiles.test/{z}/{x}/{y}.png"
            />
          </MemoryRouter>
        </LocaleProvider>
      </QueryClientProvider>,
    );
  /** Reads the place again while its page stays open. */
  const readAgain = () =>
    act(() =>
      queryClient.invalidateQueries({
        queryKey: placesQueryKeys.detail(PLACE_ID),
      }),
    );
  return { open, readAgain, queryClient };
}

/** Answers each request with the next response; the last one repeats. */
function serveSequence(...responses: Array<() => Response>) {
  let calls = 0;
  server.use(
    http.get(`${PLACES_BASE_URL}/places/*`, () => {
      calls += 1;
      return responses[Math.min(calls, responses.length) - 1]();
    }),
  );
  return () => calls;
}

const found = () => HttpResponse.json(placeDetails(PLACE_ID));
const notFound = () =>
  HttpResponse.json(problemBody("place-not-found", 404), { status: 404 });
const unavailable = () =>
  HttpResponse.json(problemBody("places-unavailable", 503), { status: 503 });
const serverError = () =>
  HttpResponse.json(problemBody("internal-error", 500), { status: 500 });
const networkFailure = () => HttpResponse.error();
const invalidBody = () => HttpResponse.json({ unexpected: true });

const FACTS_HEADING = { level: 1, name: "Place p002" } as const;

beforeEach(() => {
  document.title = "";
});

describe("A later read answers 404 (T05.9-A)", () => {
  it("shows Not Found with its link to Discover and none of the earlier facts", async () => {
    const { open, readAgain } = setup();
    const calls = serveSequence(found, notFound);
    open();
    expect(
      await screen.findByRole("heading", FACTS_HEADING),
    ).toBeInTheDocument();

    await readAgain();

    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Place not found",
      }),
    ).toHaveFocus();
    expect(calls()).toBe(2);
    expect(document.title).toBe("Place not found · TripMind");
    expect(screen.queryByRole("heading", FACTS_HEADING)).toBeNull();
    expect(screen.queryByText("Place p002")).toBeNull();
    expect(
      screen.getByRole("link", { name: "Back to Discover" }),
    ).toHaveAttribute("href", "/places");
    expect(screen.getAllByRole("link")).toHaveLength(1);
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("drops the earlier read, so opening the place again starts from loading and shows Not Found again", async () => {
    const { open, readAgain, queryClient } = setup();
    const calls = serveSequence(found, notFound);
    const first = open();
    await screen.findByRole("heading", FACTS_HEADING);
    await readAgain();
    await screen.findByRole("heading", { name: "Place not found" });

    first.unmount();

    expect(queryClient.getQueryData(placesQueryKeys.detail(PLACE_ID))).toBe(
      undefined,
    );
    open();
    expect(screen.getByRole("status")).toBeInTheDocument();
    expect(screen.queryByText("Place p002")).toBeNull();
    expect(
      await screen.findByRole("heading", { name: "Place not found" }),
    ).toBeVisible();
    expect(screen.queryByText("Place p002")).toBeNull();
    expect(calls()).toBe(3);
  });

  it("shows the place again when a later read finds it", async () => {
    const { open, readAgain } = setup();
    serveSequence(found, notFound, found);
    open();
    await screen.findByRole("heading", FACTS_HEADING);
    await readAgain();
    await screen.findByRole("heading", { name: "Place not found" });

    await readAgain();

    expect(
      await screen.findByRole("heading", FACTS_HEADING),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("heading", { name: "Place not found" }),
    ).toBeNull();
    expect(document.title).toBe("Place p002 · TripMind");
  });
});

describe("A later read answers 503 (T05.9-B)", () => {
  it("shows the unavailable screen with Try again and Back to results, and no earlier facts", async () => {
    const { open, readAgain } = setup();
    serveSequence(found, unavailable);
    open();
    await screen.findByRole("heading", FACTS_HEADING);

    await readAgain();

    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Places are temporarily unavailable",
      }),
    ).toHaveFocus();
    expect(document.title).toBe(
      "Places are temporarily unavailable · TripMind",
    );
    expect(screen.queryByRole("heading", FACTS_HEADING)).toBeNull();
    expect(screen.queryByText("Place p002")).toBeNull();
    expect(screen.getByRole("button", { name: "Try again" })).toBeEnabled();
    expect(screen.getByRole("link", { name: /Back to results/ })).toBeVisible();
  });

  it("shows the place again with Try again once the read succeeds", async () => {
    const user = userEvent.setup();
    const { open, readAgain } = setup();
    const calls = serveSequence(found, unavailable, found);
    open();
    await screen.findByRole("heading", FACTS_HEADING);
    await readAgain();
    await user.click(await screen.findByRole("button", { name: "Try again" }));

    expect(await screen.findByRole("heading", FACTS_HEADING)).toHaveFocus();
    expect(calls()).toBe(3);
    expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
    expect(document.title).toBe("Place p002 · TripMind");
  });

  it("keeps the unavailable screen, not the earlier facts, when Try again fails with a 500", async () => {
    const user = userEvent.setup();
    const { open, readAgain } = setup();
    serveSequence(found, unavailable, serverError);
    open();
    await screen.findByRole("heading", FACTS_HEADING);
    await readAgain();
    await user.click(await screen.findByRole("button", { name: "Try again" }));

    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Try again" })).toBeEnabled(),
    );
    expect(screen.queryByText("Place p002")).toBeNull();
    expect(
      screen.getByRole("heading", {
        level: 1,
        name: "Places are temporarily unavailable",
      }),
    ).toBeVisible();
  });

  it("drops the earlier read when the page closes, so reopening starts from loading", async () => {
    const { open, readAgain, queryClient } = setup();
    serveSequence(found, unavailable, unavailable);
    const first = open();
    await screen.findByRole("heading", FACTS_HEADING);
    await readAgain();
    await screen.findByRole("heading", { name: /temporarily unavailable/ });

    first.unmount();
    open();

    expect(queryClient.getQueryData(placesQueryKeys.detail(PLACE_ID))).toBe(
      undefined,
    );
    expect(screen.getByRole("status")).toBeInTheDocument();
    expect(screen.queryByText("Place p002")).toBeNull();
    expect(
      await screen.findByRole("heading", { name: /temporarily unavailable/ }),
    ).toBeVisible();
  });
});

describe("A later read fails in a transient way (T05.9-C)", () => {
  it.each([
    ["a 500", serverError],
    ["a network error", networkFailure],
    ["a response that does not match the contract", invalidBody],
  ])(
    "keeps the last facts and shows no error screen after %s",
    async (_, failure) => {
      const { open, readAgain } = setup();
      const calls = serveSequence(found, failure);
      open();
      await screen.findByRole("heading", FACTS_HEADING);

      await readAgain();
      await waitFor(() => expect(calls()).toBe(2));

      // Let the failed read settle into the page.
      await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 50));
      });
      expect(screen.getByRole("heading", FACTS_HEADING)).toBeVisible();
      expect(
        screen.queryByRole("heading", { name: /could not be loaded/ }),
      ).toBeNull();
      expect(screen.queryByRole("heading", { name: /not found/i })).toBeNull();
      expect(screen.queryByRole("heading", { name: /unavailable/ })).toBeNull();
      expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
      expect(document.title).toBe("Place p002 · TripMind");
    },
  );

  it("keeps the last facts through a failed read and still shows a 404 that follows", async () => {
    const { open, readAgain } = setup();
    serveSequence(found, serverError, notFound);
    open();
    await screen.findByRole("heading", FACTS_HEADING);
    await readAgain();
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 50));
    });
    expect(screen.getByRole("heading", FACTS_HEADING)).toBeVisible();

    await readAgain();

    expect(
      await screen.findByRole("heading", { name: "Place not found" }),
    ).toBeVisible();
    expect(screen.queryByText("Place p002")).toBeNull();
  });
});
