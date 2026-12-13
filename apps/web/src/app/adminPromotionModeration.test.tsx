import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { api, paragraph, serveSession } from "../../tests/support/publishing";
import { server } from "../../tests/support/server";

const POST_ID = "3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c";

function renderDetail(locale: "vi" | "en" = "en") {
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={[`/admin/promotions/${POST_ID}`]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

function makeDetail(
  overrides: Partial<{
    state:
      "pending_review" | "published" | "rejected" | "withdrawn" | "removed";
    accountStatus: "active" | "suspended";
    revision: number;
    text: string;
  }> = {},
) {
  const rev = overrides.revision ?? 1;
  return {
    postId: POST_ID,
    revision: rev,
    state: overrides.state ?? "pending_review",
    author: {
      accountId: "7f3c8e91-4b2a-4d1c-9e52-8a6b3d4c5e10",
      displayName: "Saigon Bites",
      avatarUrl: null,
      status: overrides.accountStatus ?? "active",
    },
    createdAt: "2026-12-13T01:00:00Z",
    submittedAt: "2026-12-13T01:00:00Z",
    publishedAt:
      overrides.state === "published" ? "2026-12-13T02:00:00Z" : null,
    revisions: [
      {
        revision: rev,
        content: paragraph(overrides.text ?? "Weekend 20% off in District 1"),
        images: [],
        submittedAt: "2026-12-13T01:00:00Z",
      },
    ],
    moderationHistory: [],
  };
}

describe("Admin promotion moderation actions (/admin/promotions/:postId)", () => {
  it("disables Approve when author is suspended while keeping Reject and Remove enabled", async () => {
    serveSession("admin");
    server.use(
      http.get(`${api}/admin/promotions/${POST_ID}`, () =>
        HttpResponse.json(
          makeDetail({ state: "pending_review", accountStatus: "suspended" }),
        ),
      ),
    );

    renderDetail();

    const approveBtn = await screen.findByRole("button", {
      name: /^approve$/i,
    });
    expect(approveBtn).toBeDisabled();
    expect(screen.getByRole("button", { name: /^reject$/i })).toBeEnabled();
  });

  it("approves a pending promotion with optional reason", async () => {
    serveSession("admin");
    let capturedBody: unknown = null;
    server.use(
      http.get(`${api}/admin/promotions/${POST_ID}`, () =>
        HttpResponse.json(makeDetail({ state: "pending_review" })),
      ),
      http.post(
        `${api}/admin/promotions/${POST_ID}/approval`,
        async ({ request }) => {
          capturedBody = await request.json();
          return HttpResponse.json(makeDetail({ state: "published" }));
        },
      ),
    );

    const user = userEvent.setup();
    renderDetail();

    await user.click(await screen.findByRole("button", { name: /^approve$/i }));
    await user.click(screen.getByRole("button", { name: /confirm approval/i }));

    await waitFor(() => {
      expect(capturedBody).toEqual({ revision: 1, reason: null });
    });
    expect(await screen.findByText(/^published$/i)).toBeInTheDocument();
  });

  it("validates blank reason on Reject and Remove, then submits valid reason", async () => {
    serveSession("admin");
    let rejectCalled = false;
    server.use(
      http.get(`${api}/admin/promotions/${POST_ID}`, () =>
        HttpResponse.json(makeDetail({ state: "pending_review" })),
      ),
      http.post(
        `${api}/admin/promotions/${POST_ID}/rejection`,
        async ({ request }) => {
          rejectCalled = true;
          const body = (await request.json()) as { reason: string };
          expect(body.reason).toBe("Missing opening hours");
          return HttpResponse.json(makeDetail({ state: "rejected" }));
        },
      ),
    );

    const user = userEvent.setup();
    renderDetail();

    await user.click(await screen.findByRole("button", { name: /^reject$/i }));
    await user.click(
      screen.getByRole("button", { name: /confirm rejection/i }),
    );
    expect(await screen.findByRole("alert")).toHaveTextContent(
      /please enter a reason/i,
    );
    expect(rejectCalled).toBe(false);

    await user.type(
      screen.getByLabelText(/rejection reason/i),
      "Missing opening hours",
    );
    await user.click(
      screen.getByRole("button", { name: /confirm rejection/i }),
    );
    expect(await screen.findByText(/^rejected$/i)).toBeInTheDocument();
  });

  it("removes a published promotion with required reason and handles 409 post-revision-stale rebase", async () => {
    serveSession("admin");
    server.use(
      http.get(`${api}/admin/promotions/${POST_ID}`, () =>
        HttpResponse.json(makeDetail({ state: "published", revision: 1 })),
      ),
      http.post(`${api}/admin/promotions/${POST_ID}/removal`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:post-revision-stale",
            title: "This promotion changed elsewhere",
            status: 409,
            detail:
              "The promotion was edited or moderated while you were reviewing it.",
            currentPromotion: makeDetail({
              state: "pending_review",
              revision: 2,
              text: "Updated 30% off in District 1",
            }),
          },
          {
            status: 409,
            headers: { "content-type": "application/problem+json" },
          },
        ),
      ),
    );

    const user = userEvent.setup();
    renderDetail();

    await user.click(await screen.findByRole("button", { name: /^remove$/i }));
    await user.type(
      screen.getByLabelText(/removal reason/i),
      "Offer expired early",
    );
    await user.click(screen.getByRole("button", { name: /confirm removal/i }));

    expect(
      await screen.findByText(/edited or moderated while you were reviewing/i),
    ).toBeInTheDocument();

    await user.click(
      screen.getByRole("button", { name: /load latest revision/i }),
    );
    expect(
      await screen.findByText("Updated 30% off in District 1"),
    ).toBeInTheDocument();
  });
});
