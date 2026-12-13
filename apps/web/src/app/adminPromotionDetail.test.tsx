import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  paragraph,
  problem,
  serveSession,
} from "../../tests/support/publishing";
import { server } from "../../tests/support/server";

const POST_ID = "3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c";

function renderDetail(postId = POST_ID, locale: "vi" | "en" = "en") {
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={[`/admin/promotions/${postId}`]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

function makeDetail(
  overrides: Partial<{
    state: string;
    accountStatus: "active" | "suspended";
    revision: number;
  }> = {},
) {
  return {
    postId: POST_ID,
    revision: overrides.revision ?? 2,
    state: overrides.state ?? "pending_review",
    author: {
      accountId: "7f3c8e91-4b2a-4d1c-9e52-8a6b3d4c5e10",
      displayName: "Saigon Bites",
      avatarUrl: null,
      status: overrides.accountStatus ?? "active",
    },
    createdAt: "2026-12-13T01:00:00Z",
    submittedAt: "2026-12-13T03:00:00Z",
    publishedAt: null,
    revisions: [
      {
        revision: 2,
        content: paragraph("Updated 25% off in District 1"),
        images: [
          {
            imageId: "2c8f4a10-9e3b-4d7c-8a12-5f6e7d8c9b01",
            url: "https://media.example.test/promotions/rev2.jpg",
          },
        ],
        submittedAt: "2026-12-13T03:00:00Z",
      },
      {
        revision: 1,
        content: paragraph("Original 20% off in District 1"),
        images: [],
        submittedAt: "2026-12-13T01:00:00Z",
      },
    ],
    moderationHistory: [
      {
        id: "11111111-1111-4111-8111-111111111111",
        revision: 1,
        decision: "reject",
        recordedAt: "2026-12-13T02:00:00Z",
        reason: "Missing opening hours detail",
        actedBy: {
          accountId: "99999999-9999-4999-8999-999999999999",
          displayName: "Admin An",
        },
      },
    ],
  };
}

describe("Admin promotion detail (/admin/promotions/:postId)", () => {
  it("renders 401 when signed out and 403 for non-admin without calling detail API", async () => {
    let called = false;
    server.use(
      http.get(`${api}/admin/promotions/${POST_ID}`, () => {
        called = true;
        return HttpResponse.json(makeDetail());
      }),
    );

    serveSession(null);
    const { unmount } = renderDetail();
    expect(
      await screen.findByRole("heading", { name: /sign in/i }),
    ).toBeInTheDocument();
    unmount();

    serveSession("business");
    renderDetail();
    expect(
      await screen.findByRole("heading", { name: /access denied/i }),
    ).toBeInTheDocument();
    expect(called).toBe(false);
  });

  it("displays revisions switcher, full moderation history with actedBy, and suspended-owner banner", async () => {
    serveSession("admin");
    server.use(
      http.get(`${api}/admin/promotions/${POST_ID}`, () =>
        HttpResponse.json(makeDetail({ accountStatus: "suspended" })),
      ),
    );

    const user = userEvent.setup();
    renderDetail();

    expect(
      await screen.findByRole("link", { name: /back to moderation queue/i }),
    ).toHaveAttribute("href", "/admin/promotions");

    expect(
      await screen.findByText("Updated 25% off in District 1"),
    ).toBeInTheDocument();
    expect(screen.getByText(/business account is suspended/i)).toBeVisible();
    expect(screen.getByText("Admin An")).toBeInTheDocument();
    expect(
      screen.getByText("Missing opening hours detail"),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("tab", { name: /revision 1/i }));
    expect(
      await screen.findByText("Original 20% off in District 1"),
    ).toBeInTheDocument();
  });

  it("renders 404 not-found state when promotion does not exist", async () => {
    serveSession("admin");
    server.use(
      http.get(`${api}/admin/promotions/${POST_ID}`, () =>
        problem("post-not-found", 404),
      ),
    );

    renderDetail();
    expect(await screen.findByText(/could not be found/i)).toBeInTheDocument();
  });
});
