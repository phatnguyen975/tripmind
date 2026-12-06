import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { Link, MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { server } from "../../tests/support/server";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { useSession } from "@/app/providers/SessionContext";

function SwitchAccount() {
  const { applySignedIn, status } = useSession();
  return (
    <button
      disabled={status !== "authenticated"}
      onClick={() =>
        applySignedIn({
          outcome: "signedIn",
          accessToken: "other",
          expiresIn: 3600,
          account: {
            id: "member-2",
            role: "member",
            displayName: "Minh",
            avatarUrl: null,
          },
        })
      }
    >
      Switch account
    </button>
  );
}

function RenewAccess() {
  const { httpClient } = useSession();
  return (
    <button
      onClick={() => void httpClient.request("/test-renewal", { auth: true })}
    >
      Renew access
    </button>
  );
}

describe("Groups route", () => {
  it("does not reveal a late response after changing detail routes", async () => {
    localStorage.clear();
    const first = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51";
    const second = "5e7a9c1b-3d5f-4b7a-8c9e-1f3a5c7e9b20";
    let release: () => void = () => {};
    let started: () => void = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    const requested = new Promise<void>((resolve) => {
      started = resolve;
    });
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "test",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/groups/:id", async ({ params }) => {
        if (params.id === first) {
          started();
          await pending;
        }
        return HttpResponse.json({
          groupId: params.id,
          name: params.id === first ? "Old group" : "New group",
          isOrganizer: true,
          memberCount: 1,
          members: [
            {
              memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
              displayName: "Linh",
              isOrganizer: true,
              availableForTrips: true,
            },
          ],
          limits: {
            groupBudgetVnd: null,
            myCapVnd: null,
            effectiveCapVnd: null,
          },
        });
      }),
    );
    render(
      <MemoryRouter initialEntries={[`/groups/${first}`]}>
        <AppProviders>
          <Link to={`/groups/${second}`}>Open another</Link>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    await requested;
    await userEvent.click(screen.getByRole("link", { name: "Open another" }));
    expect(
      await screen.findByRole("heading", { name: "New group" }),
    ).toHaveFocus();
    await act(async () => {
      release();
    });
    expect(screen.queryByRole("heading", { name: "Old group" })).toBeNull();
  });

  it("does not start concurrent next-page requests", async () => {
    localStorage.clear();
    let release: () => void = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    let nextRequests = 0;
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "test",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/groups", async ({ request }) => {
        if (new URL(request.url).searchParams.has("cursor")) {
          nextRequests++;
          await pending;
          return HttpResponse.json({ items: [], nextCursor: null });
        }
        return HttpResponse.json({
          items: [
            {
              groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
              name: "First",
              isOrganizer: true,
              memberCount: 1,
            },
          ],
          nextCursor: "cursor",
        });
      }),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    const button = await screen.findByRole("button", { name: "Xem thêm" });
    fireEvent.click(button);
    fireEvent.click(button);
    await waitFor(() => expect(nextRequests).toBe(1));
    await act(async () => {
      release();
    });
    expect(
      await screen.findByText("Đã hiển thị tất cả nhóm của bạn."),
    ).toBeVisible();
    expect(screen.getByRole("heading", { name: "Nhóm của bạn" })).toHaveFocus();
    expect(nextRequests).toBe(1);
  });
  it.each([401, 403])(
    "removes earlier cards when an append returns %i",
    async (status) => {
      localStorage.clear();
      server.use(
        http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
          HttpResponse.json({
            outcome: "signedIn",
            accessToken: "test",
            expiresIn: 3600,
            account: {
              id: "member-1",
              role: "member",
              displayName: "Linh",
              avatarUrl: null,
            },
          }),
        ),
        http.get("http://127.0.0.1:8080/groups", ({ request }) => {
          if (!new URL(request.url).searchParams.has("cursor"))
            return HttpResponse.json({
              items: [
                {
                  groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
                  name: "Private group",
                  isOrganizer: true,
                  memberCount: 1,
                },
              ],
              nextCursor: "cursor",
            });
          return HttpResponse.json(
            {
              type:
                status === 403
                  ? "urn:tripmind:problem:access-denied"
                  : "urn:tripmind:problem:unauthenticated",
              title: "Denied",
              status,
              detail: "Denied",
            },
            { status },
          );
        }),
      );
      render(
        <MemoryRouter initialEntries={["/groups"]}>
          <AppProviders>
            <AppRoutes />
          </AppProviders>
        </MemoryRouter>,
      );
      await userEvent.click(
        await screen.findByRole("button", { name: "Xem thêm" }),
      );
      await waitFor(() =>
        expect(
          screen.queryByRole("link", { name: "Private group" }),
        ).toBeNull(),
      );
      expect(
        await screen.findByText(
          status === 403
            ? "Tài khoản này không thể sử dụng nhóm."
            : "Đăng nhập để xem nhóm của bạn.",
        ),
      ).toBeVisible();
    },
  );
  it("keeps a groups denial after token renewal", async () => {
    localStorage.clear();
    let renewalRequests = 0;
    let protectedRequests = 0;
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () => {
        renewalRequests++;
        return HttpResponse.json({
          outcome: "signedIn",
          accessToken: `token-${renewalRequests}`,
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        });
      }),
      http.get("http://127.0.0.1:8080/groups", () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:access-denied",
            title: "Denied",
            status: 403,
            detail: "Denied",
          },
          { status: 403 },
        ),
      ),
      http.get("http://127.0.0.1:8080/test-renewal", () =>
        ++protectedRequests === 1
          ? HttpResponse.json({}, { status: 401 })
          : new HttpResponse(null, { status: 204 }),
      ),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <RenewAccess />
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    expect(
      await screen.findByText("Tài khoản này không thể sử dụng nhóm."),
    ).toBeVisible();
    await userEvent.click(screen.getByRole("button", { name: "Renew access" }));
    await screen.findByText("Tài khoản này không thể sử dụng nhóm.");
    await waitFor(() => expect(protectedRequests).toBe(2));
    expect(renewalRequests).toBe(2);
    expect(screen.queryByRole("link", { name: "Nhóm" })).toBeNull();
  });
  it("creates a group using a trimmed name and opens its details", async () => {
    localStorage.clear();
    const id = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51";
    const detail = {
      groupId: id,
      name: "Hà Nội",
      isOrganizer: true,
      memberCount: 1,
      members: [
        {
          memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
          displayName: "Linh",
          isOrganizer: true,
          availableForTrips: true,
        },
      ],
      limits: { groupBudgetVnd: null, myCapVnd: null, effectiveCapVnd: null },
    };
    let body: unknown;
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "test",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/groups", () =>
        HttpResponse.json({ items: [], nextCursor: null }),
      ),
      http.post("http://127.0.0.1:8080/groups", async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(detail, { status: 201 });
      }),
      http.get("http://127.0.0.1:8080/groups/:id", () =>
        HttpResponse.json(detail),
      ),
    );
    const user = userEvent.setup();
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    await user.click(await screen.findByRole("button", { name: "Tạo nhóm" }));
    await user.type(
      screen.getByRole("textbox", { name: "Tên nhóm" }),
      "  Hà Nội  ",
    );
    await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
    expect(
      await screen.findByRole("heading", { name: "Hà Nội" }),
    ).toHaveFocus();
    expect(body).toEqual({ name: "Hà Nội" });
    expect(screen.getByText("Đã tạo nhóm.")).toBeVisible();
  });
  it("restarts the list after a rejected cursor", async () => {
    localStorage.clear();
    let firstReads = 0;
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "test",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/groups", ({ request }) => {
        if (new URL(request.url).searchParams.has("cursor"))
          return HttpResponse.json(
            {
              type: "urn:tripmind:problem:invalid-group-query",
              title: "Invalid",
              status: 400,
              detail: "Invalid cursor",
            },
            { status: 400 },
          );
        firstReads++;
        return HttpResponse.json({
          items: [
            {
              groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
              name: "First",
              isOrganizer: true,
              memberCount: 1,
            },
          ],
          nextCursor: "cursor",
        });
      }),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    await userEvent.click(
      await screen.findByRole("button", { name: "Xem thêm" }),
    );
    await userEvent.click(
      await screen.findByRole("button", { name: "Tải lại từ đầu" }),
    );
    expect(await screen.findByRole("link", { name: "First" })).toBeVisible();
    expect(firstReads).toBe(2);
  });
  it("retains earlier groups and retries a failed next page", async () => {
    localStorage.clear();
    let attempts = 0;
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "test",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/groups", ({ request }) => {
        if (!new URL(request.url).searchParams.has("cursor"))
          return HttpResponse.json({
            items: [
              {
                groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
                name: "First",
                isOrganizer: true,
                memberCount: 1,
              },
            ],
            nextCursor: "cursor",
          });
        if (++attempts === 1) return HttpResponse.json({}, { status: 500 });
        return HttpResponse.json({
          items: [
            {
              groupId: "5e7a9c1b-3d5f-4b7a-8c9e-1f3a5c7e9b20",
              name: "Second",
              isOrganizer: false,
              memberCount: 1,
            },
          ],
          nextCursor: null,
        });
      }),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    await userEvent.click(
      await screen.findByRole("button", { name: "Xem thêm" }),
    );
    expect(
      await screen.findByRole("button", { name: "Thử lại" }),
    ).toBeVisible();
    expect(screen.getByRole("link", { name: "First" })).toBeVisible();
    await userEvent.click(screen.getByRole("button", { name: "Thử lại" }));
    expect(await screen.findByRole("link", { name: "Second" })).toHaveFocus();
    expect(attempts).toBe(2);
  });
  it("appends the next page using the opaque cursor", async () => {
    localStorage.clear();
    const cursors: string[] = [];
    const limits: string[] = [];
    const makeItems = (start: number, count: number) =>
      Array.from({ length: count }, (_, index) => ({
        groupId: `0b9c3c1e-6f2a-4d5e-9a87-${String(start + index).padStart(12, "0")}`,
        name: `Group ${start + index}`,
        isOrganizer: false,
        memberCount: 1,
      }));
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "test",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/groups", ({ request }) => {
        const params = new URL(request.url).searchParams;
        const cursor = params.get("cursor");
        limits.push(params.get("limit") ?? "");
        if (cursor) cursors.push(cursor);
        return HttpResponse.json(
          cursor
            ? {
                items: makeItems(21, 5),
                nextCursor: null,
              }
            : {
                items: makeItems(1, 20),
                nextCursor: "a+b/= ?",
              },
        );
      }),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    await userEvent.click(
      await screen.findByRole("button", { name: "Xem thêm" }),
    );
    expect(await screen.findByRole("link", { name: "Group 21" })).toHaveFocus();
    expect(screen.getByRole("link", { name: "Group 1" })).toBeVisible();
    expect(screen.getByRole("link", { name: "Group 25" })).toBeVisible();
    expect(screen.getByText("Đã hiển thị tất cả nhóm của bạn.")).toBeVisible();
    expect(cursors).toEqual(["a+b/= ?"]);
    expect(limits).toEqual(["20", "20"]);
  });
  it("does not reveal details when group access is denied", async () => {
    localStorage.clear();
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "test",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/groups/:id", () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:access-denied",
            title: "Denied",
            status: 403,
            detail: "Denied",
          },
          { status: 403 },
        ),
      ),
    );
    render(
      <MemoryRouter
        initialEntries={["/groups/0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51"]}
      >
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    expect(
      await screen.findByText("Tài khoản này không thể sử dụng nhóm."),
    ).toBeVisible();
    expect(screen.queryByRole("heading", { name: "Thành viên" })).toBeNull();
    expect(screen.queryByRole("link", { name: "Nhóm" })).toBeNull();
  });
  it("retries a failed group detail read", async () => {
    localStorage.clear();
    let count = 0;
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "test",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/groups/:id", () => {
        if (++count === 1) return HttpResponse.json({}, { status: 500 });
        return HttpResponse.json({
          groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
          name: "Hà Nội",
          isOrganizer: true,
          memberCount: 1,
          members: [
            {
              memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
              displayName: "Linh",
              isOrganizer: true,
              availableForTrips: true,
            },
          ],
          limits: {
            groupBudgetVnd: null,
            myCapVnd: null,
            effectiveCapVnd: null,
          },
        });
      }),
    );
    render(
      <MemoryRouter
        initialEntries={["/groups/0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51"]}
      >
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    await userEvent.click(
      await screen.findByRole("button", { name: "Thử lại" }),
    );
    expect(
      await screen.findByRole("heading", { name: "Hà Nội" }),
    ).toBeVisible();
    expect(count).toBe(2);
  });
  it("shows a generic state for a missing or inaccessible group", async () => {
    localStorage.clear();
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "test",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/groups/:id", () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:group-not-found",
            title: "Not found",
            status: 404,
            detail: "Not found",
          },
          { status: 404 },
        ),
      ),
    );
    render(
      <MemoryRouter initialEntries={["/groups/missing"]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    expect(
      await screen.findByRole("heading", { name: "Không tìm thấy nhóm" }),
    ).toBeVisible();
    expect(
      screen.getByText(
        "Nhóm này không tồn tại hoặc bạn không phải thành viên.",
      ),
    ).toBeVisible();
    expect(screen.getAllByText("Không tìm thấy nhóm")).toHaveLength(1);
    expect(screen.queryByRole("heading", { name: "Thành viên" })).toBeNull();
    expect(
      screen.getAllByRole("link", { name: "Nhóm của bạn" })[0],
    ).toHaveAttribute("href", "/groups");
  });
  it("uses singular and plural member counts in English", async () => {
    localStorage.clear();
    localStorage.setItem("tripmind-locale", "en");
    const solo = {
      groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
      name: "Solo trip",
      isOrganizer: true,
      memberCount: 1,
    };
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "test",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/groups", () =>
        HttpResponse.json({
          items: [
            solo,
            {
              groupId: "5e7a9c1b-3d5f-4b7a-8c9e-1f3a5c7e9b20",
              name: "Family trip",
              isOrganizer: false,
              memberCount: 3,
            },
          ],
          nextCursor: null,
        }),
      ),
      http.get("http://127.0.0.1:8080/groups/:id", () =>
        HttpResponse.json({
          ...solo,
          members: [
            {
              memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
              displayName: "Linh",
              isOrganizer: true,
              availableForTrips: true,
            },
          ],
          limits: {
            groupBudgetVnd: null,
            myCapVnd: null,
            effectiveCapVnd: null,
          },
        }),
      ),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    await screen.findByRole("link", { name: "Solo trip" });
    expect(screen.getByText("1 member")).toBeVisible();
    expect(screen.getByText("3 members")).toBeVisible();
    await userEvent.click(screen.getByRole("link", { name: "Solo trip" }));
    await screen.findByRole("heading", { name: "Solo trip", level: 1 });
    expect(screen.getByText("1 member")).toBeVisible();
    localStorage.clear();
  });
  it("opens a group and lists its members in response order", async () => {
    localStorage.clear();
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "test",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/groups/:id", () =>
        HttpResponse.json({
          groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
          name: "Hà Nội",
          isOrganizer: true,
          memberCount: 2,
          members: [
            {
              memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
              displayName: "Linh",
              isOrganizer: true,
              availableForTrips: true,
            },
            {
              memberId: "a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13",
              displayName: "Minh",
              isOrganizer: false,
              availableForTrips: false,
            },
          ],
          limits: {
            groupBudgetVnd: null,
            myCapVnd: null,
            effectiveCapVnd: null,
          },
        }),
      ),
    );
    render(
      <MemoryRouter
        initialEntries={["/groups/0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51"]}
      >
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    const heading = await screen.findByRole("heading", {
      name: "Hà Nội",
      level: 1,
    });
    expect(heading).toHaveFocus();
    expect(document.title).toBe("Hà Nội · TripMind");
    expect(screen.getByText("Linh")).toBeVisible();
    expect(screen.getByText("Minh")).toBeVisible();
    expect(screen.getByText(/Không khả dụng cho chuyến đi/)).toBeVisible();
    expect(screen.getByRole("link", { name: "Nhóm của bạn" })).toHaveAttribute(
      "href",
      "/groups",
    );
  });
  it("returns to the signed-out state after a final 401", async () => {
    localStorage.clear();
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "test",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/groups", () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:unauthenticated",
            title: "Sign in",
            status: 401,
            detail: "Sign in",
          },
          { status: 401 },
        ),
      ),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    expect(
      await screen.findByText("Đăng nhập để xem nhóm của bạn."),
    ).toBeVisible();
    expect(screen.queryByRole("link", { name: "Nhóm" })).toBeNull();
  });
  it("does not show a late response from the previous account", async () => {
    localStorage.clear();
    let release: () => void = () => {};
    let requested: () => void = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    const started = new Promise<void>((resolve) => {
      requested = resolve;
    });
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "first",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/groups", async ({ request }) => {
        if (request.headers.get("Authorization") === "Bearer first") {
          requested();
          await pending;
          return HttpResponse.json({
            items: [
              {
                groupId: "66e6b19b-36ac-44a5-bda4-63f8b9460f02",
                name: "Private old group",
                isOrganizer: true,
                memberCount: 1,
              },
            ],
            nextCursor: null,
          });
        }
        return HttpResponse.json({
          items: [
            {
              groupId: "cb4e57c1-d5a6-4e7f-b941-a31842e1412b",
              name: "New group",
              isOrganizer: true,
              memberCount: 1,
            },
          ],
          nextCursor: null,
        });
      }),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <SwitchAccount />
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    await started;
    await userEvent.click(
      screen.getByRole("button", { name: "Switch account" }),
    );
    expect(
      await screen.findByRole("link", { name: "New group" }),
    ).toBeVisible();
    release();
    expect(screen.queryByText("Private old group")).toBeNull();
  });
  it.each(["business", "admin"])(
    "does not request groups for a %s account",
    async (role) => {
      localStorage.clear();
      let requests = 0;
      server.use(
        http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
          HttpResponse.json({
            outcome: "signedIn",
            accessToken: "test",
            expiresIn: 3600,
            account: {
              id: "other",
              role,
              displayName: "Linh",
              avatarUrl: null,
            },
          }),
        ),
        http.get("http://127.0.0.1:8080/groups", () => {
          requests++;
          return HttpResponse.json({ items: [], nextCursor: null });
        }),
      );
      render(
        <MemoryRouter initialEntries={["/groups"]}>
          <AppProviders>
            <AppRoutes />
          </AppProviders>
        </MemoryRouter>,
      );
      expect(
        await screen.findByText("Tài khoản này không thể sử dụng nhóm."),
      ).toBeVisible();
      expect(screen.queryByRole("link", { name: "Nhóm" })).toBeNull();
      expect(requests).toBe(0);
    },
  );
  it("hides the header entry after an access denial", async () => {
    localStorage.clear();
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "test",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/groups", () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:access-denied",
            title: "Denied",
            status: 403,
            detail: "Denied",
          },
          { status: 403 },
        ),
      ),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    expect(
      await screen.findByText("Tài khoản này không thể sử dụng nhóm."),
    ).toBeVisible();
    expect(screen.queryByRole("link", { name: "Nhóm" })).toBeNull();
  });

  it.each(["malformed", "server error"])(
    "retries a %s first-page response",
    async (failure) => {
      localStorage.clear();
      let count = 0;
      server.use(
        http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
          HttpResponse.json({
            outcome: "signedIn",
            accessToken: "test",
            expiresIn: 3600,
            account: {
              id: "member-1",
              role: "member",
              displayName: "Linh",
              avatarUrl: null,
            },
          }),
        ),
        http.get("http://127.0.0.1:8080/groups", () => {
          count++;
          if (count === 1 && failure === "server error")
            return HttpResponse.json({}, { status: 500 });
          return HttpResponse.json(
            count === 1 ? { items: [] } : { items: [], nextCursor: null },
          );
        }),
      );
      render(
        <MemoryRouter initialEntries={["/groups"]}>
          <AppProviders>
            <AppRoutes />
          </AppProviders>
        </MemoryRouter>,
      );
      await userEvent.click(
        await screen.findByRole("button", { name: "Thử lại" }),
      );
      expect(await screen.findByText("Bạn chưa có nhóm nào.")).toBeVisible();
      expect(count).toBe(2);
    },
  );
  it("loads the first page for a member and presents links in server order", async () => {
    localStorage.clear();
    let search = "";
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "test",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/groups", ({ request }) => {
        search = new URL(request.url).search;
        return HttpResponse.json({
          items: [
            {
              groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
              name: "Hà Nội",
              isOrganizer: true,
              memberCount: 2,
            },
            {
              groupId: "5e7a9c1b-3d5f-4b7a-8c9e-1f3a5c7e9b20",
              name: "Đà Lạt",
              isOrganizer: false,
              memberCount: 1,
            },
          ],
          nextCursor: null,
        });
      }),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    expect(await screen.findByRole("link", { name: "Hà Nội" })).toHaveAttribute(
      "href",
      "/groups/0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
    );
    expect(screen.getByRole("link", { name: "Đà Lạt" })).toHaveAttribute(
      "href",
      "/groups/5e7a9c1b-3d5f-4b7a-8c9e-1f3a5c7e9b20",
    );
    expect(search).toBe("?limit=20");
    expect(screen.getByRole("link", { name: "Nhóm" })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });
  it("offers sign in to a signed-out visitor without requesting groups", async () => {
    localStorage.clear();
    let requests = 0;
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({}, { status: 401 }),
      ),
      http.get("http://127.0.0.1:8080/groups", () => {
        requests++;
        return HttpResponse.json({ items: [], nextCursor: null });
      }),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    expect(
      await screen.findByRole("heading", { name: "Nhóm của bạn" }),
    ).toBeVisible();
    expect(
      await screen.findByRole("link", { name: "Đăng nhập" }),
    ).toHaveAttribute("href", "/signin");
    expect(requests).toBe(0);
  });
  it("makes no groups read and shows no entry while the session is restoring", async () => {
    localStorage.clear();
    let requests = 0;
    let release = () => {};
    let markStarted = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    const started = new Promise<void>((resolve) => {
      markStarted = resolve;
    });
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", async () => {
        markStarted();
        await pending;
        return HttpResponse.json({
          outcome: "signedIn",
          accessToken: "test",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        });
      }),
      http.get("http://127.0.0.1:8080/groups", () => {
        requests++;
        return HttpResponse.json({ items: [], nextCursor: null });
      }),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    await started;
    expect(await screen.findByText("Đang tải nhóm…")).toBeVisible();
    await new Promise((resolve) => setTimeout(resolve, 100));
    expect(screen.queryByRole("link", { name: "Nhóm" })).toBeNull();
    expect(screen.queryByRole("link", { name: "Đăng nhập" })).toBeNull();
    expect(requests).toBe(0);
    await act(async () => {
      release();
    });
    expect(await screen.findByRole("link", { name: "Nhóm" })).toBeVisible();
    await waitFor(() => expect(requests).toBe(1));
  });
});
