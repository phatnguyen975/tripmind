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
  servePost,
  serveSession,
} from "../../tests/support/publishing";
import { server } from "../../tests/support/server";

// jsdom implements text ranges without the geometry ProseMirror uses to scroll.
beforeAll(async () => {
  Object.defineProperties(Range.prototype, {
    getClientRects: { configurable: true, value: () => [] },
    getBoundingClientRect: { configurable: true, value: () => new DOMRect() },
  });
  // Chromium verifies the lazy-load boundary. Prime the editor libraries
  // here so assertions measure authoring interactions rather than cold imports.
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

function renderFeed(path = "/moments") {
  localStorage.clear();
  localStorage.setItem("tripmind-locale", "en");
  render(
    <MemoryRouter initialEntries={[path]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

async function openEdit(
  user: ReturnType<typeof userEvent.setup>,
  trigger: HTMLElement,
) {
  trigger.focus();
  await user.keyboard("{Enter}");
  const item = await screen.findByRole("menuitem", { name: "Edit" });
  await waitFor(() => expect(item).toHaveFocus());
  await user.keyboard("{Enter}");
}

it.each([false, true])(
  "edits the saved moment in place on detail route %s",
  async (detail) => {
    const user = userEvent.setup();
    const original = post({
      viewer: { canEdit: true, canWithdraw: true, likedByMe: false },
      content: paragraph("Original"),
    });
    const edited = {
      ...original,
      revision: 2,
      editedAt: "2026-12-09T04:00:00Z",
      content: paragraph("Updated"),
    };
    const requests: unknown[] = [];
    serveSession("member");
    serveFeed([minhPost(), original]);
    servePost(original);
    server.use(
      http.put(`${api}/moments/${original.postId}`, async ({ request }) => {
        requests.push(await request.json());
        return HttpResponse.json(edited);
      }),
    );
    renderFeed(detail ? `/moments/${original.postId}` : "/moments");
    const trigger = await screen.findByRole("button", {
      name: "Moment actions",
    });
    await openEdit(user, trigger);
    const editor = await screen.findByRole("textbox", { name: "Moment text" });
    expect(editor).toHaveTextContent("Original");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Updated")).toBeVisible();
    expect(requests).toEqual([
      { revision: original.revision, content: original.content },
    ]);
    expect(trigger).toHaveFocus();
    expect(screen.getByText(/Edited/)).toBeVisible();
  },
);

it.each(["Keep my edit", "Edit the latest version", "Cancel"] as const)(
  "recovers from a stale revision with %s",
  async (choice) => {
    const user = userEvent.setup();
    const original = post({
      content: paragraph("Original"),
      viewer: { canEdit: true, canWithdraw: true, likedByMe: false },
    });
    const latest = {
      ...original,
      revision: 2,
      content: paragraph("Latest version"),
    };
    const writes: unknown[] = [];
    serveSession("member");
    serveFeed([original]);
    server.use(
      http.put(`${api}/moments/${original.postId}`, async ({ request }) => {
        writes.push(await request.json());
        return writes.length === 1
          ? problem("post-revision-stale", 409, { currentPost: latest })
          : HttpResponse.json({
              ...latest,
              revision: 3,
              content: paragraph("Saved"),
            });
      }),
    );
    renderFeed();
    await openEdit(
      user,
      await screen.findByRole("button", { name: "Moment actions" }),
    );
    await screen.findByRole("textbox", { name: "Moment text" });
    await user.click(screen.getByRole("button", { name: "Save" }));
    const keep = await screen.findByRole("button", { name: "Keep my edit" });
    expect(keep).toHaveFocus();
    expect(screen.getByRole("alert")).toHaveTextContent("Latest version");
    expect(
      screen.getByRole("textbox", { name: "Moment text" }),
    ).toHaveTextContent("Original");
    await user.click(screen.getByRole("button", { name: choice }));
    expect(writes).toHaveLength(1);
    if (choice === "Cancel") {
      expect(screen.getByText("Latest version")).toBeVisible();
      return;
    }
    const expected =
      choice === "Keep my edit" ? original.content : latest.content;
    expect(
      await screen.findByRole("textbox", { name: "Moment text" }),
    ).toHaveFocus();
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Saved")).toBeVisible();
    expect(writes[1]).toEqual({ revision: 2, content: expected });
  },
);

it.each([false, true])(
  "withdraws only after confirmation on detail route %s",
  async (detail) => {
    const user = userEvent.setup();
    const original = post({
      viewer: { canEdit: false, canWithdraw: true, likedByMe: false },
    });
    const tokens: Array<string | null> = [];
    serveSession("member");
    serveFeed([original]);
    servePost(original);
    server.use(
      http.delete(`${api}/moments/${original.postId}`, ({ request }) => {
        tokens.push(request.headers.get("Authorization"));
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderFeed(detail ? `/moments/${original.postId}` : "/moments");
    const trigger = await screen.findByRole("button", {
      name: "Moment actions",
    });
    await user.click(trigger);
    expect(
      screen.queryByRole("menuitem", { name: "Edit" }),
    ).not.toBeInTheDocument();
    await user.click(
      await screen.findByRole("menuitem", { name: "Withdraw moment" }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: "Withdraw this moment?",
    });
    expect(dialog).toHaveAccessibleDescription(/likes and its comments/);
    await user.keyboard("{Escape}");
    await waitFor(() => expect(trigger).toHaveFocus());
    expect(tokens).toHaveLength(0);
    await user.click(trigger);
    await user.click(
      await screen.findByRole("menuitem", { name: "Withdraw moment" }),
    );
    await user.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: "Withdraw moment",
      }),
    );
    expect(await screen.findByText("Moment withdrawn.")).toBeInTheDocument();
    expect(tokens).toEqual(["Bearer member-token"]);
    expect(screen.queryByRole("article")).not.toBeInTheDocument();
    expect(
      await screen.findByRole("heading", {
        name: detail ? "Moment not found" : "Moments",
      }),
    ).toHaveFocus();
  },
);

it.each([204, 404])(
  "reconciles withdrawal after a lost response and retry %s",
  async (status) => {
    const user = userEvent.setup();
    const original = post({
      viewer: { canEdit: true, canWithdraw: true, likedByMe: false },
    });
    let calls = 0;
    serveSession("member");
    serveFeed([original]);
    server.use(
      http.delete(`${api}/moments/${original.postId}`, () => {
        calls += 1;
        if (calls === 1) return HttpResponse.error();
        return status === 404
          ? problem("post-not-found", 404)
          : new HttpResponse(null, { status });
      }),
    );
    renderFeed();
    await user.click(
      await screen.findByRole("button", { name: "Moment actions" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Withdraw moment" }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.click(
      within(dialog).getByRole("button", { name: "Withdraw moment" }),
    );
    const retry = await within(dialog).findByRole("button", {
      name: "Try again",
    });
    expect(retry).toHaveFocus();
    await user.click(retry);
    await waitFor(() => expect(dialog).not.toBeInTheDocument());
    expect(calls).toBe(2);
    expect(screen.queryByRole("article")).not.toBeInTheDocument();
    if (status === 204) {
      expect(await screen.findByText("Moment withdrawn.")).toBeInTheDocument();
    } else {
      expect(screen.getByTestId("moments-announcer")).toBeEmptyDOMElement();
    }
  },
);

it("cancels editing without sending a write and returns focus to the menu", async () => {
  const user = userEvent.setup();
  serveSession("member");
  serveFeed([
    post({ viewer: { canEdit: true, canWithdraw: false, likedByMe: false } }),
  ]);
  let writes = 0;
  server.use(
    http.put(`${api}/moments/:id`, () => {
      writes += 1;
      return HttpResponse.error();
    }),
  );
  renderFeed();
  const trigger = await screen.findByRole("button", { name: "Moment actions" });
  await openEdit(user, trigger);
  expect(
    await screen.findByRole("textbox", { name: "Moment text" }),
  ).toHaveFocus();
  await user.click(screen.getByRole("button", { name: "Cancel" }));
  expect(
    screen.queryByRole("textbox", { name: "Moment text" }),
  ).not.toBeInTheDocument();
  expect(trigger).toHaveFocus();
  expect(writes).toBe(0);
});

it("discards a canceled draft and reopens a blank composer", async () => {
  const user = userEvent.setup();
  serveSession("member");
  serveFeed([]);
  const writes: Request[] = [];
  server.use(
    http.post(`${api}/moments`, ({ request }) => {
      writes.push(request);
      return HttpResponse.error();
    }),
  );
  renderFeed();
  const share = () => screen.findByRole("button", { name: "Share a moment…" });
  await user.click(await share());
  const field = await screen.findByRole("textbox", { name: "Moment text" });
  expect(field).toHaveFocus();
  await user.keyboard("Discard this");
  expect(field).toHaveTextContent("Discard this");
  await user.click(screen.getByRole("button", { name: "Cancel" }));
  expect(await share()).toHaveFocus();
  expect(field).not.toBeInTheDocument();
  await user.click(await share());
  expect(
    await screen.findByRole("textbox", { name: "Moment text" }),
  ).toHaveAccessibleDescription("0/5,000");
  expect(writes).toHaveLength(0);
});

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
