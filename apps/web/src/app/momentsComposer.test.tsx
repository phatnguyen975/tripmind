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
