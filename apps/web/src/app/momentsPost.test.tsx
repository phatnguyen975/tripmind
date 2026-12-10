import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  lanMomentId,
  minhPost,
  post,
  problem,
  serveFeed,
  servePost,
  serveSession,
} from "../../tests/support/publishing";
import { server } from "../../tests/support/server";

const lanPath = `/moments/${lanMomentId}`;
const notLiked = { likedByMe: false, canEdit: false, canWithdraw: false };

// Lan's moment with a level 2 heading in its content.
const lanMoment = (overrides = {}) =>
  post({
    likeCount: 3,
    commentCount: 2,
    content: {
      type: "doc",
      content: [
        {
          type: "heading",
          attrs: { level: 2 },
          content: [{ type: "text", text: "Breakfast walk" }],
        },
        {
          type: "paragraph",
          content: [{ type: "text", text: "Bánh mì at dawn in District 1" }],
        },
      ],
    },
    ...overrides,
  });

function renderApp(path = lanPath) {
  localStorage.clear();
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

/** The Moments link on the page, not the one in the header. */
const backLink = () =>
  within(screen.getByRole("main")).getByRole("link", { name: "Khoảnh khắc" });
const pageHeading = (name: string) =>
  screen.findByRole("heading", { level: 1, name });

describe("a single moment", () => {
  it.each([1, 1000])(
    "accepts %i Unicode code points and retains a server-rejected draft",
    async (length) => {
      serveSession("member");
      servePost(lanMoment({ viewer: notLiked }));
      const requests: unknown[] = [];
      server.use(
        http.get(`${api}/posts/${lanMomentId}/comments`, () =>
          HttpResponse.json({ items: [], nextCursor: null }),
        ),
        http.post(
          `${api}/posts/${lanMomentId}/comments`,
          async ({ request }) => {
            requests.push(await request.json());
            return problem("invalid-input", 422, {
              errors: [
                { pointer: "/text", code: "invalid", message: "Invalid text" },
              ],
            });
          },
        ),
      );
      renderApp();
      const field = await screen.findByRole("textbox", {
        name: "Viết bình luận",
      });
      const send = screen.getByRole("button", { name: "Gửi" });
      for (const invalid of ["   ", "😀".repeat(1001)]) {
        fireEvent.change(field, { target: { value: invalid } });
        fireEvent.click(send);
        expect(field).toHaveAttribute("aria-invalid", "true");
        expect(requests).toHaveLength(0);
      }
      const value = "😀".repeat(length);
      fireEvent.change(field, { target: { value: ` ${value} ` } });
      fireEvent.click(send);
      await waitFor(() =>
        expect(field).toHaveAttribute("aria-invalid", "true"),
      );
      expect(requests).toEqual([{ text: value }]);
      expect(field).toHaveValue(` ${value} `);
      expect(screen.queryByRole("button", { name: "Thử lại" })).toBeNull();
    },
  );

  it.each(["success", "lost", "forbidden"])(
    "confirms deletion and handles %s",
    async (outcome) => {
      serveSession("member");
      servePost(lanMoment({ viewer: notLiked }));
      const own = {
        commentId: "8e0a2c4e-6a8c-4e0a-b2c4-5d7f9b1d3f46",
        text: "My comment",
        author: { displayName: "Minh", avatarUrl: null },
        createdAt: "2026-12-09T03:30:00Z",
        viewer: { canDelete: true },
      };
      let deletions = 0;
      server.use(
        http.get(`${api}/posts/${lanMomentId}/comments`, () =>
          HttpResponse.json({
            items: deletions && outcome !== "forbidden" ? [] : [own],
            nextCursor: null,
          }),
        ),
        http.delete(
          `${api}/posts/${lanMomentId}/comments/${own.commentId}`,
          () => {
            deletions++;
            if (outcome === "forbidden") return problem("not-author", 403);
            if (outcome === "lost" && deletions === 1)
              return HttpResponse.error();
            return new HttpResponse(null, { status: 204 });
          },
        ),
      );
      const user = userEvent.setup();
      renderApp();
      const trigger = await screen.findByRole("button", {
        name: "Xóa bình luận của bạn",
      });
      await user.click(trigger);
      await user.keyboard("{Escape}");
      await waitFor(() => expect(trigger).toHaveFocus());
      expect(deletions).toBe(0);
      await user.click(trigger);
      const dialog = screen.getByRole("dialog", { name: "Xóa bình luận này?" });
      await user.click(within(dialog).getByRole("button", { name: "Xóa" }));
      if (outcome === "forbidden") {
        expect(await within(dialog).findByRole("alert")).toBeVisible();
        expect(screen.getByText(own.text)).toBeInTheDocument();
        expect(
          within(dialog).queryByRole("button", { name: "Thử lại" }),
        ).toBeNull();
        return;
      }
      if (outcome === "lost") {
        expect(await within(dialog).findByRole("alert")).toBeVisible();
        await user.click(
          within(dialog).getByRole("button", { name: "Thử lại" }),
        );
      }
      await waitFor(() => expect(screen.queryByText(own.text)).toBeNull());
      expect(deletions).toBe(outcome === "lost" ? 2 : 1);
    },
  );

  it("replays an interrupted comment with the same key and refreshes the server count", async () => {
    serveSession("member");
    const keys: Array<string | null> = [];
    const saved = {
      commentId: "8e0a2c4e-6a8c-4e0a-b2c4-5d7f9b1d3f46",
      text: "A new comment",
      author: { displayName: "Minh", avatarUrl: null },
      createdAt: "2026-12-09T03:30:00Z",
      viewer: { canDelete: true },
    };
    server.use(
      http.get(`${api}/posts/${lanMomentId}`, () =>
        HttpResponse.json(
          lanMoment({ viewer: notLiked, commentCount: keys.length ? 1 : 0 }),
        ),
      ),
      http.get(`${api}/posts/${lanMomentId}/comments`, () =>
        HttpResponse.json({ items: [], nextCursor: null }),
      ),
      http.post(`${api}/posts/${lanMomentId}/comments`, ({ request }) => {
        keys.push(request.headers.get("Idempotency-Key"));
        return keys.length === 1
          ? HttpResponse.error()
          : HttpResponse.json(saved);
      }),
    );
    const user = userEvent.setup();
    renderApp();
    const field = await screen.findByRole("textbox", {
      name: "Viết bình luận",
    });
    await user.type(field, saved.text);
    await user.click(screen.getByRole("button", { name: "Gửi" }));
    const retry = await screen.findByRole("button", {
      name: "Thử lại",
    });
    expect(field).toHaveValue(saved.text);
    await waitFor(() => expect(retry).toHaveFocus());
    await user.click(retry);
    expect(await screen.findAllByText(saved.text)).toHaveLength(1);
    expect(keys).toEqual([expect.any(String), keys[0]]);
    expect(
      await screen.findByRole("button", {
        name: "Đến phần bình luận, 1 bình luận",
      }),
    ).toBeVisible();
  });

  it("shows the moment with its author as the page heading, counts and comments area", async () => {
    serveSession("member");
    const requests = servePost(lanMoment({ viewer: notLiked }));
    renderApp();
    const heading = await pageHeading("Lan");
    const card = screen.getByRole("article", { name: "Lan" });
    expect(card).toContainElement(heading);
    expect(
      within(card).getByRole("heading", { level: 2, name: "Breakfast walk" }),
    ).toBeVisible();
    expect(
      within(card).getByText("Bánh mì at dawn in District 1"),
    ).toBeVisible();
    expect(card.querySelector("time")).toHaveTextContent(/09:00/);
    expect(
      within(card).getByRole("button", {
        name: "Thích khoảnh khắc của Lan, 3 lượt thích",
      }),
    ).toHaveAttribute("aria-pressed", "false");
    expect(
      within(card).getByRole("button", {
        name: "Đến phần bình luận, 2 bình luận",
      }),
    ).toHaveTextContent("2");
    expect(
      screen.getByRole("region", { name: "Bình luận" }),
    ).toBeInTheDocument();
    expect(backLink()).toHaveAttribute("href", "/moments");
    expect(document.title).toBe("Lan · Khoảnh khắc · TripMind");
    expect(requests).toEqual([
      { postId: lanMomentId, authorization: "Bearer member-token" },
    ]);
  });

  it("names the author in the browser title as written", async () => {
    serveSession(null);
    servePost(lanMoment({ author: "A$&B $1" }));
    renderApp();
    await pageHeading("A$&B $1");
    expect(document.title).toBe("A$&B $1 · Khoảnh khắc · TripMind");
  });

  it("keeps focus at the document start when the page is the first load", async () => {
    serveSession(null);
    servePost(lanMoment());
    renderApp();
    await pageHeading("Lan");
    expect(document.body).toHaveFocus();
  });

  it("focuses the page heading after opening the moment from the feed", async () => {
    serveSession(null);
    serveFeed([lanMoment(), minhPost()]);
    servePost(lanMoment());
    const user = userEvent.setup();
    renderApp("/moments");
    await user.click(
      await screen.findByRole("link", {
        name: "Bình luận về khoảnh khắc của Lan, 2 bình luận",
      }),
    );
    await waitFor(async () => expect(await pageHeading("Lan")).toHaveFocus());
    expect(document.title).toBe("Lan · Khoảnh khắc · TripMind");
  });

  it("moves focus to the comments area from the comment button", async () => {
    serveSession(null);
    servePost(lanMoment());
    const user = userEvent.setup();
    renderApp();
    await pageHeading("Lan");
    await user.click(
      screen.getByRole("button", { name: "Đến phần bình luận, 2 bình luận" }),
    );
    expect(
      screen.getByRole("heading", { level: 2, name: "Bình luận" }),
    ).toHaveFocus();
  });

  it("returns to the feed through the Moments link", async () => {
    serveSession(null);
    servePost(lanMoment());
    serveFeed([lanMoment(), minhPost()]);
    const user = userEvent.setup();
    renderApp();
    await pageHeading("Lan");
    await user.click(backLink());
    expect(
      await screen.findByRole("list", { name: "Khoảnh khắc" }),
    ).toBeVisible();
    await waitFor(async () =>
      expect(await pageHeading("Khoảnh khắc")).toHaveFocus(),
    );
  });
});

describe("a moment that can't be shown", () => {
  it.each([
    ["a withdrawn moment", lanPath],
    ["an unknown moment", "/moments/unknown"],
  ])("shows Moment not found for %s", async (_, path) => {
    serveSession("member");
    servePost(() => problem("post-not-found", 404));
    renderApp(path);
    expect(await pageHeading("Không tìm thấy khoảnh khắc")).toBeVisible();
    expect(
      screen.getByText("Khoảnh khắc này không còn hiển thị."),
    ).toBeVisible();
    expect(backLink()).toHaveAttribute("href", "/moments");
    expect(screen.queryByRole("article")).toBeNull();
    expect(document.title).toBe("Không tìm thấy khoảnh khắc · TripMind");
  });

  it("recovers from a failed load with Try again, keeping focus on the page", async () => {
    serveSession(null);
    let failures = 1;
    servePost(() =>
      failures-- > 0
        ? problem("internal-error", 500)
        : HttpResponse.json(lanMoment()),
    );
    const user = userEvent.setup();
    renderApp();
    const alert = await screen.findByRole("alert");
    expect(
      within(alert).getByRole("heading", {
        level: 1,
        name: "Không tải được khoảnh khắc",
      }),
    ).toBeVisible();
    await user.click(within(alert).getByRole("button", { name: "Thử lại" }));
    expect(backLink()).toHaveFocus();
    expect(await pageHeading("Lan")).toBeVisible();
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

describe("liking on the moment's page", () => {
  it("likes from the page and shows the response", async () => {
    serveSession("member");
    servePost(lanMoment({ viewer: notLiked }));
    server.use(
      http.put(`${api}/posts/:id/my-like`, () =>
        HttpResponse.json({
          postId: lanMomentId,
          likeCount: 4,
          likedByMe: true,
        }),
      ),
    );
    const user = userEvent.setup();
    renderApp();
    await pageHeading("Lan");
    const heart = screen.getByRole("button", {
      name: "Thích khoảnh khắc của Lan, 3 lượt thích",
    });
    await user.click(heart);
    await waitFor(() => expect(heart).toHaveAttribute("aria-pressed", "true"));
    expect(heart).toHaveAccessibleName(
      "Thích khoảnh khắc của Lan, 4 lượt thích",
    );
    await waitFor(() =>
      expect(screen.getByTestId("moments-announcer")).toHaveTextContent(
        "Đã thích.",
      ),
    );
  });

  it("shows Moment not found when the moment was withdrawn after it was shown", async () => {
    serveSession("member");
    servePost(lanMoment({ viewer: notLiked }));
    server.use(
      http.put(`${api}/posts/:id/my-like`, () =>
        problem("post-not-found", 404),
      ),
    );
    const user = userEvent.setup();
    renderApp();
    await pageHeading("Lan");
    await user.click(
      screen.getByRole("button", {
        name: "Thích khoảnh khắc của Lan, 3 lượt thích",
      }),
    );
    const heading = await pageHeading("Không tìm thấy khoảnh khắc");
    await waitFor(() => expect(heading).toHaveFocus());
    expect(screen.queryByRole("article")).toBeNull();
  });

  it("offers sign-in to a signed-out traveler and returns to this moment", async () => {
    serveSession(null);
    servePost(lanMoment());
    const user = userEvent.setup();
    renderApp();
    await pageHeading("Lan");
    await user.click(
      screen.getByRole("button", {
        name: "Thích khoảnh khắc của Lan, 3 lượt thích",
      }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: "Đăng nhập để tiếp tục",
    });
    await user.click(within(dialog).getByRole("button", { name: "Đăng nhập" }));
    expect(await pageHeading("Đăng nhập")).toBeVisible();
    expect(sessionStorage.getItem("tripmind-pending-moments-return")).toBe(
      lanPath,
    );
  });
});
