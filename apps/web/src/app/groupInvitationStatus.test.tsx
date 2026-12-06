import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { Link, MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  groupDetails,
  groupId,
  problemBody,
  serveGroupPage,
  serveInvitationStatus,
} from "../../tests/support/groups";
import { server } from "../../tests/support/server";

function renderGroupPage(options: Parameters<typeof serveGroupPage>[0] = {}) {
  serveGroupPage(options);
  return render(
    <MemoryRouter initialEntries={[`/groups/${groupId}`]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const card = (name: "Link mời" | "Invitation link" = "Link mời") =>
  screen.findByRole("region", { name });

const live = { live: true, expiresAt: "2026-12-13T02:00:00Z" };
const none = { live: false, expiresAt: null };

describe("Invitation link card", () => {
  it("states the live link and its Ho Chi Minh City expiry in Vietnamese", async () => {
    serveInvitationStatus(live);
    renderGroupPage();
    const region = await card();
    expect(
      await within(region).findByText(
        "Link đang hoạt động, hết hạn 09:00 13 thg 12, 2026.",
      ),
    ).toBeVisible();
    expect(
      within(region).getByRole("heading", { level: 2, name: "Link mời" }),
    ).toBeVisible();
  });

  it("states the live link and its Ho Chi Minh City expiry in English", async () => {
    serveInvitationStatus(live);
    renderGroupPage({ locale: "en" });
    const region = await card("Invitation link");
    expect(
      await within(region).findByText(
        "A link is live and expires Dec 13, 2026, 9:00 AM.",
      ),
    ).toBeVisible();
  });

  it("states that the group has no live link", async () => {
    serveInvitationStatus(none);
    renderGroupPage();
    const region = await card();
    expect(
      await within(region).findByText("Nhóm chưa có link mời đang hoạt động."),
    ).toBeVisible();
  });

  it("carries the hint about who can use a link and the member limit", async () => {
    renderGroupPage({ locale: "en" });
    const region = await card("Invitation link");
    expect(
      within(region).getByText(
        "Anyone with the link can see the group name and join until it expires or is revoked. A group has at most 20 members.",
      ),
    ).toBeVisible();
  });

  it("shows no token, link or issue control in either state", async () => {
    for (const body of [live, none]) {
      serveInvitationStatus(body);
      const { unmount } = renderGroupPage();
      const region = await card();
      await within(region).findByText(/Link đang hoạt động|chưa có link mời/);
      expect(within(region).queryAllByRole("link")).toEqual([]);
      expect(within(region).queryAllByRole("textbox")).toEqual([]);
      expect(within(region).queryAllByRole("button")).toEqual([]);
      expect(region.textContent).not.toMatch(/\/join|token/i);
      unmount();
    }
  });

  it("sits in the side column below Spending limits", async () => {
    renderGroupPage();
    const region = await card();
    const limits = screen.getByRole("region", { name: "Giới hạn chi tiêu" });
    expect(limits.parentElement).toBe(region.parentElement);
    expect(
      limits.compareDocumentPosition(region) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("shows a loading state inside the card while the read is pending", async () => {
    let release = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    serveGroupPage();
    server.use(
      http.get(`${api}/groups/:id/invitation`, async () => {
        await pending;
        return HttpResponse.json(none);
      }),
    );
    render(
      <MemoryRouter initialEntries={[`/groups/${groupId}`]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    const region = await card();
    expect(await within(region).findByText("Đang tải link mời…")).toBeVisible();
    expect(
      screen.getByRole("heading", { level: 2, name: "Thành viên" }),
    ).toBeVisible();
    await act(async () => {
      release();
    });
    expect(
      await within(region).findByText("Nhóm chưa có link mời đang hoạt động."),
    ).toBeVisible();
  });

  it("shows no card and sends no request to a member who is not the organizer", async () => {
    const requested: string[] = [];
    server.use(
      http.get(`${api}/groups/:id/invitation`, ({ request }) => {
        requested.push(request.url);
        return HttpResponse.json(none);
      }),
    );
    renderGroupPage({ isOrganizer: false });
    expect(
      await screen.findByRole("heading", { level: 2, name: "Thành viên" }),
    ).toBeVisible();
    await screen.findByRole("region", { name: "Giới hạn chi tiêu" });
    expect(screen.queryByRole("region", { name: "Link mời" })).toBeNull();
    expect(screen.queryByText(/link mời đang hoạt động|Link đang/)).toBeNull();
    expect(requested).toEqual([]);
  });

  it("reads the status of the opened group only, with the identifier encoded", async () => {
    const requested: string[] = [];
    server.use(
      http.get(`${api}/groups/:id/invitation`, ({ request }) => {
        requested.push(new URL(request.url).pathname);
        return HttpResponse.json(none);
      }),
    );
    renderGroupPage();
    const region = await card();
    await within(region).findByText("Nhóm chưa có link mời đang hoạt động.");
    expect(requested).toEqual([`/groups/${groupId}/invitation`]);
  });

  describe("when the read fails", () => {
    it("keeps the rest of the page and repeats the read on Try again after a 500", async () => {
      let calls = 0;
      server.use(
        http.get(`${api}/groups/:id/invitation`, () => {
          calls++;
          return calls === 1
            ? HttpResponse.json(problemBody("internal-error", 500), {
                status: 500,
              })
            : HttpResponse.json(live);
        }),
      );
      const user = userEvent.setup();
      renderGroupPage();
      const region = await card();
      await within(region).findByText("Không tải được link mời.");
      expect(
        screen.getByRole("heading", { name: "Cuối tuần Sài Gòn" }),
      ).toBeVisible();
      expect(
        screen.getByRole("heading", { level: 2, name: "Thành viên" }),
      ).toBeVisible();
      expect(
        screen.getByRole("region", { name: "Giới hạn chi tiêu" }),
      ).toBeVisible();
      await user.click(within(region).getByRole("button", { name: "Thử lại" }));
      expect(
        await within(region).findByText(/^Link đang hoạt động, hết hạn/),
      ).toBeVisible();
      expect(calls).toBe(2);
    });

    it("treats a response with an extra token field as malformed and never shows the token", async () => {
      serveInvitationStatus({ ...live, token: "leaked-invitation-token-0000" });
      renderGroupPage();
      const region = await card();
      await within(region).findByText("Không tải được link mời.");
      expect(
        within(region).getByRole("button", { name: "Thử lại" }),
      ).toBeVisible();
      expect(document.body.textContent).not.toContain("leaked-invitation");
    });

    it("treats a live status without an expiry as malformed", async () => {
      serveInvitationStatus({ live: true, expiresAt: null });
      renderGroupPage();
      const region = await card();
      await within(region).findByText("Không tải được link mời.");
    });

    it("treats a network failure like a 500", async () => {
      server.use(
        http.get(`${api}/groups/:id/invitation`, () => HttpResponse.error()),
      );
      renderGroupPage();
      const region = await card();
      await within(region).findByText("Không tải được link mời.");
      expect(
        screen.getByRole("heading", { level: 2, name: "Thành viên" }),
      ).toBeVisible();
    });

    it("signs the session out locally on a 401", async () => {
      serveInvitationStatus(problemBody("unauthenticated", 401), 401);
      renderGroupPage();
      expect(
        await screen.findByText("Đăng nhập để xem nhóm của bạn."),
      ).toBeVisible();
      expect(screen.queryByRole("region", { name: "Link mời" })).toBeNull();
      expect(
        screen.queryByRole("heading", { level: 2, name: "Thành viên" }),
      ).toBeNull();
    });

    it("hides group data on a 403 access-denied", async () => {
      serveInvitationStatus(problemBody("access-denied", 403), 403);
      renderGroupPage();
      expect(
        await screen.findByText("Tài khoản này không thể sử dụng nhóm."),
      ).toBeVisible();
      expect(screen.queryByRole("region", { name: "Link mời" })).toBeNull();
      expect(
        screen.queryByRole("heading", { level: 2, name: "Thành viên" }),
      ).toBeNull();
    });

    it("shows Group not found on a 404", async () => {
      serveInvitationStatus(problemBody("group-not-found", 404), 404);
      renderGroupPage();
      expect(
        await screen.findByRole("heading", { name: "Không tìm thấy nhóm" }),
      ).toBeVisible();
      expect(screen.queryByRole("region", { name: "Link mời" })).toBeNull();
      expect(
        screen.queryByRole("heading", { level: 2, name: "Thành viên" }),
      ).toBeNull();
    });

    it("removes the card and reads the group again on a 403 organizer-required", async () => {
      let isOrganizer = true;
      let groupReads = 0;
      serveGroupPage();
      server.use(
        http.get(`${api}/groups/:id`, () => {
          groupReads++;
          return HttpResponse.json(groupDetails({ isOrganizer }));
        }),
        http.get(`${api}/groups/:id/invitation`, () => {
          isOrganizer = false;
          return HttpResponse.json(problemBody("organizer-required", 403), {
            status: 403,
          });
        }),
      );
      render(
        <MemoryRouter initialEntries={[`/groups/${groupId}`]}>
          <AppProviders>
            <AppRoutes />
          </AppProviders>
        </MemoryRouter>,
      );
      await waitFor(() => expect(groupReads).toBeGreaterThanOrEqual(2));
      await screen.findByRole("region", { name: "Giới hạn chi tiêu" });
      await waitFor(() =>
        expect(screen.queryByRole("region", { name: "Link mời" })).toBeNull(),
      );
      expect(
        screen.getByRole("heading", { level: 2, name: "Thành viên" }),
      ).toBeVisible();
    });
  });

  it("does not show a late response from the previous group", async () => {
    const second = "5e7a9c1b-3d5f-4b7a-8c9e-1f3a5c7e9b20";
    let release = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    let started = () => {};
    const requested = new Promise<void>((resolve) => {
      started = resolve;
    });
    serveGroupPage();
    server.use(
      http.get(`${api}/groups/:id`, ({ params }) =>
        HttpResponse.json({
          ...groupDetails(),
          groupId: params.id,
          name: params.id === groupId ? "Old group" : "New group",
        }),
      ),
      http.get(`${api}/groups/:id/invitation`, async ({ params }) => {
        if (params.id === groupId) {
          started();
          await pending;
          return HttpResponse.json(live);
        }
        return HttpResponse.json(none);
      }),
    );
    render(
      <MemoryRouter initialEntries={[`/groups/${groupId}`]}>
        <AppProviders>
          <Link to={`/groups/${second}`}>Open another</Link>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    await requested;
    await userEvent.click(screen.getByRole("link", { name: "Open another" }));
    expect(
      await screen.findByText("Nhóm chưa có link mời đang hoạt động."),
    ).toBeVisible();
    await act(async () => {
      release();
    });
    expect(screen.queryByText(/^Link đang hoạt động/)).toBeNull();
  });
});
