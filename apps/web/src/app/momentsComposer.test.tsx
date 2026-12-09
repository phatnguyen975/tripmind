import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { afterAll, beforeAll, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  minhPost,
  paragraph,
  post,
  problem,
  serveFeed,
  serveSession,
} from "../../tests/support/publishing";
import { server } from "../../tests/support/server";

// jsdom implements text ranges without the geometry ProseMirror uses to scroll.
beforeAll(() => {
  Object.defineProperties(Range.prototype, {
    getClientRects: { configurable: true, value: () => [] },
    getBoundingClientRect: { configurable: true, value: () => new DOMRect() },
  });
});
afterAll(() => {
  Reflect.deleteProperty(Range.prototype, "getClientRects");
  Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
});

function renderFeed() {
  localStorage.clear();
  localStorage.setItem("tripmind-locale", "en");
  render(
    <MemoryRouter initialEntries={["/moments"]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

it("publishes through the member composer and restores focus to its trigger", async () => {
  const user = userEvent.setup();
  serveSession("member");
  serveFeed([minhPost()]);
  const content = paragraph("A day in town");
  const received: unknown[] = [];
  server.use(
    http.post(`${api}/moments`, async ({ request }) => {
      received.push(await request.json());
      return HttpResponse.json(post({ content }), { status: 201 });
    }),
  );
  renderFeed();
  await user.click(
    await screen.findByRole("button", { name: "Share a moment…" }),
  );
  const field = await screen.findByRole("textbox", { name: "Moment text" });
  expect(field).toHaveFocus();
  await user.keyboard("A day in town");
  await user.click(screen.getByRole("button", { name: "Publish" }));
  const feed = await screen.findByRole("list", { name: "Moments" });
  await waitFor(() =>
    expect(within(feed).getAllByRole("article")[0]).toHaveTextContent(
      "A day in town",
    ),
  );
  expect(received).toEqual([{ content }]);
  expect(
    await screen.findByRole("button", { name: "Share a moment…" }),
  ).toHaveFocus();
  expect(await screen.findByText("Moment published.")).toBeInTheDocument();
});

it.each(["business", "admin"] as const)(
  "hides member authoring for a %s",
  async (role) => {
    serveSession(role);
    serveFeed([minhPost()]);
    renderFeed();
    await screen.findByRole("article");
    expect(
      screen.queryByRole("button", { name: /Share a moment|Sign in to share/ }),
    ).not.toBeInTheDocument();
  },
);

it("offers the shared sign-in dialog to a signed-out traveler", async () => {
  const user = userEvent.setup();
  serveSession(null);
  serveFeed([minhPost()]);
  renderFeed();
  const trigger = await screen.findByRole("button", {
    name: "Sign in to share",
  });
  await user.click(trigger);
  expect(await screen.findByRole("dialog")).toBeVisible();
  await user.keyboard("{Escape}");
  await waitFor(() => expect(trigger).toHaveFocus());
});

it("retries a lost response with the same key and draft", async () => {
  const user = userEvent.setup();
  serveSession("member");
  serveFeed([minhPost()]);
  const submitted: Array<{ key: string | null; body: unknown }> = [];
  const content = paragraph("A");
  server.use(
    http.post(`${api}/moments`, async ({ request }) => {
      submitted.push({
        key: request.headers.get("Idempotency-Key"),
        body: await request.json(),
      });
      return submitted.length === 1
        ? HttpResponse.error()
        : HttpResponse.json(post({ content }), { status: 200 });
    }),
  );
  renderFeed();
  await user.click(
    await screen.findByRole("button", { name: "Share a moment…" }),
  );
  const field = await screen.findByRole("textbox", { name: "Moment text" });
  await user.keyboard("A");
  await user.click(screen.getByRole("button", { name: "Publish" }));
  const retry = await screen.findByRole("button", { name: "Try again" });
  expect(field).toHaveTextContent("A");
  expect(retry).toHaveFocus();
  await user.click(retry);
  expect(await screen.findByText("Moment published.")).toBeInTheDocument();
  expect(submitted).toEqual([submitted[0], submitted[0]]);
  expect(submitted[0]).toMatchObject({
    body: { content },
    key: expect.any(String),
  });
  expect(screen.getAllByRole("article", { name: "Lan" })).toHaveLength(1);
});

it("uses a new key when the author changes a draft after a lost response", async () => {
  const user = userEvent.setup();
  serveSession("member");
  serveFeed([minhPost()]);
  const keys: Array<string | null> = [];
  server.use(
    http.post(`${api}/moments`, ({ request }) => {
      keys.push(request.headers.get("Idempotency-Key"));
      return keys.length === 1
        ? HttpResponse.error()
        : HttpResponse.json(post({ content: paragraph("AB") }), {
            status: 201,
          });
    }),
  );
  renderFeed();
  await user.click(
    await screen.findByRole("button", { name: "Share a moment…" }),
  );
  const field = await screen.findByRole("textbox", { name: "Moment text" });
  await user.keyboard("A");
  await user.click(screen.getByRole("button", { name: "Publish" }));
  await screen.findByRole("button", { name: "Try again" });
  field.focus();
  await user.keyboard("B");
  await waitFor(() =>
    expect(
      screen.queryByRole("button", { name: "Try again" }),
    ).not.toBeInTheDocument(),
  );
  await user.click(screen.getByRole("button", { name: "Publish" }));
  expect(await screen.findByText("Moment published.")).toBeInTheDocument();
  expect(keys).toHaveLength(2);
  expect(keys[0]).not.toBe(keys[1]);
});

it.each([
  ["required", "Write something before publishing."],
  ["tooLong", "Use at most 5,000 characters."],
  ["invalid", /unsupported formatting/],
] as const)(
  "keeps the draft after a server %s rejection",
  async (code, message) => {
    const user = userEvent.setup();
    serveSession("member");
    serveFeed([minhPost()]);
    server.use(
      http.post(`${api}/moments`, () =>
        problem("invalid-input", 422, {
          errors: [{ pointer: "/content", code, message: "Rejected content" }],
        }),
      ),
    );
    renderFeed();
    await user.click(
      await screen.findByRole("button", { name: "Share a moment…" }),
    );
    const field = await screen.findByRole("textbox", { name: "Moment text" });
    await user.keyboard("Draft");
    await user.click(screen.getByRole("button", { name: "Publish" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(message);
    expect(field).toHaveTextContent("Draft");
    expect(field).toHaveAttribute("aria-invalid", "true");
    expect(screen.getAllByRole("article")).toHaveLength(1);
  },
);
