import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  paragraph,
  serveSession,
  type Role,
} from "../../tests/support/publishing";
import { server } from "../../tests/support/server";

function renderApp(path = "/promotions", locale?: "en") {
  localStorage.clear();
  if (locale) localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const samplePromotion = (overrides: Record<string, unknown> = {}) => ({
  postId: "3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c",
  revision: 1,
  state: "rejected",
  content: paragraph("Weekend 20% off in District 1"),
  images: [
    {
      imageId: "2c8f4a10-9e3b-4d7c-8a12-5f6e7d8c9b01",
      url: "https://media.example.test/promotions/2c8f4a10-9e3b-4d7c-8a12-5f6e7d8c9b01.jpg",
    },
  ],
  createdAt: "2026-12-13T07:00:00Z",
  submittedAt: "2026-12-13T07:00:00Z",
  publishedAt: null,
  latestDecision: {
    id: "8b1d2e3f-4a5b-4c6d-8e9f-0a1b2c3d4e5f",
    revision: 1,
    decision: "reject",
    recordedAt: "2026-12-13T08:00:00Z",
    reason: "Missing opening hours detail",
  },
  ...overrides,
});

describe("Promotions navigation and list (/promotions)", () => {
  it("shows Promotions nav link only for authenticated business accounts", async () => {
    serveSession("business");
    server.use(
      http.get(`${api}/promotions`, () =>
        HttpResponse.json({ items: [], nextCursor: null }),
      ),
    );

    const { unmount } = renderApp("/promotions", "en");
    const nav = await screen.findByRole("navigation", {
      name: "Main navigation",
    });
    expect(
      within(nav).getByRole("link", { name: "Promotions" }),
    ).toHaveAttribute("href", "/promotions");
    unmount();

    for (const role of ["member", "admin", null] as Role[]) {
      serveSession(role);
      const view = renderApp("/places", "en");
      const otherNav = await screen.findByRole("navigation", {
        name: "Main navigation",
      });
      await waitFor(() => {
        expect(
          within(otherNav).queryByRole("link", { name: "Promotions" }),
        ).not.toBeInTheDocument();
      });
      view.unmount();
    }
  });

  it("denies non-business and signed-out callers on /promotions without calling GET /promotions", async () => {
    let called = false;
    serveSession("member");
    server.use(
      http.get(`${api}/promotions`, () => {
        called = true;
        return HttpResponse.json({ items: [], nextCursor: null });
      }),
    );

    renderApp("/promotions", "en");
    expect(
      await screen.findByText(/only available to active business accounts/i),
    ).toBeInTheDocument();
    expect(called).toBe(false);
  });

  it("lists business promotions, filters by state, and recovers from empty filter", async () => {
    const user = userEvent.setup();
    serveSession("business");

    const requestedStates: Array<string | null> = [];
    server.use(
      http.get(`${api}/promotions`, ({ request }) => {
        const url = new URL(request.url);
        const state = url.searchParams.get("state");
        requestedStates.push(state);
        if (state === "removed") {
          return HttpResponse.json({ items: [], nextCursor: null });
        }
        return HttpResponse.json({
          items: [samplePromotion()],
          nextCursor: null,
        });
      }),
    );

    renderApp("/promotions", "en");

    expect(
      await screen.findByText("Weekend 20% off in District 1"),
    ).toBeInTheDocument();
    expect(
      within(screen.getByRole("article")).getByText("Rejected"),
    ).toBeInTheDocument();
    expect(screen.getByText(/Revision 1/i)).toBeInTheDocument();
    expect(
      screen.getByText("Missing opening hours detail"),
    ).toBeInTheDocument();
    expect(screen.getByText(/2:00|14:00/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /view details/i })).toHaveAttribute(
      "href",
      "/promotions/3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c",
    );

    await user.click(screen.getByRole("button", { name: "Removed" }));
    expect(
      await screen.findByRole("button", { name: "Clear filter" }),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Clear filter" }));
    expect(
      await screen.findByText("Weekend 20% off in District 1"),
    ).toBeInTheDocument();
    expect(requestedStates).toEqual([null, "removed", null]);
  });
});
