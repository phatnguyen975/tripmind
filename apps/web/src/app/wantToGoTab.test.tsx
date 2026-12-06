import { render, screen, waitFor } from "@testing-library/react";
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

function renderWantToGo(locale: "vi" | "en" = "en") {
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={["/my-places?tab=saved"]}>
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

describe("Want to go tab (FEAT-005-T06.2)", () => {
  it("lists saved places newest first with English fallback, paginates with Show more, and moves focus to first new card", async () => {
    mockMemberSession();
    server.use(
      http.get("http://127.0.0.1:8080/saved-places", ({ request }) => {
        const cursor = new URL(request.url).searchParams.get("cursor");
        if (!cursor) {
          return HttpResponse.json({
            items: [
              {
                id: "p109",
                nameVi: "Bún riêu Gánh Bến Thành - Lê Thánh Tôn",
                nameEn: null,
                type: { code: "street_food", labelVi: "Ăn vặt đường phố" },
                district: "Quận 1",
                primaryImage: null,
                savedAt: "2026-12-08T03:00:00Z",
                available: true,
              },
            ],
            nextCursor: "page-2",
          });
        }
        return HttpResponse.json({
          items: [
            {
              id: "p079",
              nameVi: "Chợ Bến Thành",
              nameEn: "Ben Thanh Market",
              type: { code: "market", labelVi: "Chợ" },
              district: "Quận 1",
              primaryImage: null,
              savedAt: "2026-12-07T02:00:00Z",
              available: true,
            },
          ],
          nextCursor: null,
        });
      }),
    );

    const user = userEvent.setup();
    renderWantToGo("en");

    const firstLink = await screen.findByRole("link", {
      name: "Bún riêu Gánh Bến Thành - Lê Thánh Tôn",
    });
    expect(firstLink).toHaveAttribute("href", "/places/p109");

    const showMore = screen.getByRole("button", { name: "Show more" });
    await user.click(showMore);

    const secondLink = await screen.findByRole("link", {
      name: "Ben Thanh Market",
    });
    expect(secondLink).toHaveFocus();
    expect(screen.getByText("Everything is shown")).toBeVisible();
  });

  it("removes a place, announces removal, and moves focus to the next Remove button", async () => {
    mockMemberSession();
    server.use(
      http.get("http://127.0.0.1:8080/saved-places", () =>
        HttpResponse.json({
          items: [
            {
              id: "p002",
              nameVi: "Bảo tàng",
              nameEn: "Museum",
              type: { code: "museum", labelVi: "Bảo tàng" },
              district: "Quận 1",
              primaryImage: null,
              savedAt: "2026-12-08T03:00:00Z",
              available: true,
            },
            {
              id: "p079",
              nameVi: "Chợ Bến Thành",
              nameEn: "Ben Thanh Market",
              type: { code: "market", labelVi: "Chợ" },
              district: "Quận 1",
              primaryImage: null,
              savedAt: "2026-12-07T02:00:00Z",
              available: true,
            },
          ],
          nextCursor: null,
        }),
      ),
      http.delete("http://127.0.0.1:8080/saved-places/p002", () => {
        return new HttpResponse(null, { status: 204 });
      }),
    );

    const user = userEvent.setup();
    renderWantToGo("en");

    const removeFirst = await screen.findByRole("button", {
      name: /^Remove.*Museum/,
    });
    await user.click(removeFirst);

    await waitFor(() => {
      expect(
        screen.queryByRole("link", { name: "Museum" }),
      ).not.toBeInTheDocument();
    });
    expect(
      screen.getByRole("button", { name: /^Remove.*Ben Thanh Market/ }),
    ).toHaveFocus();
    expect(screen.getByText("Removed Museum from Want to go.")).toBeVisible();
  });

  it("renders empty state with Discover places link and error state with focused Try again", async () => {
    mockMemberSession();
    server.use(
      http.get("http://127.0.0.1:8080/saved-places", () =>
        HttpResponse.json({ items: [], nextCursor: null }),
      ),
    );

    const emptyView = renderWantToGo("en");
    expect(
      await screen.findByRole("heading", { name: "No saved places yet" }),
    ).toBeVisible();
    expect(
      screen.getByRole("link", { name: "Discover places" }),
    ).toHaveAttribute("href", "/places");
    emptyView.unmount();

    server.use(
      http.get("http://127.0.0.1:8080/saved-places", () =>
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

    renderWantToGo("en");
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Could not load your places");
    expect(screen.getByRole("button", { name: "Try again" })).toHaveFocus();
  });

  it("renders retired places without a link, shows no-active-release notice when all are unavailable, and allows removal", async () => {
    mockMemberSession();
    server.use(
      http.get("http://127.0.0.1:8080/saved-places", () =>
        HttpResponse.json({
          items: [
            {
              id: "p019",
              nameVi: "Quán Ăn Cũ",
              nameEn: "Retired Eatery",
              type: { code: "restaurant", labelVi: "Nhà hàng" },
              district: "Quận 3",
              primaryImage: null,
              savedAt: "2026-12-01T01:00:00Z",
              available: false,
            },
          ],
          nextCursor: null,
        }),
      ),
      http.delete("http://127.0.0.1:8080/saved-places/p019", () => {
        return new HttpResponse(null, { status: 204 });
      }),
    );

    const user = userEvent.setup();
    renderWantToGo("en");

    expect(await screen.findByText("Retired Eatery")).toBeVisible();
    expect(
      screen.queryByRole("link", { name: "Retired Eatery" }),
    ).not.toBeInTheDocument();
    expect(screen.getByText("No longer available")).toBeVisible();
    expect(screen.getByRole("status")).toHaveTextContent(
      "Place data is temporarily unavailable.",
    );

    await user.click(
      screen.getByRole("button", { name: /^Remove.*Retired Eatery/ }),
    );
    await waitFor(() => {
      expect(screen.queryByText("Retired Eatery")).not.toBeInTheDocument();
    });
  });
});
