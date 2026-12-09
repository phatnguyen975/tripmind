import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  generatedPosts,
  lanMomentId,
  minhPost,
  post,
  problem,
  serveFeed,
  serveSession,
  type Role,
} from "../../tests/support/publishing";
import { server } from "../../tests/support/server";

function renderFeed() {
  localStorage.clear();
  return render(
    <MemoryRouter initialEntries={["/moments"]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const notLiked = { likedByMe: false, canEdit: false, canWithdraw: false };
const liked = { ...notLiked, likedByMe: true };

const lanLike = (count: number) =>
  screen.findByRole("button", {
    name: `Thích khoảnh khắc của Lan, ${count} lượt thích`,
  });
const announcer = () => screen.getByTestId("moments-announcer");

interface LikeRequest {
  method: string;
  authorization: string | null;
}

/** Answers likes and unlikes of Lan's moment, starting from `count`. */
function serveLikes(count: number, likedByMe = false) {
  const requests: LikeRequest[] = [];
  let state = { likeCount: count, likedByMe };
  const answer = (like: boolean) =>
    http[like ? "put" : "delete"](`${api}/posts/:id/my-like`, ({ request }) => {
      requests.push({
        method: request.method,
        authorization: request.headers.get("Authorization"),
      });
      if (state.likedByMe !== like) {
        state = {
          likeCount: state.likeCount + (like ? 1 : -1),
          likedByMe: like,
        };
      }
      return HttpResponse.json({ postId: lanMomentId, ...state });
    });
  server.use(answer(true), answer(false));
  return requests;
}

describe("liking a moment", () => {
  it("likes and unlikes, updating the count, pressed state and name from the response", async () => {
    serveSession("member");
    serveFeed([post({ likeCount: 2, viewer: notLiked }), minhPost()]);
    const requests = serveLikes(2);
    const user = userEvent.setup();
    renderFeed();
    const heart = await lanLike(2);
    expect(heart).toHaveAttribute("aria-pressed", "false");

    await user.click(heart);
    await waitFor(() => expect(heart).toHaveAttribute("aria-pressed", "true"));
    expect(heart).toHaveAccessibleName(
      "Thích khoảnh khắc của Lan, 3 lượt thích",
    );
    expect(heart).toHaveTextContent("3");
    expect(heart).toHaveFocus();
    await waitFor(() => expect(announcer()).toHaveTextContent("Đã thích."));

    await user.click(heart);
    await waitFor(() => expect(heart).toHaveAttribute("aria-pressed", "false"));
    expect(heart).toHaveAccessibleName(
      "Thích khoảnh khắc của Lan, 2 lượt thích",
    );
    await waitFor(() => expect(announcer()).toHaveTextContent("Đã bỏ thích."));
    expect(requests).toEqual([
      { method: "PUT", authorization: "Bearer member-token" },
      { method: "DELETE", authorization: "Bearer member-token" },
    ]);
  });

  it("shows the count the server returns when a like changes nothing", async () => {
    serveSession("member");
    serveFeed([post({ likeCount: 0, viewer: notLiked })]);
    server.use(
      http.put(`${api}/posts/:id/my-like`, () =>
        HttpResponse.json({
          postId: lanMomentId,
          likeCount: 1,
          likedByMe: true,
        }),
      ),
    );
    const user = userEvent.setup();
    renderFeed();
    await user.click(await lanLike(0));
    const heart = await lanLike(1);
    expect(heart).toHaveAttribute("aria-pressed", "true");
  });

  it("starts pressed for a member who likes the moment", async () => {
    serveSession("member");
    serveFeed([post({ likeCount: 3, viewer: liked }), minhPost()]);
    renderFeed();
    expect(await lanLike(3)).toHaveAttribute("aria-pressed", "true");
    expect(
      screen.getByRole("button", {
        name: "Thích khoảnh khắc của Minh, 0 lượt thích",
      }),
    ).toHaveAttribute("aria-pressed", "false");
  });

  it.each<Role>(["business", "admin"])(
    "lets a %s account like",
    async (role) => {
      serveSession(role);
      serveFeed([post({ likeCount: 2, viewer: notLiked })]);
      const requests = serveLikes(2);
      const user = userEvent.setup();
      renderFeed();
      await user.click(await lanLike(2));
      expect(await lanLike(3)).toHaveAttribute("aria-pressed", "true");
      expect(requests).toEqual([
        { method: "PUT", authorization: `Bearer ${role}-token` },
      ]);
    },
  );

  it("sends one request while a like is pending", async () => {
    serveSession("member");
    serveFeed([post({ likeCount: 2, viewer: notLiked })]);
    let release: () => void = () => {};
    let calls = 0;
    server.use(
      http.put(`${api}/posts/:id/my-like`, async () => {
        calls += 1;
        await new Promise<void>((resolve) => (release = resolve));
        return HttpResponse.json({
          postId: lanMomentId,
          likeCount: 3,
          likedByMe: true,
        });
      }),
    );
    const user = userEvent.setup();
    renderFeed();
    const heart = await lanLike(2);
    await user.click(heart);
    await waitFor(() => expect(heart).toHaveAttribute("aria-disabled", "true"));
    await user.click(heart);
    release();
    await lanLike(3);
    expect(calls).toBe(1);
    expect(heart).not.toHaveAttribute("aria-disabled");
  });
});

describe("liking while the feed loads more", () => {
  async function likeDuringShowMore(response: () => Response) {
    serveSession("member");
    serveFeed([
      post({ likeCount: 2, viewer: notLiked }),
      minhPost({ viewer: notLiked }),
      ...generatedPosts(13),
    ]);
    let release: () => void = () => {};
    server.use(
      http.get(`${api}/posts`, async ({ request }) => {
        if (!new URL(request.url).searchParams.has("cursor")) return undefined;
        await new Promise<void>((resolve) => (release = resolve));
        return undefined;
      }),
      http.put(`${api}/posts/:id/my-like`, response),
    );
    const user = userEvent.setup();
    renderFeed();
    const heart = await lanLike(2);
    await user.click(screen.getByRole("button", { name: "Xem thêm" }));
    await user.click(heart);
    return { heart, release: () => release() };
  }

  it("keeps a like made while the next page loads", async () => {
    const { heart, release } = await likeDuringShowMore(() =>
      HttpResponse.json({ postId: lanMomentId, likeCount: 3, likedByMe: true }),
    );
    await waitFor(() => expect(heart).toHaveAttribute("aria-pressed", "true"));
    release();
    await waitFor(() =>
      expect(screen.getAllByRole("article")).toHaveLength(15),
    );
    expect(await lanLike(3)).toHaveAttribute("aria-pressed", "true");
  });

  it("keeps a moment removed while the next page loads out of the feed", async () => {
    const { release } = await likeDuringShowMore(() =>
      problem("post-not-found", 404),
    );
    await waitFor(() =>
      expect(screen.queryByRole("article", { name: "Lan" })).toBeNull(),
    );
    release();
    await waitFor(() =>
      expect(screen.getAllByRole("article")).toHaveLength(14),
    );
    expect(screen.queryByRole("article", { name: "Lan" })).toBeNull();
  });
});

describe("liking while signed out", () => {
  async function openDialog() {
    serveSession(null);
    serveFeed([post({ likeCount: 2 }), minhPost()]);
    const requests = serveLikes(2);
    const user = userEvent.setup();
    renderFeed();
    const heart = await lanLike(2);
    await user.click(heart);
    const dialog = await screen.findByRole("dialog", {
      name: "Đăng nhập để tiếp tục",
    });
    return { user, heart, dialog, requests };
  }

  it("offers sign-in without a request, and Not now keeps the feed usable", async () => {
    const { user, heart, dialog, requests } = await openDialog();
    expect(dialog).toHaveAccessibleDescription(
      /Bạn vẫn có thể xem khoảnh khắc/,
    );
    expect(requests).toEqual([]);
    await user.click(within(dialog).getByRole("button", { name: "Để sau" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(heart).toHaveFocus();
    expect(screen.getAllByRole("article")).toHaveLength(2);
  });

  it("closes on Escape and with the close button, returning focus to the heart", async () => {
    const { user, heart, dialog } = await openDialog();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(heart).toHaveFocus();

    await user.click(heart);
    const again = await screen.findByRole("dialog");
    expect(dialog).not.toBeInTheDocument();
    await user.click(within(again).getByRole("button", { name: "Đóng" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(heart).toHaveFocus();
  });

  it("goes to sign-in and remembers to return to the feed", async () => {
    const { user, dialog } = await openDialog();
    await user.click(within(dialog).getByRole("button", { name: "Đăng nhập" }));
    expect(
      await screen.findByRole("heading", { level: 1, name: "Đăng nhập" }),
    ).toBeVisible();
    expect(sessionStorage.getItem("tripmind-pending-moments-return")).toBe(
      "/moments",
    );
  });
});

describe("like failures", () => {
  it("removes a moment that is no longer visible and focuses the heading", async () => {
    serveSession("member");
    serveFeed([post({ likeCount: 2, viewer: notLiked }), minhPost()]);
    server.use(
      http.put(`${api}/posts/:id/my-like`, () =>
        problem("post-not-found", 404),
      ),
    );
    const user = userEvent.setup();
    renderFeed();
    await user.click(await lanLike(2));
    await waitFor(() =>
      expect(screen.queryByRole("article", { name: "Lan" })).toBeNull(),
    );
    expect(screen.getAllByRole("article")).toHaveLength(1);
    expect(
      screen.getByRole("heading", { level: 1, name: "Khoảnh khắc" }),
    ).toHaveFocus();
  });

  it("shows an alert with Try again that takes focus, and repeats the like", async () => {
    serveSession("member");
    serveFeed([post({ likeCount: 2, viewer: notLiked })]);
    const requests = serveLikes(2);
    let failures = 1;
    server.use(
      http.put(`${api}/posts/:id/my-like`, () =>
        failures-- > 0 ? problem("internal-error", 500) : undefined,
      ),
    );
    const user = userEvent.setup();
    renderFeed();
    const heart = await lanLike(2);
    await user.click(heart);
    const card = screen.getByRole("article", { name: "Lan" });
    const alert = await within(card).findByRole("alert");
    expect(alert).toHaveTextContent("Không thực hiện được. Hãy thử lại.");
    const retry = within(alert).getByRole("button", { name: "Thử lại" });
    await waitFor(() => expect(retry).toHaveFocus());
    expect(heart).toHaveAttribute("aria-pressed", "false");

    await user.click(retry);
    await waitFor(() => expect(heart).toHaveAttribute("aria-pressed", "true"));
    expect(within(card).queryByRole("alert")).toBeNull();
    expect(heart).toHaveFocus();
    expect(requests).toEqual([
      { method: "PUT", authorization: "Bearer member-token" },
    ]);
  });

  it("explains that an ineligible account cannot like", async () => {
    serveSession("member");
    serveFeed([post({ likeCount: 2, viewer: notLiked })]);
    server.use(
      http.put(`${api}/posts/:id/my-like`, () => problem("access-denied", 403)),
    );
    const user = userEvent.setup();
    renderFeed();
    await user.click(await lanLike(2));
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(
      "Tài khoản của bạn không thể thực hiện thao tác này.",
    );
    expect(within(alert).queryByRole("button")).toBeNull();
  });

  it("goes to sign-in and back to the feed when the session has ended", async () => {
    let renewals = 0;
    server.use(
      http.post(`${api}/accounts/session/renewal`, () =>
        renewals++ === 0
          ? HttpResponse.json({
              outcome: "signedIn",
              accessToken: "member-token",
              expiresIn: 3600,
              account: {
                id: "member-1",
                role: "member",
                displayName: "Minh",
                avatarUrl: null,
              },
            })
          : problem("renewal-rejected", 401),
      ),
      http.put(`${api}/posts/:id/my-like`, () =>
        problem("invalid-access-token", 401),
      ),
    );
    serveFeed([post({ likeCount: 2, viewer: notLiked })]);
    const user = userEvent.setup();
    renderFeed();
    await user.click(await lanLike(2));
    expect(
      await screen.findByRole("heading", { level: 1, name: "Đăng nhập" }),
    ).toBeVisible();
    expect(sessionStorage.getItem("tripmind-pending-moments-return")).toBe(
      "/moments",
    );
  });
});
