import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { api, paragraph, serveSession } from "../../tests/support/publishing";
import { server } from "../../tests/support/server";

beforeAll(async () => {
  if (!document.elementFromPoint) {
    document.elementFromPoint = () => null;
  }
  if (!HTMLDialogElement.prototype.showModal) {
    HTMLDialogElement.prototype.showModal = function showModal() {
      this.setAttribute("open", "");
    };
  }
  if (!HTMLDialogElement.prototype.close) {
    HTMLDialogElement.prototype.close = function close() {
      this.removeAttribute("open");
    };
  }
  Object.defineProperties(Range.prototype, {
    getClientRects: { configurable: true, value: () => [] },
    getBoundingClientRect: { configurable: true, value: () => new DOMRect() },
  });
  await Promise.all([
    import("@tiptap/react"),
    import("@tiptap/starter-kit"),
    import("@tiptap/extension-link"),
  ]);
});

afterAll(() => {
  Reflect.deleteProperty(Range.prototype, "getClientRects");
  Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
});

const POST_ID = "3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c";

function renderDetail(postId = POST_ID, locale: "en" | "vi" = "en") {
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={[`/promotions/${postId}`]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const detailFixture = (overrides: Record<string, unknown> = {}) => ({
  postId: POST_ID,
  revision: 2,
  state: "published",
  content: paragraph("Weekend 20% off in District 1"),
  images: [
    {
      imageId: "2c8f4a10-9e3b-4d7c-8a12-5f6e7d8c9b01",
      url: "https://media.example.test/promotions/img1.jpg",
    },
    {
      imageId: "3d9e5b21-0f4c-4e8d-9b23-6a7f8e9d0c12",
      url: "https://media.example.test/promotions/img2.jpg",
    },
  ],
  createdAt: "2026-12-13T07:00:00Z",
  submittedAt: "2026-12-13T09:00:00Z",
  publishedAt: "2026-12-13T10:00:00Z",
  moderationHistory: [
    {
      id: "9c2e3f4a-5b6c-4d7e-8f9a-0b1c2d3e4f5a",
      revision: 2,
      decision: "approve",
      recordedAt: "2026-12-13T10:00:00Z",
      reason: null,
    },
    {
      id: "8b1d2e3f-4a5b-4c6d-8e9f-0a1b2c3d4e5f",
      revision: 1,
      decision: "reject",
      recordedAt: "2026-12-13T08:00:00Z",
      reason: "Unclear discount terms",
    },
  ],
  ...overrides,
});

describe("Promotion detail and edit (/promotions/:postId)", () => {
  it("renders promotion detail, privacy-filtered moderation history, and back link", async () => {
    serveSession("business");
    server.use(
      http.get(`${api}/promotions/${POST_ID}`, () =>
        HttpResponse.json(detailFixture()),
      ),
    );

    renderDetail();

    expect(
      await screen.findByText("Weekend 20% off in District 1"),
    ).toBeInTheDocument();
    expect(screen.getByText("Published")).toBeInTheDocument();
    expect(screen.getByText("Unclear discount terms")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: /back to promotions/i }),
    ).toHaveAttribute("href", "/promotions");
  });

  it("edits a published promotion with retained/removed images and moves to pending_review", async () => {
    const user = userEvent.setup();
    serveSession("business");

    server.use(
      http.get(`${api}/promotions/${POST_ID}`, () =>
        HttpResponse.json(detailFixture()),
      ),
      http.put(`${api}/promotions/${POST_ID}`, () =>
        HttpResponse.json(
          detailFixture({
            revision: 3,
            state: "pending_review",
            publishedAt: null,
            content: paragraph("Updated 25% off"),
            images: [
              {
                imageId: "2c8f4a10-9e3b-4d7c-8a12-5f6e7d8c9b01",
                url: "https://media.example.test/promotions/img1.jpg",
              },
            ],
          }),
        ),
      ),
    );

    renderDetail();
    await user.click(await screen.findByRole("button", { name: "Edit" }));

    // Remove second retained image
    await user.click(screen.getByRole("button", { name: /remove image #2/i }));

    const textbox = await screen.findByRole("textbox");
    textbox.focus();
    await user.type(textbox, "!");

    await user.click(screen.getByRole("button", { name: /save & resubmit/i }));

    expect(await screen.findByText("Updated 25% off")).toBeInTheDocument();
    expect(screen.getByText("Pending review")).toBeInTheDocument();
    expect(screen.getByText(/Revision 3/i)).toBeInTheDocument();
  });

  it("handles 409 post-revision-stale with Load latest revision rebase while preserving draft", async () => {
    const user = userEvent.setup();
    serveSession("business");

    let putCount = 0;
    server.use(
      http.get(`${api}/promotions/${POST_ID}`, () =>
        HttpResponse.json(
          detailFixture({
            revision: 1,
            state: "pending_review",
            publishedAt: null,
          }),
        ),
      ),
      http.put(`${api}/promotions/${POST_ID}`, () => {
        putCount += 1;
        if (putCount === 1) {
          return HttpResponse.json(
            {
              type: "https://tripmind.test/problems/post-revision-stale",
              title: "Stale revision",
              status: 409,
              detail: "The promotion was updated elsewhere.",
              currentPromotion: detailFixture({
                revision: 2,
                state: "rejected",
                publishedAt: null,
              }),
            },
            { status: 409 },
          );
        }
        return HttpResponse.json(
          detailFixture({
            revision: 3,
            state: "pending_review",
            publishedAt: null,
            content: paragraph("Rebased draft"),
          }),
        );
      }),
    );

    renderDetail();
    await user.click(await screen.findByRole("button", { name: "Edit" }));

    await user.click(screen.getByRole("button", { name: /save & resubmit/i }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      /updated elsewhere/i,
    );
    await user.click(
      screen.getByRole("button", { name: /load latest revision/i }),
    );
    await user.click(screen.getByRole("button", { name: /save & resubmit/i }));

    await waitFor(() => expect(putCount).toBe(2));
    expect(await screen.findByText("Rebased draft")).toBeInTheDocument();
  });

  it("hides edit controls on terminal withdrawn or removed promotions", async () => {
    serveSession("business");
    server.use(
      http.get(`${api}/promotions/${POST_ID}`, () =>
        HttpResponse.json(
          detailFixture({ state: "withdrawn", publishedAt: null }),
        ),
      ),
    );

    renderDetail();
    expect(await screen.findByText("Withdrawn")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Edit" }),
    ).not.toBeInTheDocument();
  });

  it("withdraws a promotion only after confirmation and removes edit/withdraw actions", async () => {
    const user = userEvent.setup();
    serveSession("business");

    let deleted = false;
    server.use(
      http.get(`${api}/promotions/${POST_ID}`, () =>
        HttpResponse.json(detailFixture()),
      ),
      http.delete(`${api}/promotions/${POST_ID}`, () => {
        deleted = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );

    renderDetail();
    const withdrawBtn = await screen.findByRole("button", { name: "Withdraw" });
    await user.click(withdrawBtn);

    expect(
      screen.getByRole("heading", { name: /withdraw this promotion/i }),
    ).toBeInTheDocument();

    await user.click(
      screen.getByRole("button", { name: /confirm withdrawal/i }),
    );

    await waitFor(() => expect(deleted).toBe(true));
    expect(await screen.findByText("Withdrawn")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Withdraw" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Edit" }),
    ).not.toBeInTheDocument();
  });
});
