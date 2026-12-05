import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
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
import { PlaceDetailsPage } from "./pages/PlaceDetailsPage";

function renderDetails(placeId: string, locale: "vi" | "en" = "en") {
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
  const httpClient = createHttpClient({
    baseUrl: PLACES_BASE_URL,
    sessionManager: createSessionManager({ baseUrl: PLACES_BASE_URL }),
  });
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <LocaleProvider>
        <MemoryRouter>
          <PlaceDetailsPage
            httpClient={httpClient}
            placeId={placeId}
            mapTileUrl="https://tiles.test/{z}/{x}/{y}.png"
          />
        </MemoryRouter>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

/** Answers each request with the next response; the last one repeats. */
function serveSequence(...responses: Array<() => Response>) {
  const paths: string[] = [];
  server.use(
    http.get(`${PLACES_BASE_URL}/places/*`, ({ request }) => {
      paths.push(new URL(request.url).pathname);
      const respond = responses[Math.min(paths.length, responses.length) - 1];
      return respond();
    }),
  );
  return paths;
}

const notFound = () =>
  HttpResponse.json(problemBody("place-not-found", 404), { status: 404 });
const unavailable = () =>
  HttpResponse.json(problemBody("places-unavailable", 503), { status: 503 });
const serverError = () =>
  HttpResponse.json(problemBody("internal-error", 500), { status: 500 });
const found = () => HttpResponse.json(placeDetails("p002"));

beforeEach(() => {
  document.title = "";
});

describe("Not Found (T05.5-A)", () => {
  it("shows the Not Found screen with a focused heading, a title and one link to Discover", async () => {
    serveSequence(notFound);

    renderDetails("p999");

    const heading = await screen.findByRole("heading", {
      level: 1,
      name: "Place not found",
    });
    expect(heading).toHaveFocus();
    expect(document.title).toBe("Place not found · TripMind");
    expect(
      screen.getByText("This place is not in the current checked places."),
    ).toBeVisible();
    const links = screen.getAllByRole("link");
    expect(links).toHaveLength(1);
    expect(links[0]).toHaveAccessibleName("Back to Discover");
    expect(links[0]).toHaveAttribute("href", "/places");
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("requests an ID containing a slash encoded and shows the same screen", async () => {
    const paths = serveSequence(notFound);

    renderDetails("a/b");

    expect(
      await screen.findByRole("heading", { level: 1, name: "Place not found" }),
    ).toBeVisible();
    expect(paths).toEqual(["/places/a%2Fb"]);
  });

  it("shows the Vietnamese text in Vietnamese", async () => {
    serveSequence(notFound);

    renderDetails("p999", "vi");

    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Không tìm thấy địa điểm",
      }),
    ).toBeVisible();
    expect(
      screen.getByRole("link", { name: "Về trang khám phá" }),
    ).toHaveAttribute("href", "/places");
  });
});

describe("Unavailable and error (T05.5-B)", () => {
  it("shows the unavailable notice, distinct from Not Found, and recovers with Try again", async () => {
    const user = userEvent.setup();
    const paths = serveSequence(unavailable, found);

    renderDetails("p002");

    const heading = await screen.findByRole("heading", {
      level: 1,
      name: "Places are temporarily unavailable",
    });
    expect(heading).toHaveFocus();
    expect(document.title).toBe(
      "Places are temporarily unavailable · TripMind",
    );
    expect(screen.queryByText("Place not found")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Try again" }));

    expect(
      await screen.findByRole("heading", { level: 1, name: "Place p002" }),
    ).toHaveFocus();
    expect(paths).toHaveLength(2);
    expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
  });

  it("shows the error notice for a server error and recovers with Try again", async () => {
    const user = userEvent.setup();
    const paths = serveSequence(serverError, found);

    renderDetails("p002");

    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Place could not be loaded",
      }),
    ).toHaveFocus();
    expect(screen.queryByText("Places are temporarily unavailable")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Try again" }));

    expect(
      await screen.findByRole("heading", { level: 1, name: "Place p002" }),
    ).toBeVisible();
    expect(paths).toHaveLength(2);
  });

  it("shows the error notice when the request cannot be sent", async () => {
    serveSequence(() => HttpResponse.error());

    renderDetails("p002");

    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Place could not be loaded",
      }),
    ).toBeVisible();
  });

  it("keeps the notice and offers Try again again when the retry fails", async () => {
    const user = userEvent.setup();
    const paths = serveSequence(serverError, serverError);

    renderDetails("p002");
    await user.click(await screen.findByRole("button", { name: "Try again" }));

    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Place could not be loaded",
      }),
    ).toBeVisible();
    expect(screen.getByRole("button", { name: "Try again" })).toBeEnabled();
    expect(paths).toHaveLength(2);
  });
});
