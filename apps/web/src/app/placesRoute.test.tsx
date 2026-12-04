import { render, screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import {
  filterOptions,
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
