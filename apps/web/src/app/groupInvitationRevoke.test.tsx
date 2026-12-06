import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  groupDetails,
  groupId,
  problemBody,
  serveGroupPage,
  serveInvitationService,
} from "../../tests/support/groups";
import { server } from "../../tests/support/server";

function renderPage(
  options: Parameters<typeof serveGroupPage>[0] = {},
  service: Parameters<typeof serveInvitationService>[0] = { live: true },
) {
  const state = serveInvitationService(service);
  serveGroupPage(options);
  render(
    <MemoryRouter initialEntries={[`/groups/${groupId}`]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
  return state;
}

const text = {
  revoke: "Thu hồi link",
  title: "Thu hồi link mời?",
  body: "Link sẽ ngừng hoạt động ngay. Thành viên hiện tại vẫn ở trong nhóm.",
  confirm: "Thu hồi",
  cancel: "Hủy",
  close: "Đóng",
  revoked: "Đã thu hồi link mời.",
  none: "Nhóm chưa có link mời đang hoạt động.",
  live: /^Link đang hoạt động, hết hạn/,
  failure: "Không thể thu hồi link. Hãy thử lại.",
  organizerOnly: "Chỉ người tổ chức mới có thể quản lý link mời.",
};

async function open(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole("button", { name: text.revoke }));
  return screen.findByRole("dialog");
}

const confirm = (dialog: HTMLElement) =>
  within(dialog).getByRole("button", { name: text.confirm });
const announcer = () => screen.getByTestId("group-announcer");

describe("revoking the invitation link", () => {
  it("shows Revoke link only while a link is live", async () => {
    renderPage({}, { live: false });
    await screen.findByText(text.none);
    expect(screen.queryByRole("button", { name: text.revoke })).toBeNull();
  });

  it("never shows Revoke link to a member who is not the organizer", async () => {
    renderPage({ isOrganizer: false }, { live: true });
    await screen.findByRole("heading", { level: 2, name: "Thành viên" });
    expect(screen.queryByRole("button", { name: text.revoke })).toBeNull();
  });

  it("opens a confirmation that explains the effect and focuses Cancel", async () => {
    renderPage();
    const user = userEvent.setup();
    const dialog = await open(user);
    expect(
      within(dialog).getByRole("heading", { name: text.title }),
    ).toBeVisible();
    expect(within(dialog).getByText(text.body)).toBeVisible();
    expect(
      within(dialog).getByRole("button", { name: text.close }),
    ).toBeVisible();
    expect(
      within(dialog).getByRole("button", { name: text.cancel }),
    ).toHaveFocus();
  });

  it("opens with Enter on the control", async () => {
    renderPage();
    const user = userEvent.setup();
    (await screen.findByRole("button", { name: text.revoke })).focus();
    await user.keyboard("{Enter}");
    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByRole("button", { name: text.cancel }),
    ).toHaveFocus();
  });

  it("revokes with one body-less DELETE, reads the status again and confirms once", async () => {
    const state = renderPage();
    const user = userEvent.setup();
    await screen.findByText(text.live);
    const dialog = await open(user);
    const reads = state.reads;
    await user.click(confirm(dialog));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(await screen.findByText(text.none)).toBeVisible();
    expect(state.revokes).toEqual([""]);
    expect(state.reads).toBeGreaterThan(reads);
    expect(screen.queryByRole("button", { name: text.revoke })).toBeNull();
    expect(screen.getAllByText(text.revoked)).toHaveLength(1);
    await waitFor(() => expect(announcer()).toHaveTextContent(text.revoked));
    expect(
      screen.getByRole("heading", { level: 2, name: "Link mời" }),
    ).toHaveFocus();
  });

  it.each([
    [
      "Cancel",
      async (user: ReturnType<typeof userEvent.setup>, dialog: HTMLElement) =>
        user.click(within(dialog).getByRole("button", { name: text.cancel })),
    ],
    [
      "the close button",
      async (user: ReturnType<typeof userEvent.setup>, dialog: HTMLElement) =>
        user.click(within(dialog).getByRole("button", { name: text.close })),
    ],
    [
      "Escape",
      async (user: ReturnType<typeof userEvent.setup>) =>
        user.keyboard("{Escape}"),
    ],
  ])(
    "sends no request and returns focus when dismissed with %s",
    async (_name, dismiss) => {
      const state = renderPage();
      const user = userEvent.setup();
      await screen.findByText(text.live);
      const dialog = await open(user);
      await dismiss(user, dialog);
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
      expect(state.revokes).toEqual([]);
      expect(screen.getByText(text.live)).toBeVisible();
      expect(screen.getByRole("button", { name: text.revoke })).toHaveFocus();
      expect(screen.queryByText(text.revoked)).toBeNull();
    },
  );

  it("sends one request while the revocation is running", async () => {
    let release = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    const state = renderPage(
      {},
      {
        live: true,
        revoke: async () => {
          await pending;
          return new HttpResponse(null, { status: 204 });
        },
      },
    );
    const user = userEvent.setup();
    const dialog = await open(user);
    const button = confirm(dialog);
    await user.click(button);
    await waitFor(() => expect(button).toBeDisabled());
    await user.click(button);
    release();
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(state.revokes).toHaveLength(1);
  });

  it("uses the English resources", async () => {
    renderPage({ locale: "en" });
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", { name: "Revoke link" }),
    );
    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByRole("heading", {
        name: "Revoke the invitation link?",
      }),
    ).toBeVisible();
    expect(
      within(dialog).getByText(
        "The link stops working right away. Current members stay in the group.",
      ),
    ).toBeVisible();
    await user.click(within(dialog).getByRole("button", { name: "Revoke" }));
    expect(
      await screen.findByText("Revoked the invitation link."),
    ).toBeVisible();
  });
});

