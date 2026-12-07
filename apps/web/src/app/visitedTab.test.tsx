import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it } from "vitest";
import { server } from "../../tests/support/server";
import { AppProviders } from "@/app/providers/AppProviders";
import { MyPlacesRoute } from "@/app/routes/placesRoutes";

function mockMemberSession() {
  server.use(
    http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
      HttpResponse.json({
        outcome: "signedIn",
        accessToken: "token-1",
        expiresIn: 900,
        account: {
          id: "acc-member",
          displayName: "Lan",
          role: "member",
          avatarUrl: null,
        },
      }),
    ),
  );
}

function renderVisitedTab(locale: "vi" | "en" = "en") {
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={["/my-places?tab=visited"]}>
      <AppProviders>
        <Routes>
          <Route path="/my-places" element={<MyPlacesRoute />} />
          <Route path="/places" element={<p>Discover stub</p>} />
          <Route path="/places/:placeId" element={<p>Details stub</p>} />
          <Route path="/signin" element={<p>Sign in stub</p>} />
        </Routes>
      </AppProviders>
    </MemoryRouter>,
  );
}

describe("Visited tab (FEAT-005-T06.3)", () => {
  it("loads all pages of visited places, renders map and numbered list, and synchronizes selection", async () => {
    mockMemberSession();
    server.use(
      http.get("http://127.0.0.1:8080/visited-places", ({ request }) => {
        const cursor = new URL(request.url).searchParams.get("cursor");
        if (!cursor) {
          return HttpResponse.json({
            items: [
              {
                id: "p002",
                nameVi: "Bảo tàng",
                nameEn: "Museum",
                location: {
                  latitude: 10.77,
                  longitude: 106.7,
                  precision: "poi",
                },
                visitCount: 2,
                lastCheckedInAt: "2026-12-08T04:00:00Z",
                myRating: { stars: 4, ratedAt: "2026-12-08T05:30:00Z" },
                available: true,
              },
            ],
            nextCursor: "page-2",
          });
        }
        return HttpResponse.json({
          items: [
            {
              id: "p054",
              nameVi: "Đường Sách",
              nameEn: null,
              location: {
                latitude: 10.78,
                longitude: 106.699,
                precision: "street",
              },
              visitCount: 1,
              lastCheckedInAt: "2026-12-07T04:00:00Z",
              myRating: null,
              available: true,
            },
          ],
          nextCursor: null,
        });
      }),
    );

    const user = userEvent.setup();
    renderVisitedTab("en");

    const firstPlaceLink = await screen.findByRole("link", { name: "Museum" });
    expect(firstPlaceLink).toHaveAttribute("href", "/places/p002");
    expect(screen.getByText("4/5 stars")).toBeVisible();
    expect(screen.getByText("Not rated")).toBeVisible();
    expect(
      screen.getByText("Approximate location based on the street."),
    ).toBeVisible();

    const listBtn2 = screen.getByRole("button", {
      name: "2. Show Đường Sách on the map",
    });
    expect(listBtn2).toHaveAttribute("aria-pressed", "false");

    await user.click(listBtn2);
    expect(listBtn2).toHaveAttribute("aria-pressed", "true");
    expect(
      await screen.findByRole("button", { name: "2. Đường Sách" }),
    ).toHaveAttribute("aria-pressed", "true");
  });

  it("renders empty state without a map and error state with focused Try again", async () => {
    mockMemberSession();
    server.use(
      http.get("http://127.0.0.1:8080/visited-places", () =>
        HttpResponse.json({ items: [], nextCursor: null }),
      ),
    );

    const emptyView = renderVisitedTab("en");
    expect(
      await screen.findByRole("heading", { name: "No visited places yet" }),
    ).toBeVisible();
    expect(
      screen.getByRole("link", { name: "Discover places" }),
    ).toHaveAttribute("href", "/places");
    expect(
      screen.queryByRole("group", { name: "Visited places map" }),
    ).not.toBeInTheDocument();
    emptyView.unmount();

    server.use(
      http.get("http://127.0.0.1:8080/visited-places", () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:internal-error",
            title: "Server error",
            status: 500,
            detail: "Boom",
          },
          { status: 500 },
        ),
      ),
    );

    renderVisitedTab("en");
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Could not load your places");
    expect(screen.getByRole("button", { name: "Try again" })).toHaveFocus();
  });

  it("renders retired places without a link while keeping visits and rating visible and showing no-active-release notice", async () => {
    mockMemberSession();
    server.use(
      http.get("http://127.0.0.1:8080/visited-places", () =>
        HttpResponse.json({
          items: [
            {
              id: "p019",
              nameVi: "Quán Ăn Cũ",
              nameEn: "Retired Eatery",
              location: { latitude: 10.77, longitude: 106.7, precision: "poi" },
              visitCount: 1,
              lastCheckedInAt: "2026-12-01T01:00:00Z",
              myRating: { stars: 3, ratedAt: "2026-12-01T02:00:00Z" },
              available: false,
            },
          ],
          nextCursor: null,
        }),
      ),
    );

    renderVisitedTab("en");

    expect(await screen.findByText("Retired Eatery")).toBeVisible();
    expect(
      screen.queryByRole("link", { name: "Retired Eatery" }),
    ).not.toBeInTheDocument();
    expect(screen.getByText("No longer available")).toBeVisible();
    expect(screen.getByText("3/5 stars")).toBeVisible();
    expect(screen.getByRole("status")).toHaveTextContent(
      "Place data is temporarily unavailable.",
    );
  });
});
