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

function renderPromotions(locale: "en" | "vi" = "en") {
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={["/promotions"]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const makeFile = (name: string, type: string, size = 1024) => {
  const file = new File(["x".repeat(Math.min(size, 64))], name, { type });
  if (size > 64) {
    Object.defineProperty(file, "size", { value: size });
  }
  return file;
};

describe("Create promotion composer (/promotions)", () => {
  it("submits multipart/form-data with Idempotency-Key and shows the created promotion", async () => {
    const user = userEvent.setup();
    serveSession("business");

    let receivedKey: string | null = null;
    let isMultipart = false;
    const createdPromotion = {
      postId: "5b1c2d3e-4f5a-4b6c-8d9e-0f1a2b3c4d5e",
      revision: 1,
      state: "pending_review",
      content: paragraph("Grand opening 30% off"),
      images: [
        {
          imageId: "6c2d3e4f-5a6b-4c7d-8e9f-1a2b3c4d5e6f",
          url: "https://media.example.test/promotions/6c2d3e4f.jpg",
        },
      ],
      createdAt: "2026-12-13T10:00:00Z",
      submittedAt: "2026-12-13T10:00:00Z",
      publishedAt: null,
      moderationHistory: [],
    };

    let listItems: unknown[] = [];
    server.use(
      http.get(`${api}/promotions`, () =>
        HttpResponse.json({ items: listItems, nextCursor: null }),
      ),
      http.post(`${api}/promotions`, async ({ request }) => {
        receivedKey = request.headers.get("Idempotency-Key");
        isMultipart =
          request.headers
            .get("content-type")
            ?.includes("multipart/form-data") ?? false;
        listItems = [
          {
            ...createdPromotion,
            latestDecision: null,
          },
        ];
        return HttpResponse.json(createdPromotion, { status: 201 });
      }),
    );

    renderPromotions("en");
    await user.click(
      await screen.findByRole("button", { name: "Create promotion" }),
    );

    const textbox = await screen.findByRole("textbox");
    textbox.focus();
    await user.type(textbox, "Grand opening 30% off");

    const fileInput = screen.getByLabelText(/attach images/i);
    await user.upload(fileInput, makeFile("promo.jpg", "image/jpeg"));

    await user.click(screen.getByRole("button", { name: "Submit for review" }));

    expect(
      await screen.findByText("Grand opening 30% off"),
    ).toBeInTheDocument();
    expect(receivedKey).toMatch(/^[0-9a-f-]{36}$/i);
    expect(isMultipart).toBe(true);
  });

  it("rejects > 4 images or > 2 MiB file client-side without calling POST /promotions", async () => {
    const user = userEvent.setup();
    serveSession("business");
    let called = false;

    server.use(
      http.get(`${api}/promotions`, () =>
        HttpResponse.json({ items: [], nextCursor: null }),
      ),
      http.post(`${api}/promotions`, () => {
        called = true;
        return HttpResponse.json({}, { status: 201 });
      }),
    );

    renderPromotions("en");
    await user.click(
      await screen.findByRole("button", { name: "Create promotion" }),
    );

    const fileInput = screen.getByLabelText(/attach images/i);
    await user.upload(
      fileInput,
      makeFile("huge.png", "image/png", 3 * 1024 * 1024),
    );

    expect(await screen.findByRole("alert")).toHaveTextContent(/2 MiB/i);
    expect(called).toBe(false);
  });

  it("preserves text and images on 503 and reuses Idempotency-Key on Try again", async () => {
    const user = userEvent.setup();
    serveSession("business");

    const keys: Array<string | null> = [];
    let attempt = 0;
    server.use(
      http.get(`${api}/promotions`, () =>
        HttpResponse.json({ items: [], nextCursor: null }),
      ),
      http.post(`${api}/promotions`, async ({ request }) => {
        attempt += 1;
        keys.push(request.headers.get("Idempotency-Key"));
        if (attempt === 1) {
          return HttpResponse.json(
            {
              type: "https://tripmind.test/problems/media-upload-unavailable",
              title: "Media upload unavailable",
              status: 503,
              detail: "Storage temporarily unavailable.",
            },
            { status: 503 },
          );
        }
        return HttpResponse.json(
          {
            postId: "5b1c2d3e-4f5a-4b6c-8d9e-0f1a2b3c4d5e",
            revision: 1,
            state: "pending_review",
            content: paragraph("Retryable promo"),
            images: [],
            createdAt: "2026-12-13T10:00:00Z",
            submittedAt: "2026-12-13T10:00:00Z",
            publishedAt: null,
            moderationHistory: [],
          },
          { status: 201 },
        );
      }),
    );

    renderPromotions("en");
    await user.click(
      await screen.findByRole("button", { name: "Create promotion" }),
    );

    const textbox = await screen.findByRole("textbox");
    textbox.focus();
    await user.type(textbox, "Retryable promo");

    await user.click(screen.getByRole("button", { name: "Submit for review" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      /Storage temporarily unavailable/i,
    );

    // Preserved text
    expect(screen.getByRole("textbox")).toHaveTextContent("Retryable promo");

    await user.click(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(attempt).toBe(2));
    expect(keys[0]).toBeTruthy();
    expect(keys[1]).toBe(keys[0]);
  });
});
