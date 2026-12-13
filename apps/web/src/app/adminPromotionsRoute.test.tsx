import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { api, paragraph, serveSession } from "../../tests/support/publishing";
import { server } from "../../tests/support/server";

function renderApp(path = "/admin/promotions", locale: "vi" | "en" = "en") {
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

function makeSummary(
  overrides: Partial<{
    postId: string;
    revision: number;
    state: string;
    displayName: string;
    accountStatus: string;
    text: string;
    createdAt: string;
  }> = {},
) {
  return {
    postId: overrides.postId ?? "3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c",
    revision: overrides.revision ?? 1,
    state: overrides.state ?? "pending_review",
    author: {
      accountId: "7f3c8e91-4b2a-4d1c-9e52-8a6b3d4c5e10",
      displayName: overrides.displayName ?? "Saigon Bites",
      avatarUrl: null,
      status: overrides.accountStatus ?? "active",
    },
    content: paragraph(overrides.text ?? "Weekend 20% off in District 1"),
    images: [],
    createdAt: overrides.createdAt ?? "2026-12-13T01:00:00Z",
    submittedAt: overrides.createdAt ?? "2026-12-13T01:00:00Z",
    publishedAt: null,
    latestDecision: null,
  };
}

describe("Admin moderation navigation and queue (/admin/promotions)", () => {
  it("hides Moderation nav link and renders 401 when signed out without calling admin APIs", async () => {
    serveSession(null);
    let called = false;
    server.use(
      http.get(`${api}/admin/promotions`, () => {
        called = true;
        return HttpResponse.json({ items: [], nextCursor: null });
      }),
    );

    renderApp("/admin/promotions", "en");

    expect(
      await screen.findByRole("heading", { name: /sign in/i }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: /^moderation$/i }),
    ).not.toBeInTheDocument();
    expect(called).toBe(false);
  });

  it("hides Moderation nav link and renders 403 for member and business accounts without calling admin APIs", async () => {
    serveSession("business");
    let called = false;
    server.use(
      http.get(`${api}/admin/promotions`, () => {
        called = true;
        return HttpResponse.json({ items: [], nextCursor: null });
      }),
    );

    renderApp("/admin/promotions", "en");

    expect(
      await screen.findByRole("heading", { name: /permission|access denied/i }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: /^moderation$/i }),
    ).not.toBeInTheDocument();
    expect(called).toBe(false);
  });

  it("shows Moderation nav link for admin, defaults to pending_review, filters by state, and clears empty filter", async () => {
    serveSession("admin");

    const requestedStates: string[] = [];
    server.use(
      http.get(`${api}/admin/promotions`, ({ request }) => {
        const url = new URL(request.url);
        const state = url.searchParams.get("state") ?? "";
        requestedStates.push(state);
        if (state === "removed") {
          return HttpResponse.json({ items: [], nextCursor: null });
        }
        return HttpResponse.json({
          items: [
            makeSummary({
              postId: "3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c",
              displayName: "Saigon Bites",
              accountStatus: "suspended",
              text: "Weekend 20% off in District 1",
            }),
          ],
          nextCursor: null,
        });
      }),
    );

    const user = userEvent.setup();
    renderApp("/admin/promotions", "en");

    const navLink = await screen.findByRole("link", { name: /^moderation$/i });
    expect(navLink).toHaveAttribute("href", "/admin/promotions");

    expect(
      await screen.findByText("Weekend 20% off in District 1"),
    ).toBeInTheDocument();
    expect(screen.getByText("Saigon Bites")).toBeInTheDocument();
    expect(screen.getByText(/suspended/i)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /review/i })).toHaveAttribute(
      "href",
      "/admin/promotions/3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c",
    );
    await waitFor(() => {
      expect(requestedStates[0]).toBe("pending_review");
    });

    await user.click(screen.getByRole("button", { name: /^removed$/i }));
    expect(await screen.findByText(/no promotions/i)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /clear filter/i }));
    expect(
      await screen.findByText("Weekend 20% off in District 1"),
    ).toBeInTheDocument();
  });
});
