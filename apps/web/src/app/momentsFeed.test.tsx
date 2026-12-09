import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  generatedPosts,
  minhPost,
  paragraph,
  post,
  problem,
  serveFeed,
  serveSession,
  type Role,
} from "../../tests/support/publishing";
import { server } from "../../tests/support/server";

// Rendering the feed must not load the editor bundle.
vi.mock("@tiptap/react", () => {
  throw new Error("The feed loaded @tiptap/react.");
});
vi.mock("@tiptap/starter-kit", () => {
  throw new Error("The feed loaded @tiptap/starter-kit.");
});
vi.mock("@tiptap/extension-link", () => {
  throw new Error("The feed loaded @tiptap/extension-link.");
});
vi.mock("@tiptap/pm/state", () => {
  throw new Error("The feed loaded @tiptap/pm.");
});

function renderApp(path = "/moments", locale?: "en") {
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

const feedList = () => screen.findByRole("list", { name: "Khoảnh khắc" });
const cards = (list: HTMLElement) => within(list).getAllByRole("article");
const commentLink = (name: string, count: number) =>
  screen.getByRole("link", {
    name: `Bình luận về khoảnh khắc của ${name}, ${count} bình luận`,
  });
/** The like button of a generated post: Author n has n - 1 likes. */
const generatedLike = (n: number) =>
  screen.getByRole("button", {
    name: `Thích khoảnh khắc của Author ${n}, ${n - 1} lượt thích`,
  });

describe("Moments header link", () => {
  it.each<Role | null>([null, "member", "business", "admin"])(
    "follows Discover for %s",
    async (role) => {
      serveSession(role);
      serveFeed([]);
      renderApp("/credits");
      const nav = screen.getByRole("navigation", { name: "Điều hướng chính" });
      await waitFor(() =>
        expect(
          within(nav).getByRole("link", { name: "Khoảnh khắc" }),
        ).toBeVisible(),
      );
      const names = within(nav)
        .getAllByRole("link")
        .map((link) => link.textContent);
      expect(names.indexOf("Khoảnh khắc")).toBe(names.indexOf("Khám phá") + 1);
      expect(
        within(nav).getByRole("link", { name: "Khoảnh khắc" }),
      ).toHaveAttribute("href", "/moments");
    },
  );
});

describe("Moments feed", () => {
  it("shows posts newest first to a signed-out traveler, without a token", async () => {
    serveSession(null);
    const requests = serveFeed([
      post({ editedAt: "2026-12-09T04:00:00Z" }),
      minhPost(),
    ]);
    renderApp();
    const list = await feedList();
    expect(list.tagName).toBe("OL");
    const [lan, minh] = cards(list);
    expect(lan).toHaveAccessibleName("Lan");
    expect(minh).toHaveAccessibleName("Minh");
    expect(
      within(lan!).getByRole("heading", { level: 2, name: "Lan" }),
    ).toBeVisible();
    expect(
      within(lan!).getByText("Bánh mì at dawn in District 1"),
    ).toBeVisible();
    const published = lan!.querySelector("time")!;
    expect(published).toHaveAttribute("dateTime", "2026-12-09T02:00:00Z");
    expect(published).toHaveTextContent(/09:00/);
    expect(within(lan!).getByText(/^Đã sửa 11:00/)).toBeVisible();
    expect(within(minh!).queryByText(/Đã sửa/)).not.toBeInTheDocument();
    expect(commentLink("Lan", 2)).toHaveAttribute(
      "href",
      "/moments/5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24",
    );
    expect(commentLink("Lan", 2)).toHaveTextContent("2");
    expect(requests).toEqual([
      { cursor: null, limit: "10", authorization: null },
    ]);
  });

  it.each<Role>(["member", "business", "admin"])(
    "reads the feed once with the %s's token after the session is restored",
    async (role) => {
      serveSession(role);
      const requests = serveFeed([post()]);
      renderApp();
      await feedList();
      expect(requests).toEqual([
        { cursor: null, limit: "10", authorization: `Bearer ${role}-token` },
      ]);
    },
  );

  it("shows the default avatar or the author's picture", async () => {
    serveSession(null);
    serveFeed([
      post(),
      minhPost({ avatarUrl: "https://media.example.com/minh.jpg" }),
    ]);
    renderApp();
    const [lan, minh] = cards(await feedList());
    expect(lan!.querySelector("img")).toBeNull();
    expect(lan!.querySelector('[aria-hidden="true"]')).toHaveTextContent("L");
    const picture = minh!.querySelector("img")!;
    expect(picture).toHaveAttribute(
      "src",
      "https://media.example.com/minh.jpg",
    );
    expect(picture).toHaveAttribute("alt", "");
  });

  it("pages through 25 posts with Show more, focusing the first new like control", async () => {
    serveSession(null);
    const requests = serveFeed(generatedPosts(25));
    const user = userEvent.setup();
    renderApp();
    const list = await feedList();
    expect(cards(list)).toHaveLength(10);

    await user.click(screen.getByRole("button", { name: "Xem thêm" }));
    await waitFor(() => expect(cards(list)).toHaveLength(20));
    await waitFor(() => expect(generatedLike(11)).toHaveFocus());

    await user.click(screen.getByRole("button", { name: "Xem thêm" }));
    await waitFor(() => expect(cards(list)).toHaveLength(25));
    await waitFor(() => expect(generatedLike(21)).toHaveFocus());
    expect(
      new Set(
        cards(list).map(
          (card) => within(card).getByRole("heading").textContent,
        ),
      ).size,
    ).toBe(25);
    expect(screen.getByText("Đã hiển thị tất cả.")).toBeVisible();
    expect(
      screen.queryByRole("button", { name: "Xem thêm" }),
    ).not.toBeInTheDocument();
    expect(requests.map((request) => request.cursor)).toEqual([
      null,
      "c10",
      "c20",
    ]);
  });

  it("shows a post once even if a later page repeats it", async () => {
    serveSession(null);
    const posts = generatedPosts(11);
    serveFeed([...posts.slice(0, 10), posts[9]!, posts[10]!]);
    const user = userEvent.setup();
    renderApp();
    const list = await feedList();
    await user.click(screen.getByRole("button", { name: "Xem thêm" }));
    await waitFor(() => expect(cards(list)).toHaveLength(11));
    expect(screen.getAllByRole("heading", { name: "Author 10" })).toHaveLength(
      1,
    );
    await waitFor(() => expect(generatedLike(11)).toHaveFocus());
  });

  it("starts again from the first page when the cursor is refused", async () => {
    serveSession(null);
    const requests = serveFeed(generatedPosts(15));
    const user = userEvent.setup();
    renderApp();
    const list = await feedList();
    server.use(
      http.get(`${api}/posts`, ({ request }) =>
        new URL(request.url).searchParams.has("cursor")
          ? problem("invalid-post-list-query", 400)
          : undefined,
      ),
    );
    await user.click(screen.getByRole("button", { name: "Xem thêm" }));
    await waitFor(() => expect(requests).toHaveLength(2));
    expect(requests.map((request) => request.cursor)).toEqual([null, null]);
    await waitFor(() => expect(cards(list)).toHaveLength(10));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Xem thêm" })).toBeVisible();
    // The list is replaced while it reloads, so focus moves to the heading.
    expect(
      screen.getByRole("heading", { level: 1, name: "Khoảnh khắc" }),
    ).toHaveFocus();
  });

  it("keeps the shown posts and offers Try again when the next page fails", async () => {
    serveSession(null);
    serveFeed(generatedPosts(15));
    const user = userEvent.setup();
    renderApp();
    const list = await feedList();
    let failures = 1;
    server.use(
      http.get(`${api}/posts`, () =>
        failures-- > 0 ? problem("internal-error", 500) : undefined,
      ),
    );
    await user.click(screen.getByRole("button", { name: "Xem thêm" }));
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Không thực hiện được. Hãy thử lại.");
    const retry = within(alert).getByRole("button", { name: "Thử lại" });
    await waitFor(() => expect(retry).toHaveFocus());
    expect(cards(list)).toHaveLength(10);

    await user.click(retry);
    await waitFor(() => expect(cards(list)).toHaveLength(15));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await waitFor(() => expect(generatedLike(11)).toHaveFocus());
  });

  it("shows the empty state without an error", async () => {
    serveSession(null);
    serveFeed([]);
    renderApp();
    expect(
      await screen.findByRole("heading", {
        level: 2,
        name: "Chưa có khoảnh khắc nào",
      }),
    ).toBeVisible();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.queryByRole("list", { name: "Khoảnh khắc" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Xem thêm" })).toBeNull();
  });

  it("shows the error panel when the feed can't be loaded, and recovers with Try again", async () => {
    serveSession(null);
    serveFeed([post()]);
    let failures = 1;
    server.use(
      http.get(`${api}/posts`, () =>
        failures-- > 0 ? problem("internal-error", 500) : undefined,
      ),
    );
    const user = userEvent.setup();
    renderApp();
    const alert = await screen.findByRole("alert");
    expect(
      within(alert).getByRole("heading", {
        name: "Không tải được khoảnh khắc",
      }),
    ).toBeVisible();
    await user.click(within(alert).getByRole("button", { name: "Thử lại" }));
    expect(cards(await feedList())).toHaveLength(1);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(
      screen.getByRole("heading", { level: 1, name: "Khoảnh khắc" }),
    ).toHaveFocus();
  });

  it("shows the feed in English with Vietnamese content as written and local times", async () => {
    serveSession(null);
    serveFeed([
      post({
        content: paragraph("Cà phê sữa đá ở chợ Bến Thành"),
        editedAt: "2026-12-09T04:00:00Z",
      }),
      minhPost({ commentCount: 1 }),
    ]);
    renderApp("/moments", "en");
    const list = await screen.findByRole("list", { name: "Moments" });
    expect(
      screen.getByRole("heading", { level: 1, name: "Moments" }),
    ).toBeVisible();
    const [lan] = cards(list);
    expect(
      within(lan!).getByText("Cà phê sữa đá ở chợ Bến Thành"),
    ).toBeVisible();
    expect(lan!.querySelector("time")).toHaveTextContent(
      /Dec 9, 2026, 9:00\sAM/,
    );
    expect(
      within(lan!).getByText(/^Edited Dec 9, 2026, 11:00\sAM$/),
    ).toBeVisible();
    expect(
      screen.getByRole("link", { name: "Comment on Lan's moment, 2 comments" }),
    ).toBeVisible();
    expect(
      screen.getByRole("link", { name: "Comment on Minh's moment, 1 comment" }),
    ).toBeVisible();
    expect(screen.getByText("Everything is shown.")).toBeVisible();
  });

  it("keeps focus at the document start on the first load and sets the title", async () => {
    serveSession(null);
    serveFeed([post()]);
    renderApp();
    await feedList();
    expect(document.title).toBe("Khoảnh khắc · TripMind");
    expect(document.body).toHaveFocus();
  });

  it("focuses the page heading after navigating to the feed", async () => {
    serveSession(null);
    serveFeed([post()]);
    const user = userEvent.setup();
    renderApp("/credits");
    await user.click(
      within(
        screen.getByRole("navigation", { name: "Điều hướng chính" }),
      ).getByRole("link", { name: "Khoảnh khắc" }),
    );
    await waitFor(() =>
      expect(
        screen.getByRole("heading", { level: 1, name: "Khoảnh khắc" }),
      ).toHaveFocus(),
    );
    expect(document.title).toBe("Khoảnh khắc · TripMind");
  });
});

describe("Moments feed responses", () => {
  it("renders hostile content inert in a card", async () => {
    serveSession(null);
    serveFeed([
      post({
        content: {
          type: "doc",
          content: [
            {
              type: "paragraph",
              content: [{ type: "text", text: "<img src=x onerror=alert(1)>" }],
            },
            { type: "image", attrs: { src: "https://example.com/x.png" } },
          ],
        },
      }),
    ]);
    renderApp();
    const [card] = cards(await feedList());
    expect(card).toHaveTextContent("<img src=x onerror=alert(1)>");
    expect(card!.querySelector("img")).toBeNull();
  });

  it("keeps a page whose post has an unexpected extra field", async () => {
    serveSession(null);
    server.use(
      http.get(`${api}/posts`, () =>
        HttpResponse.json({
          items: [{ ...post(), extra: { nested: true } }],
          nextCursor: null,
        }),
      ),
    );
    renderApp();
    expect(cards(await feedList())).toHaveLength(1);
  });
});