describe("when revoking fails", () => {
  it("keeps the dialog and the live status after a 500, then retries", async () => {
    let calls = 0;
    const state = renderPage(
      {},
      {
        live: true,
        revoke: () =>
          ++calls === 1
            ? HttpResponse.json(problemBody("internal-error", 500), {
                status: 500,
              })
            : new HttpResponse(null, { status: 204 }),
      },
    );
    const user = userEvent.setup();
    await screen.findByText(text.live);
    const dialog = await open(user);
    await user.click(confirm(dialog));
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      text.failure,
    );
    expect(screen.getByRole("dialog")).toBeVisible();
    expect(screen.getByText(text.live)).toBeVisible();
    expect(confirm(dialog)).toBeEnabled();
    await user.click(confirm(dialog));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(await screen.findByText(text.none)).toBeVisible();
    expect(state.revokes).toHaveLength(2);
  });

  it("keeps the dialog and the live status after a network failure", async () => {
    renderPage({}, { live: true, revoke: () => HttpResponse.error() });
    const user = userEvent.setup();
    await screen.findByText(text.live);
    const dialog = await open(user);
    await user.click(confirm(dialog));
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      text.failure,
    );
    expect(screen.getByText(text.live)).toBeVisible();
  });

  it("closes on a 403 organizer-required, explains it and reads the group again", async () => {
    let groupReads = 0;
    serveGroupPage();
    server.use(
      http.get(`${api}/groups/:id`, () => {
        groupReads++;
        return HttpResponse.json(groupDetails({ isOrganizer: true }));
      }),
    );
    serveInvitationService({
      live: true,
      revoke: () =>
        HttpResponse.json(problemBody("organizer-required", 403), {
          status: 403,
        }),
    });
    render(
      <MemoryRouter initialEntries={[`/groups/${groupId}`]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    const user = userEvent.setup();
    await screen.findByText(text.live);
    const dialog = await open(user);
    const reads = groupReads;
    await user.click(confirm(dialog));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(await screen.findByText(text.organizerOnly)).toBeVisible();
    await waitFor(() => expect(groupReads).toBeGreaterThan(reads));
  });

  it("hides group data on a 403 access-denied", async () => {
    renderPage(
      {},
      {
        live: true,
        revoke: () =>
          HttpResponse.json(problemBody("access-denied", 403), { status: 403 }),
      },
    );
    const user = userEvent.setup();
    await screen.findByText(text.live);
    const dialog = await open(user);
    await user.click(confirm(dialog));
    expect(
      await screen.findByText("Tài khoản này không thể sử dụng nhóm."),
    ).toBeVisible();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("signs the session out locally on a 401", async () => {
    renderPage(
      {},
      {
        live: true,
        revoke: () =>
          HttpResponse.json(problemBody("unauthenticated", 401), {
            status: 401,
          }),
      },
    );
    const user = userEvent.setup();
    await screen.findByText(text.live);
    const dialog = await open(user);
    await user.click(confirm(dialog));
    expect(
      await screen.findByText("Đăng nhập để xem nhóm của bạn."),
    ).toBeVisible();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("shows Group not found on a 404", async () => {
    renderPage(
      {},
      {
        live: true,
        revoke: () =>
          HttpResponse.json(problemBody("group-not-found", 404), {
            status: 404,
          }),
      },
    );
    const user = userEvent.setup();
    await screen.findByText(text.live);
    const dialog = await open(user);
    await user.click(confirm(dialog));
    expect(
      await screen.findByRole("heading", { name: "Không tìm thấy nhóm" }),
    ).toBeVisible();
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
