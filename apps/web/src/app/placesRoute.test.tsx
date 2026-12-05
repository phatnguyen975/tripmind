import { render, screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import {
  filterOptions,
  placeDetails,
  PLACES_BASE_URL,
  searchPage,
} from "../../tests/support/places";
import { server } from "../../tests/support/server";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";

describe("Discover route (T04.2-A)", () => {
  it("opens /places for a visitor without a session, under the shared header", async () => {
    localStorage.clear();
    server.use(
      http.post(`${PLACES_BASE_URL}/accounts/session/renewal`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:renewal-rejected",
            title: "Sign in again",
            status: 401,
            detail: "No active session",
          },
          { status: 401 },
        ),
      ),
      http.get(`${PLACES_BASE_URL}/place-filter-options`, () =>
        HttpResponse.json(filterOptions()),
      ),
      http.get(`${PLACES_BASE_URL}/places`, () =>
        HttpResponse.json(searchPage(["p001"])),
      ),
    );

    render(
      <MemoryRouter initialEntries={["/places"]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );

    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Khám phá địa điểm",
      }),
    ).toBeVisible();
    expect(screen.getByRole("banner")).toContainElement(
      screen.getByRole("link", { name: "Khám phá" }),
    );
    expect(screen.getByRole("link", { name: "Khám phá" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(
      await screen.findByRole("link", { name: "Địa điểm p001" }),
    ).toBeVisible();
    expect(screen.queryByRole("heading", { name: "Đăng nhập" })).toBeNull();
  });
});

describe("Place details route (T05.2-E)", () => {
  function renderAt(path: string) {
    localStorage.clear();
    server.use(
      http.post(`${PLACES_BASE_URL}/accounts/session/renewal`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:renewal-rejected",
            title: "Sign in again",
            status: 401,
            detail: "No active session",
          },
          { status: 401 },
        ),
      ),
    );
    return render(
      <MemoryRouter initialEntries={[path]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
  }

  it("opens /places/{placeId} for a visitor without a session, with Discover marked current", async () => {
    server.use(
      http.get(`${PLACES_BASE_URL}/places/:placeId`, ({ params }) =>
        HttpResponse.json(placeDetails(String(params.placeId))),
      ),
    );

    renderAt("/places/p002");

    const heading = await screen.findByRole("heading", {
      level: 1,
      name: "Địa điểm p002",
    });
    expect(heading).toHaveFocus();
    expect(screen.getByRole("link", { name: "Khám phá" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(screen.queryByRole("heading", { name: "Đăng nhập" })).toBeNull();
    expect(document.title).toBe("Địa điểm p002 · TripMind");
  });

  it("requests the place named in the address, decoding an encoded slash once", async () => {
    const paths: string[] = [];
    server.use(
      http.get(`${PLACES_BASE_URL}/places/*`, ({ request }) => {
        paths.push(new URL(request.url).pathname);
        return HttpResponse.json(placeDetails("p002"));
      }),
    );

    renderAt("/places/a%2Fb");

    await screen.findByRole("heading", { level: 1 });
    expect(paths).toEqual(["/places/a%2Fb"]);
  });
});
