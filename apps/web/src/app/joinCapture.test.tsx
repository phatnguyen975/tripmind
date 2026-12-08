import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { api } from "../../tests/support/groups";
import {
  joinToken,
  LocationProbe,
  otherJoinToken,
  pendingKey,
  recordRequests,
  serveSessionRestore,
  signedInPayload,
} from "../../tests/support/join";
import { server } from "../../tests/support/server";

function renderJoin(entry: string) {
  return render(
    <MemoryRouter initialEntries={[entry]}>
      <AppProviders>
        <LocationProbe />
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const location = () => screen.getByTestId("location");
const heading = () => screen.getByRole("heading", { level: 1 });

const text = {
  signedOutTitle: "Đăng nhập để xem lời mời",
  signedOutCopy:
    "Lời mời được giữ trong tab này. Sau khi đăng nhập, bạn sẽ quay lại đây để xem và tham gia nhóm.",
  signIn: "Đăng nhập",
  createAccount: "Tạo tài khoản",
  none: "Không có lời mời nào để mở",
  noneCopy: "Mở link mời mà người tổ chức gửi cho bạn.",
  unusable: "Không dùng được link mời này",
  ineligible: "Tài khoản này không dùng được nhóm",
  groupsLink: "Nhóm",
};

let recorder: ReturnType<typeof recordRequests> | undefined;
afterEach(() => recorder?.stop());

describe("capturing the invitation on /join", () => {
  it("keeps a signed-out visitor's token in this tab, removes it from the address and asks to sign in", async () => {
    recorder = recordRequests();
    serveSessionRestore(null);
    renderJoin(`/join#${joinToken}`);
    expect(
      await screen.findByRole(
        "heading",
        { name: text.signedOutTitle },
        { timeout: 4000 },
      ),
    ).toBeVisible();
    expect(location()).toHaveTextContent(/^\/join$/);
    expect(sessionStorage.getItem(pendingKey)).toBe(joinToken);
    expect(JSON.stringify({ ...localStorage })).not.toContain(joinToken);
    expect(screen.getByText(text.signedOutCopy)).toBeVisible();
    expect(screen.getByRole("link", { name: text.signIn })).toHaveAttribute(
      "href",
      "/signin",
    );
    expect(
      screen.getByRole("link", { name: text.createAccount }),
    ).toHaveAttribute("href", "/register");
    expect(
      recorder.urls.filter((url) => /group-invitations|groups/.test(url)),
    ).toEqual([]);
    expect(recorder.urls.join("\n")).not.toContain(joinToken);
    await waitFor(() => {
      expect(document.title).toBe(`${text.signedOutTitle} · TripMind`);
    });
    expect(heading()).toHaveFocus();
  });

  it("shows the sign-in prompt, not a flash of no invitation, while the session is restored", async () => {
    serveSessionRestore(null);
    renderJoin(`/join#${joinToken}`);
    expect(screen.queryByText(text.none)).toBeNull();
    await screen.findByRole("heading", { name: text.signedOutTitle });
    expect(screen.queryByText(text.none)).toBeNull();
    expect(sessionStorage.getItem(pendingKey)).toBe(joinToken);
  });

  it("replaces a pending token when another link is opened", async () => {
    serveSessionRestore(null);
    sessionStorage.setItem(pendingKey, joinToken);
    renderJoin(`/join#${otherJoinToken}`);
    await screen.findByRole("heading", { name: text.signedOutTitle });
    expect(sessionStorage.getItem(pendingKey)).toBe(otherJoinToken);
  });

  it.each([
    ["too short", "short"],
    ["with a dot", `${joinToken}.`],
    ["with a slash", `${joinToken}/x`],
    ["over 128 characters", "a".repeat(129)],
  ])(
    "stores nothing, clears a pending token and shows the unusable link for a fragment %s",
    async (_name, fragment) => {
      recorder = recordRequests();
      serveSessionRestore("member");
      sessionStorage.setItem(pendingKey, otherJoinToken);
      renderJoin(`/join#${fragment}`);
      expect(
        await screen.findByRole("heading", { name: text.unusable }),
      ).toBeVisible();
      expect(sessionStorage.getItem(pendingKey)).toBeNull();
      expect(location()).toHaveTextContent(/^\/join$/);
      expect(
        recorder.urls.filter((url) => /group-invitations|groups/.test(url)),
      ).toEqual([]);
    },
  );

  it("shows the unusable link for a malformed fragment even when the visitor is signed out", async () => {
    serveSessionRestore(null);
    renderJoin("/join#short");
    expect(
      await screen.findByRole("heading", { name: text.unusable }),
    ).toBeVisible();
  });

  it("shows No invitation to open with a link to the groups when nothing is pending", async () => {
    serveSessionRestore("member");
    renderJoin("/join");
    expect(
      await screen.findByRole("heading", { name: text.none }),
    ).toBeVisible();
    expect(screen.getByText(text.noneCopy)).toBeVisible();
    expect(
      within(screen.getByRole("main")).getByRole("link", {
        name: "Đến danh sách nhóm",
      }),
    ).toHaveAttribute("href", "/groups");
  });

  it.each(["business", "admin"])(
    "tells a %s account that only active members can use groups, clears the token and hides Groups",
    async (role) => {
      recorder = recordRequests();
      serveSessionRestore(role);
      renderJoin(`/join#${joinToken}`);
      expect(
        await screen.findByRole("heading", { name: text.ineligible }),
      ).toBeVisible();
      expect(
        screen.getByText(
          "Chỉ tài khoản thành viên đang hoạt động mới có thể tạo hoặc tham gia nhóm.",
        ),
      ).toBeVisible();
      await waitFor(() =>
        expect(sessionStorage.getItem(pendingKey)).toBeNull(),
      );
      expect(screen.queryByRole("link", { name: text.groupsLink })).toBeNull();
      expect(
        recorder.urls.filter((url) => /group-invitations|groups/.test(url)),
      ).toEqual([]);
    },
  );
});

describe("the destination after every successful sign-in", () => {
  async function signInWithPassword(user: ReturnType<typeof userEvent.setup>) {
    await user.type(await screen.findByLabelText(/Email/), "minh@example.test");
    await user.type(screen.getByLabelText(/Mật khẩu/), "CorrectPass1!");
    await user.click(
      within(screen.getByRole("main")).getByRole("button", {
        name: text.signIn,
      }),
    );
  }

  it("returns to /join after a password sign-in while an invitation is pending", async () => {
    serveSessionRestore(null);
    server.use(
      http.post(`${api}/accounts/session`, () =>
        HttpResponse.json(signedInPayload()),
      ),
      http.post(`${api}/group-invitations/preview`, () =>
        HttpResponse.json({ groupName: "Saigon Weekend", memberCount: 3 }),
      ),
    );
    const user = userEvent.setup();
    renderJoin(`/join#${joinToken}`);
    await user.click(await screen.findByRole("link", { name: text.signIn }));
    await signInWithPassword(user);
    await waitFor(() => expect(location()).toHaveTextContent(/^\/join$/));
    expect(sessionStorage.getItem(pendingKey)).toBe(joinToken);
  });

  it("still opens Account after a sign-in with no pending invitation", async () => {
    serveSessionRestore(null);
    server.use(
      http.post(`${api}/accounts/session`, () =>
        HttpResponse.json(signedInPayload()),
      ),
    );
    const user = userEvent.setup();
    renderJoin("/signin");
    await signInWithPassword(user);
    await waitFor(() => expect(location()).toHaveTextContent(/^\/account$/));
  });

  it("sends an authenticated visitor on a sign-in page to /join while an invitation is pending, and to Account otherwise", async () => {
    serveSessionRestore("member");
    sessionStorage.setItem(pendingKey, joinToken);
    server.use(
      http.post(`${api}/group-invitations/preview`, () =>
        HttpResponse.json({ groupName: "Saigon Weekend", memberCount: 3 }),
      ),
    );
    const first = renderJoin("/signin");
    await waitFor(() => expect(location()).toHaveTextContent(/^\/join$/));
    first.unmount();
    sessionStorage.clear();
    renderJoin("/register");
    await waitFor(() => expect(location()).toHaveTextContent(/^\/account$/));
  });

  it("returns to /join after completing registration verification while an invitation is pending, and to Account otherwise", async () => {
    serveSessionRestore(null);
    server.use(
      http.post(`${api}/accounts/registrations/verification`, () =>
        HttpResponse.json(signedInPayload()),
      ),
      http.post(`${api}/group-invitations/preview`, () =>
        HttpResponse.json({ groupName: "Saigon Weekend", memberCount: 3 }),
      ),
    );
    const verify = async (destination: RegExp) => {
      sessionStorage.setItem(
        "tripmind-pending-registration",
        JSON.stringify({
          registrationRef: "reg-ref-1",
          expiresAt: "2030-01-01T00:10:00Z",
          resendAvailableAt: new Date(Date.now() - 1000).toISOString(),
          delivery: "queued",
          method: "password",
        }),
      );
      const user = userEvent.setup();
      const view = renderJoin("/register/verify");
      await user.type(await screen.findByLabelText(/mã xác thực/i), "012345");
      await user.type(screen.getByLabelText(/^mật khẩu/i), "Example1!");
      await user.click(screen.getByRole("button", { name: /xác thực/i }));
      await waitFor(() => expect(location()).toHaveTextContent(destination));
      view.unmount();
    };
    sessionStorage.setItem(pendingKey, joinToken);
    await verify(/^\/join$/);
    sessionStorage.removeItem(pendingKey);
    await verify(/^\/account$/);
  });
});
