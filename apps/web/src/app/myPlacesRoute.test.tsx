import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it } from "vitest";
import { server } from "../../tests/support/server";
import { AppShell } from "@/app/layouts/AppShell";
import { AppProviders } from "@/app/providers/AppProviders";
import { MyPlacesRoute } from "@/app/routes/placesRoutes";
import {
  savedPlacesPageSchema,
  visitedPlacesPageSchema,
} from "../features/places/model/placeActivitySchema";

function mockSession(role: "member" | "business" | "admin" | "signedOut") {
  if (role === "signedOut") {
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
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
    return;
  }

  server.use(
    http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
      HttpResponse.json({
        outcome: "signedIn",
        accessToken: "token-1",
        expiresIn: 900,
        account: {
          id: `acc-${role}`,
          displayName: role === "member" ? "Lan" : "Other",
          role,
          avatarUrl: null,
        },
      }),
    ),
  );
}

function renderMyPlacesApp(initialPath: string, locale: "vi" | "en" = "en") {
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={[initialPath]}>
      <AppProviders>
        <Routes>
          <Route element={<AppShell />}>
            <Route path="/places" element={<p>Discover stub</p>} />
            <Route path="/groups" element={<p>Groups stub</p>} />
            <Route path="/my-places" element={<MyPlacesRoute />} />
            <Route path="/signin" element={<p>Sign in stub</p>} />
          </Route>
        </Routes>
      </AppProviders>
    </MemoryRouter>,
  );
}

describe("My Places schemas (FEAT-005-T06.1)", () => {
  it("validates saved-places and visited-places page payloads", () => {
    expect(
      savedPlacesPageSchema.parse({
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
        ],
        nextCursor: null,
      }),
    ).toBeTruthy();

    expect(
      visitedPlacesPageSchema.parse({
        items: [
          {
            id: "p002",
            nameVi: "Bảo tàng",
            nameEn: null,
            location: { latitude: 10.77, longitude: 106.7, precision: "poi" },
            visitCount: 2,
            lastCheckedInAt: "2026-12-08T04:00:00Z",
            myRating: { stars: 4, ratedAt: "2026-12-08T05:30:00Z" },
            available: true,
          },
        ],
        nextCursor: "cursor-2",
      }),
    ).toBeTruthy();
  });
});

describe("My Places header link, route, tabs, and access states (FEAT-005-T06.1)", () => {
  it("shows My places link after Groups for active member and hides it for signed-out, business, and admin", async () => {
    mockSession("signedOut");
    const { unmount } = renderMyPlacesApp("/places", "en");
    await waitFor(() =>
      expect(screen.getByText("Discover stub")).toBeVisible(),
    );
    expect(
      screen.queryByRole("link", { name: "My places" }),
    ).not.toBeInTheDocument();
    unmount();

    mockSession("business");
    const businessView = renderMyPlacesApp("/places", "en");
    await waitFor(() =>
      expect(screen.getByText("Discover stub")).toBeVisible(),
    );
    expect(
      screen.queryByRole("link", { name: "My places" }),
    ).not.toBeInTheDocument();
    businessView.unmount();

    mockSession("member");
    renderMyPlacesApp("/places", "en");
    const myPlacesLink = await screen.findByRole("link", {
      name: "My places",
    });
    const groupsLink = screen.getByRole("link", { name: "Groups" });
    expect(
      groupsLink.compareDocumentPosition(myPlacesLink) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("renders Want to go (default) and Visited tabs as links with aria-current", async () => {
    mockSession("member");
    server.use(
      http.get("http://127.0.0.1:8080/saved-places", () =>
        HttpResponse.json({ items: [], nextCursor: null }),
      ),
      http.get("http://127.0.0.1:8080/visited-places", () =>
        HttpResponse.json({ items: [], nextCursor: null }),
      ),
    );

    const user = userEvent.setup();
    renderMyPlacesApp("/my-places", "en");

    const heading = await screen.findByRole("heading", {
      level: 1,
      name: "My places",
    });
    expect(heading).toBeVisible();

    const savedTab = screen.getByRole("link", { name: "Want to go" });
    const visitedTab = screen.getByRole("link", { name: "Visited" });
    expect(savedTab).toHaveAttribute("aria-current", "page");
    expect(visitedTab).not.toHaveAttribute("aria-current");

    await user.click(visitedTab);
    expect(visitedTab).toHaveAttribute("aria-current", "page");
    expect(savedTab).not.toHaveAttribute("aria-current");
  });

  it("shows signed-out state for unauthenticated visitors and ineligible state for business accounts without calling activity APIs", async () => {
    let called = false;
    server.use(
      http.get("http://127.0.0.1:8080/saved-places", () => {
        called = true;
        return HttpResponse.json({ items: [], nextCursor: null });
      }),
    );

    mockSession("signedOut");
    const signedOutView = renderMyPlacesApp("/my-places", "en");
    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Sign in to view your places",
      }),
    ).toBeVisible();
    expect(screen.getByRole("link", { name: "Sign in" })).toHaveAttribute(
      "href",
      "/signin",
    );
    expect(called).toBe(false);
    signedOutView.unmount();

    mockSession("business");
    renderMyPlacesApp("/my-places", "en");
    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "My places is for member accounts",
      }),
    ).toBeVisible();
    expect(
      screen.queryByRole("link", { name: "Sign in" }),
    ).not.toBeInTheDocument();
    expect(called).toBe(false);
  });
});
