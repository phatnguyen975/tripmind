import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  groupDetails,
  groupId,
  invitationToken,
  problemBody,
  serveGroupPage,
  serveInvitationService,
} from "../../tests/support/groups";
import { server } from "../../tests/support/server";

function renderPage(
  options: Parameters<typeof serveGroupPage>[0] = {},
  service: Parameters<typeof serveInvitationService>[0] = {},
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

const vi_ = {
  create: "Tạo link mời",
  replace: "Tạo link mới",
  submit: "Tạo link",
  copy: "Sao chép link",
  copied: "Đã sao chép link.",
  done: "Xong",
  expiry: "Thời hạn",
  once: "Đây là lần duy nhất link được hiển thị. Hãy sao chép và gửi cho bạn đồng hành ngay.",
  warning: "Link hiện tại sẽ ngừng hoạt động ngay khi link mới được tạo.",
  issued: "Đã tạo link mời.",
  expiryError: "Chọn 1, 7 hoặc 30 ngày.",
  failure: "Không thể tạo link. Hãy thử lại.",
  organizerOnly: "Chỉ người tổ chức mới có thể quản lý link mời.",
};
const link = () => `${window.location.origin}/join#${invitationToken}`;

async function open(user: ReturnType<typeof userEvent.setup>, name: string) {
  await user.click(await screen.findByRole("button", { name }));
  return screen.findByRole("dialog");
}

async function issue(user: ReturnType<typeof userEvent.setup>) {
  const dialog = await open(user, vi_.create);
  await user.click(within(dialog).getByRole("button", { name: vi_.submit }));
  return dialog;
}

const announcer = () => screen.getByTestId("group-announcer");

describe("issuing an invitation link", () => {
  it("offers 1, 7 and 30 days with 7 checked and focuses the checked option", async () => {
    renderPage();
    const user = userEvent.setup();
    const dialog = await open(user, vi_.create);
    expect(
      within(dialog).getByRole("heading", { name: "Tạo link mời" }),
    ).toBeVisible();
    const group = within(dialog).getByRole("radiogroup", {
      name: vi_.expiry,
    });
    const radios = within(group).getAllByRole("radio");
    expect(radios.map((radio) => radio.parentElement?.textContent)).toEqual([
      "1 ngày",
      "7 ngày",
      "30 ngày",
    ]);
    expect(radios.map((radio) => (radio as HTMLInputElement).checked)).toEqual([
      false,
      true,
      false,
    ]);
    expect(radios[1]).toHaveFocus();
    expect(within(dialog).getByRole("button", { name: "Đóng" })).toBeVisible();
  });

  it("sends exactly 7 days by default, then 1 and 30 when chosen", async () => {
    const state = renderPage();
    const user = userEvent.setup();
    let dialog = await open(user, vi_.create);
    await user.click(within(dialog).getByRole("button", { name: vi_.submit }));
    await within(dialog).findByText(vi_.once);
    await user.click(within(dialog).getByRole("button", { name: vi_.done }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

    dialog = await open(user, vi_.replace);
    await user.click(within(dialog).getByRole("radio", { name: "1 ngày" }));
    await user.click(within(dialog).getByRole("button", { name: vi_.submit }));
    await within(dialog).findByText(vi_.once);
    await user.click(within(dialog).getByRole("button", { name: vi_.done }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

    dialog = await open(user, vi_.replace);
    await user.click(within(dialog).getByRole("radio", { name: "30 ngày" }));
    await user.click(within(dialog).getByRole("button", { name: vi_.submit }));
    await within(dialog).findByText(vi_.once);
    expect(state.issued).toEqual([
      { expiresInDays: 7 },
      { expiresInDays: 1 },
      { expiresInDays: 30 },
    ]);
  });

  it("shows the link once in a read-only selected field with its expiry", async () => {
    renderPage();
    const user = userEvent.setup();
    const dialog = await issue(user);
    expect(
      await within(dialog).findByRole("heading", {
        name: "Link mời đã sẵn sàng",
      }),
    ).toBeVisible();
    const field = within(dialog).getByRole("textbox", {
      name: "Link mời",
    }) as HTMLInputElement;
    expect(field.value).toBe(link());
    expect(field.readOnly).toBe(true);
    expect(field).toHaveFocus();
    expect(field.selectionStart).toBe(0);
    expect(field.selectionEnd).toBe(field.value.length);
    expect(
      within(dialog).getByText("Hết hạn 09:00 13 thg 12, 2026."),
    ).toBeVisible();
    expect(within(dialog).getByText(vi_.once)).toBeVisible();
    expect(
      within(dialog).queryByRole("radiogroup", { name: vi_.expiry }),
    ).toBeNull();
  });

  it("copies the exact link and announces it once", async () => {
    renderPage();
    const user = userEvent.setup();
    const dialog = await issue(user);
    await within(dialog).findByText(vi_.once);
    await user.click(within(dialog).getByRole("button", { name: vi_.copy }));
    expect(await navigator.clipboard.readText()).toBe(link());
    expect(within(dialog).getAllByText(vi_.copied)).toHaveLength(1);
    expect(
      within(dialog).getByText(vi_.copied).closest("[aria-live]"),
    ).toHaveAttribute("aria-live", "polite");
  });

  it("keeps the field selected when the clipboard write is rejected", async () => {
    renderPage();
    const user = userEvent.setup();
    const dialog = await issue(user);
    await within(dialog).findByText(vi_.once);
    const field = within(dialog).getByRole("textbox", {
      name: "Link mời",
    }) as HTMLInputElement;
    vi.spyOn(navigator.clipboard, "writeText").mockRejectedValue(
      new Error("denied"),
    );
    await user.click(within(dialog).getByRole("button", { name: vi_.copy }));
    await waitFor(() => expect(field).toHaveFocus());
    expect(field.selectionStart).toBe(0);
    expect(field.selectionEnd).toBe(field.value.length);
    expect(within(dialog).queryByText(vi_.copied)).toBeNull();
    vi.restoreAllMocks();
  });

  it("closes with Done, returns focus, reads the status again and confirms once", async () => {
    const state = renderPage();
    const user = userEvent.setup();
    const dialog = await issue(user);
    await within(dialog).findByText(vi_.once);
    const reads = state.reads;
    await user.click(within(dialog).getByRole("button", { name: vi_.done }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(screen.getByRole("button", { name: vi_.replace })).toHaveFocus();
    await waitFor(() => expect(state.reads).toBeGreaterThan(reads));
    expect(
      await screen.findByText(/^Link đang hoạt động, hết hạn/),
    ).toBeVisible();
    expect(screen.getAllByText(vi_.issued)).toHaveLength(1);
    await waitFor(() => expect(announcer()).toHaveTextContent(vi_.issued));
    expect(document.body.textContent).not.toContain(invitationToken);
    expect(window.location.href).not.toContain(invitationToken);
    expect(document.title).not.toContain(invitationToken);
    for (const storage of [window.sessionStorage, window.localStorage]) {
      expect(JSON.stringify({ ...storage })).not.toContain(invitationToken);
    }
  });

  it("treats Escape after the link was shown like Done", async () => {
    renderPage();
    const user = userEvent.setup();
    const dialog = await issue(user);
    await within(dialog).findByText(vi_.once);
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(await screen.findByText(vi_.issued)).toBeVisible();
    expect(document.body.textContent).not.toContain(invitationToken);
    expect(screen.getByRole("button", { name: vi_.replace })).toHaveFocus();
  });

  it("warns that the current link stops working only when a link is live", async () => {
    renderPage({}, { live: true });
    const user = userEvent.setup();
    const dialog = await open(user, vi_.replace);
    expect(within(dialog).getByText(vi_.warning)).toBeVisible();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("shows no replacement warning and Create invitation link without a live link", async () => {
    renderPage();
    const user = userEvent.setup();
    const dialog = await open(user, vi_.create);
    expect(within(dialog).queryByText(vi_.warning)).toBeNull();
    expect(screen.queryByRole("button", { name: vi_.replace })).toBeNull();
  });

  it("uses the English resources", async () => {
    renderPage({ locale: "en" }, { live: true });
    const user = userEvent.setup();
    const dialog = await open(user, "Create a new link");
    expect(
      within(dialog).getByRole("radiogroup", { name: "Expires after" }),
    ).toBeVisible();
    expect(
      within(dialog).getByText(
        "The current link stops working as soon as the new one is created.",
      ),
    ).toBeVisible();
    await user.click(
      within(dialog).getByRole("button", { name: "Create link" }),
    );
    await within(dialog).findByText(
      "This is the only time the link is shown. Copy it and send it to your companions now.",
    );
    await user.click(within(dialog).getByRole("button", { name: "Copy link" }));
    expect(await within(dialog).findByText("Link copied.")).toBeVisible();
    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(
      await screen.findByText("Created an invitation link."),
    ).toBeVisible();
  });

  it("returns focus to the issue control on Escape and on the close button", async () => {
    renderPage();
    const user = userEvent.setup();
    await open(user, vi_.create);
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(screen.getByRole("button", { name: vi_.create })).toHaveFocus();
    const dialog = await open(user, vi_.create);
    await user.click(within(dialog).getByRole("button", { name: "Đóng" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(screen.getByRole("button", { name: vi_.create })).toHaveFocus();
  });

  it("sends one request while the issue is running", async () => {
    let release = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    const state = renderPage(
      {},
      {
        issue: async () => {
          await pending;
          return HttpResponse.json(
            { token: invitationToken, expiresAt: "2026-12-13T02:00:00Z" },
            { status: 201 },
          );
        },
      },
    );
    const user = userEvent.setup();
    const dialog = await open(user, vi_.create);
    const submit = within(dialog).getByRole("button", { name: vi_.submit });
    await user.click(submit);
    await waitFor(() => expect(submit).toBeDisabled());
    await user.click(submit);
    release();
    await within(dialog).findByText(vi_.once);
    expect(state.issued).toHaveLength(1);
  });
});

describe("when issuing fails", () => {
  it("shows a 422 for the expiry under the radio group and keeps the dialog and choice", async () => {
    renderPage(
      {},
      {
        issue: () =>
          HttpResponse.json(
            problemBody("invalid-input", 422, "/expiresInDays"),
            { status: 422 },
          ),
      },
    );
    const user = userEvent.setup();
    const dialog = await open(user, vi_.create);
    await user.click(within(dialog).getByRole("radio", { name: "30 ngày" }));
    await user.click(within(dialog).getByRole("button", { name: vi_.submit }));
    const message = await within(dialog).findByText(vi_.expiryError);
    const group = within(dialog).getByRole("radiogroup", { name: vi_.expiry });
    expect(group).toHaveAttribute("aria-invalid", "true");
    expect(group.getAttribute("aria-describedby")).toContain(message.id);
    expect(
      within(dialog).getByRole("radio", { name: "30 ngày" }),
    ).toBeChecked();
    expect(screen.getByRole("dialog")).toBeVisible();
  });

  it("keeps the dialog and the choice after a 500 and reads the status again", async () => {
    const state = renderPage(
      {},
      {
        issue: () =>
          HttpResponse.json(problemBody("internal-error", 500), {
            status: 500,
          }),
      },
    );
    const user = userEvent.setup();
    const dialog = await open(user, vi_.create);
    await user.click(within(dialog).getByRole("radio", { name: "1 ngày" }));
    const reads = state.reads;
    await user.click(within(dialog).getByRole("button", { name: vi_.submit }));
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      vi_.failure,
    );
    expect(within(dialog).getByRole("radio", { name: "1 ngày" })).toBeChecked();
    expect(
      within(dialog).getByRole("button", { name: vi_.submit }),
    ).toBeEnabled();
    await waitFor(() => expect(state.reads).toBeGreaterThan(reads));
  });

  it("keeps the dialog after a network failure and reads the status again", async () => {
    const state = renderPage({}, { issue: () => HttpResponse.error() });
    const user = userEvent.setup();
    const dialog = await open(user, vi_.create);
    const reads = state.reads;
    await user.click(within(dialog).getByRole("button", { name: vi_.submit }));
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      vi_.failure,
    );
    await waitFor(() => expect(state.reads).toBeGreaterThan(reads));
  });

  it("offers a retry that can then issue the link", async () => {
    let calls = 0;
    const state = renderPage(
      {},
      {
        issue: () =>
          ++calls === 1
            ? HttpResponse.json(problemBody("internal-error", 500), {
                status: 500,
              })
            : HttpResponse.json(
                {
                  token: invitationToken,
                  expiresAt: "2026-12-13T02:00:00Z",
                },
                { status: 201 },
              ),
      },
    );
    const user = userEvent.setup();
    const dialog = await open(user, vi_.create);
    await user.click(within(dialog).getByRole("button", { name: vi_.submit }));
    await within(dialog).findByRole("alert");
    await user.click(within(dialog).getByRole("button", { name: vi_.submit }));
    await within(dialog).findByText(vi_.once);
    expect(state.issued).toHaveLength(2);
    expect(within(dialog).queryByRole("alert")).toBeNull();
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
      issue: () =>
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
    const dialog = await open(user, vi_.create);
    const reads = groupReads;
    await user.click(within(dialog).getByRole("button", { name: vi_.submit }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(await screen.findByText(vi_.organizerOnly)).toBeVisible();
    await waitFor(() => expect(groupReads).toBeGreaterThan(reads));
  });

  it("hides group data on a 403 access-denied", async () => {
    renderPage(
      {},
      {
        issue: () =>
          HttpResponse.json(problemBody("access-denied", 403), {
            status: 403,
          }),
      },
    );
    const user = userEvent.setup();
    const dialog = await open(user, vi_.create);
    await user.click(within(dialog).getByRole("button", { name: vi_.submit }));
    expect(
      await screen.findByText("Tài khoản này không thể sử dụng nhóm."),
    ).toBeVisible();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("signs the session out locally on a 401", async () => {
    renderPage(
      {},
      {
        issue: () =>
          HttpResponse.json(problemBody("unauthenticated", 401), {
            status: 401,
          }),
      },
    );
    const user = userEvent.setup();
    const dialog = await open(user, vi_.create);
    await user.click(within(dialog).getByRole("button", { name: vi_.submit }));
    expect(
      await screen.findByText("Đăng nhập để xem nhóm của bạn."),
    ).toBeVisible();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("shows Group not found on a 404", async () => {
    renderPage(
      {},
      {
        issue: () =>
          HttpResponse.json(problemBody("group-not-found", 404), {
            status: 404,
          }),
      },
    );
    const user = userEvent.setup();
    const dialog = await open(user, vi_.create);
    await user.click(within(dialog).getByRole("button", { name: vi_.submit }));
    expect(
      await screen.findByRole("heading", { name: "Không tìm thấy nhóm" }),
    ).toBeVisible();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("does not put the token in a failure message", async () => {
    renderPage(
      {},
      {
        issue: () =>
          HttpResponse.json(
            { token: "short", expiresAt: "not a date" },
            {
              status: 201,
            },
          ),
      },
    );
    const user = userEvent.setup();
    const dialog = await open(user, vi_.create);
    await user.click(within(dialog).getByRole("button", { name: vi_.submit }));
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      vi_.failure,
    );
    expect(document.body.textContent).not.toContain("short");
  });
});
