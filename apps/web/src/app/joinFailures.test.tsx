import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { useSession } from "@/app/providers/SessionContext";
import {
  joinedGroup,
  joinToken,
  LocationProbe,
  pendingKey,
  previewBody,
  problemResponse,
  secretDetail,
  serveInvitationJoin,
  serveSessionRestore,
} from "../../tests/support/join";

function SwitchAccount() {
  const { applySignedIn } = useSession();
  return (
    <button
      onClick={() =>
        applySignedIn({
          outcome: "signedIn",
          accessToken: "other",
          expiresIn: 3600,
          account: {
            id: "member-2",
            role: "member",
            displayName: "Bảo",
            avatarUrl: null,
          },
        })
      }
    >
      Switch account
    </button>
  );
}

function renderJoin(entry = `/join#${joinToken}`) {
  return render(
    <MemoryRouter initialEntries={[entry]}>
      <AppProviders>
        <LocationProbe />
        <SwitchAccount />
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const location = () => screen.getByTestId("location");
const text = {
  prompt: "Tham gia Saigon Weekend?",
  join: "Tham gia nhóm",
  retry: "Thử lại",
  unusable: "Không dùng được link mời này",
  unusableCopy: "Hãy nhờ người tổ chức gửi link mời mới.",
  full: "Nhóm đã đủ người",
  fullCopy: "Một nhóm có tối đa 20 thành viên.",
  ineligible: "Tài khoản này không dùng được nhóm",
  rateLimited: "Bạn đã thử quá nhiều lần",
  wait30: "Hãy thử lại sau 30 giây.",
  waitGeneric: "Vui lòng đợi trước khi thử lại.",
  errorTitle: "Không tải được dữ liệu",
  errorCopy: "TripMind chưa hoàn tất yêu cầu. Nội dung bạn nhập vẫn được giữ.",
  signedOut: "Đăng nhập để xem lời mời",
  goGroups: "Đến danh sách nhóm",
};
const slow = { timeout: 4000 };

const unusableCauses = [
  "an expired link",
  "a revoked link",
  "a replaced link",
  "a never-issued link",
  "a link of a suspended organizer",
];

async function openPreview() {
  await screen.findByRole("heading", { level: 1, name: text.prompt }, slow);
}

describe("an unusable link", () => {
  it.each(unusableCauses)(
    "shows the same state for %s from the preview, without a group or a cause",
    async () => {
      serveSessionRestore("member");
      serveInvitationJoin({
        preview: () => problemResponse("invitation-unusable", 404),
      });
      renderJoin();
      expect(
        await screen.findByRole(
          "heading",
          { level: 1, name: text.unusable },
          slow,
        ),
      ).toBeVisible();
      expect(screen.getByText(text.unusableCopy)).toBeVisible();
      expect(screen.queryByText(/Saigon Weekend|thành viên\./)).toBeNull();
      expect(document.body).not.toHaveTextContent(secretDetail);
      expect(sessionStorage.getItem(pendingKey)).toBeNull();
      expect(screen.getByRole("link", { name: text.goGroups })).toHaveAttribute(
        "href",
        "/groups",
      );
    },
  );

  it("replaces the preview and removes the group name when the join finds the link unusable", async () => {
    serveSessionRestore("member");
    serveInvitationJoin({
      accept: () => problemResponse("invitation-unusable", 404),
    });
    const user = userEvent.setup();
    renderJoin();
    await openPreview();
    await user.click(screen.getByRole("button", { name: text.join }));
    expect(
      await screen.findByRole("heading", { level: 1, name: text.unusable }),
    ).toBeVisible();
    expect(screen.queryByText(/Saigon Weekend/)).toBeNull();
    expect(screen.queryByRole("button", { name: text.join })).toBeNull();
    expect(sessionStorage.getItem(pendingKey)).toBeNull();
  });

  it.each(["preview", "accept"] as const)(
    "treats a 422 on /token from the %s as an unusable link",
    async (operation) => {
      serveSessionRestore("member");
      serveInvitationJoin({
        [operation]: () =>
          problemResponse("invalid-input", 422, { pointer: "/token" }),
      });
      const user = userEvent.setup();
      renderJoin();
      if (operation === "accept") {
        await openPreview();
        await user.click(screen.getByRole("button", { name: text.join }));
      }
      expect(
        await screen.findByRole(
          "heading",
          { level: 1, name: text.unusable },
          slow,
        ),
      ).toBeVisible();
      expect(document.body).not.toHaveTextContent(secretDetail);
      expect(sessionStorage.getItem(pendingKey)).toBeNull();
    },
  );

  it("does not treat a 422 on another field as an unusable link", async () => {
    serveSessionRestore("member");
    serveInvitationJoin({
      preview: () => problemResponse("invalid-input", 422, { pointer: "/x" }),
    });
    renderJoin();
    expect(
      await screen.findByRole(
        "heading",
        { level: 1, name: text.errorTitle },
        slow,
      ),
    ).toBeVisible();
    expect(sessionStorage.getItem(pendingKey)).toBe(joinToken);
  });
});

describe("a full group", () => {
  it("explains the 20-member maximum, links to the groups, does not open the group and clears the token", async () => {
    serveSessionRestore("member");
    serveInvitationJoin({
      accept: () => problemResponse("group-full", 409),
    });
    const user = userEvent.setup();
    renderJoin();
    await openPreview();
    await user.click(screen.getByRole("button", { name: text.join }));
    expect(
      await screen.findByRole("heading", { level: 1, name: text.full }),
    ).toBeVisible();
    expect(screen.getByText(text.fullCopy)).toBeVisible();
    expect(screen.getByRole("link", { name: text.goGroups })).toHaveAttribute(
      "href",
      "/groups",
    );
    expect(location()).toHaveTextContent(/^\/join$/);
    expect(sessionStorage.getItem(pendingKey)).toBeNull();
    expect(document.body).not.toHaveTextContent(secretDetail);
  });
});

describe("an ineligible account or an expired session", () => {
  it.each(["preview", "accept"] as const)(
    "shows the ineligible state on a 403 from the %s, clears the token and hides Groups",
    async (operation) => {
      serveSessionRestore("member");
      serveInvitationJoin({
        [operation]: () => problemResponse("access-denied", 403),
      });
      const user = userEvent.setup();
      renderJoin();
      if (operation === "accept") {
        await openPreview();
        expect(screen.getByRole("link", { name: "Nhóm" })).toBeVisible();
        await user.click(screen.getByRole("button", { name: text.join }));
      }
      expect(
        await screen.findByRole(
          "heading",
          { level: 1, name: text.ineligible },
          slow,
        ),
      ).toBeVisible();
      expect(sessionStorage.getItem(pendingKey)).toBeNull();
      await waitFor(() =>
        expect(screen.queryByRole("link", { name: "Nhóm" })).toBeNull(),
      );
    },
  );

  it.each(["preview", "accept"] as const)(
    "signs out locally on a 401 from the %s and shows the sign-in prompt with the token still pending",
    async (operation) => {
      serveSessionRestore("member");
      serveInvitationJoin({
        [operation]: () => problemResponse("unauthenticated", 401),
      });
      const user = userEvent.setup();
      renderJoin();
      if (operation === "accept") {
        await openPreview();
        await user.click(screen.getByRole("button", { name: text.join }));
      }
      expect(
        await screen.findByRole(
          "heading",
          { level: 1, name: text.signedOut },
          slow,
        ),
      ).toBeVisible();
      expect(sessionStorage.getItem(pendingKey)).toBe(joinToken);
      expect(screen.getByRole("link", { name: "Đăng nhập" })).toBeVisible();
    },
  );
});

describe("too many attempts", () => {
  it("shows the wait from Retry-After and repeats the preview on Try again", async () => {
    serveSessionRestore("member");
    let calls = 0;
    const state = serveInvitationJoin({
      preview: () =>
        ++calls === 1
          ? problemResponse("rate-limited", 429, { retryAfter: "30" })
          : HttpResponse.json(previewBody),
    });
    const user = userEvent.setup();
    renderJoin();
    expect(
      await screen.findByRole(
        "heading",
        { level: 1, name: text.rateLimited },
        slow,
      ),
    ).toBeVisible();
    expect(screen.getByText(text.wait30)).toBeVisible();
    expect(sessionStorage.getItem(pendingKey)).toBe(joinToken);
    expect(document.body).not.toHaveTextContent(secretDetail);
    await user.click(screen.getByRole("button", { name: text.retry }));
    await openPreview();
    expect(state.previews).toEqual([
      { token: joinToken },
      { token: joinToken },
    ]);
    expect(state.accepts).toEqual([]);
  });

  it("shows a generic wait when Retry-After is absent", async () => {
    serveSessionRestore("member");
    serveInvitationJoin({
      preview: () => problemResponse("rate-limited", 429),
    });
    renderJoin();
    expect(
      await screen.findByRole(
        "heading",
        { level: 1, name: text.rateLimited },
        slow,
      ),
    ).toBeVisible();
    expect(screen.getByText(text.waitGeneric)).toBeVisible();
    expect(screen.getByRole("button", { name: text.retry })).toBeVisible();
  });

  it("keeps the token on a 429 from the join and repeats the join on Try again", async () => {
    serveSessionRestore("member");
    let calls = 0;
    const state = serveInvitationJoin({
      accept: () =>
        ++calls === 1
          ? problemResponse("rate-limited", 429, { retryAfter: "30" })
          : HttpResponse.json(joinedGroup(), { status: 201 }),
    });
    const user = userEvent.setup();
    renderJoin();
    await openPreview();
    await user.click(screen.getByRole("button", { name: text.join }));
    expect(
      await screen.findByRole("heading", { level: 1, name: text.rateLimited }),
    ).toBeVisible();
    expect(screen.getByText(text.wait30)).toBeVisible();
    expect(sessionStorage.getItem(pendingKey)).toBe(joinToken);
    await user.click(screen.getByRole("button", { name: text.retry }));
    expect(
      await screen.findByText("Bạn đã tham gia Saigon Weekend."),
    ).toBeVisible();
    expect(state.accepts).toHaveLength(2);
    expect(state.previews).toHaveLength(1);
  });
});

describe("service errors", () => {
  it.each([
    ["a 500", () => problemResponse("internal-error", 500)],
    ["a network failure", () => HttpResponse.error()],
    ["a malformed body", () => HttpResponse.json({ nope: true })],
  ])(
    "shows the service-error state with Try again for %s from the preview",
    async (_name, preview) => {
      serveSessionRestore("member");
      let calls = 0;
      const state = serveInvitationJoin({
        preview: () =>
          ++calls === 1 ? preview() : HttpResponse.json(previewBody),
      });
      const user = userEvent.setup();
      renderJoin();
      expect(
        await screen.findByRole(
          "heading",
          { level: 1, name: text.errorTitle },
          slow,
        ),
      ).toBeVisible();
      expect(screen.getByText(text.errorCopy)).toBeVisible();
      expect(document.body).not.toHaveTextContent(secretDetail);
      expect(sessionStorage.getItem(pendingKey)).toBe(joinToken);
      await user.click(screen.getByRole("button", { name: text.retry }));
      await openPreview();
      expect(state.previews).toHaveLength(2);
    },
  );

  it("keeps the preview with an inline error and Join group enabled again after a failed join", async () => {
    serveSessionRestore("member");
    let calls = 0;
    const state = serveInvitationJoin({
      accept: () =>
        ++calls === 1
          ? problemResponse("internal-error", 500)
          : HttpResponse.json(joinedGroup(), { status: 201 }),
    });
    const user = userEvent.setup();
    renderJoin();
    await openPreview();
    await user.click(screen.getByRole("button", { name: text.join }));
    expect(await screen.findByRole("alert")).toHaveTextContent(text.errorCopy);
    expect(document.body).not.toHaveTextContent(secretDetail);
    expect(
      screen.getByRole("heading", { level: 1, name: text.prompt }),
    ).toBeVisible();
    expect(screen.getByRole("button", { name: text.join })).toBeEnabled();
    expect(sessionStorage.getItem(pendingKey)).toBe(joinToken);
    await user.click(screen.getByRole("button", { name: text.join }));
    expect(
      await screen.findByText("Bạn đã tham gia Saigon Weekend."),
    ).toBeVisible();
    expect(state.accepts).toHaveLength(2);
    expect(state.previews).toHaveLength(1);
  });
});

describe("a join failure belongs to the account that attempted it", () => {
  it("does not sign out again, or sign out a new session, after a 401 from the join", async () => {
    serveSessionRestore("member");
    let calls = 0;
    serveInvitationJoin({
      accept: () => problemResponse("unauthenticated", 401),
      preview: () => {
        calls++;
        return HttpResponse.json(previewBody);
      },
    });
    const user = userEvent.setup();
    renderJoin();
    await openPreview();
    await user.click(screen.getByRole("button", { name: text.join }));
    await screen.findByRole(
      "heading",
      { level: 1, name: text.signedOut },
      slow,
    );
    sessionStorage.setItem(pendingKey, joinToken);
    await user.click(screen.getByRole("button", { name: "Switch account" }));
    await openPreview();
    await new Promise((resolve) => setTimeout(resolve, 100));
    expect(
      screen.getByRole("heading", { level: 1, name: text.prompt }),
    ).toBeVisible();
    expect(screen.getByRole("button", { name: text.join })).toBeEnabled();
    expect(calls).toBeGreaterThan(1);
  });

  it("does not deny Groups to a different account after a 403 from the join", async () => {
    serveSessionRestore("member");
    serveInvitationJoin({
      accept: () => problemResponse("access-denied", 403),
    });
    const user = userEvent.setup();
    renderJoin();
    await openPreview();
    await user.click(screen.getByRole("button", { name: text.join }));
    await screen.findByRole(
      "heading",
      { level: 1, name: text.ineligible },
      slow,
    );
    await waitFor(() =>
      expect(screen.queryByRole("link", { name: "Nhóm" })).toBeNull(),
    );
    await user.click(screen.getByRole("button", { name: "Switch account" }));
    expect(await screen.findByRole("link", { name: "Nhóm" })).toBeVisible();
    await new Promise((resolve) => setTimeout(resolve, 100));
    expect(screen.getByRole("link", { name: "Nhóm" })).toBeVisible();
    expect(
      screen.queryByRole("heading", { level: 1, name: text.ineligible }),
    ).toBeNull();
  });
});
