import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { ApiError, type HttpClient, type SessionAccount } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { AdminMemberReportsPage } from "./AdminMemberReportsPage";

const ADMIN_ID = "11111111-1111-4111-8111-111111111111";
const REPORTER_ID = "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81";
const REPORTED_ID = "9c1e5b7a-3d2f-4a8e-8b6c-1d2e3f4a5b6c";
const REPORT_1_ID = "3a4b5c6d-7e8f-4a9b-8c0d-1e2f3a4b5c6d";
const REPORT_2_ID = "7b8c9d0e-1f2a-4b3c-8d4e-5f6a7b8c9d0e";

const adminAccount: SessionAccount = {
  id: ADMIN_ID,
  email: "admin@example.com",
  displayName: "Admin An",
  role: "admin",
  avatarUrl: null,
};

const memberAccount: SessionAccount = {
  ...adminAccount,
  id: REPORTER_ID,
  role: "member",
  displayName: "Linh",
};

function renderPage(
  props: Partial<React.ComponentProps<typeof AdminMemberReportsPage>> & {
    client: HttpClient;
  },
  initialEntry = "/admin/member-reports",
) {
  window.localStorage.removeItem("tripmind.locale");
  return render(
    <LocaleProvider>
      <MemoryRouter initialEntries={[initialEntry]}>
        <AdminMemberReportsPage
          status="authenticated"
          account={adminAccount}
          onSessionExpired={vi.fn()}
          {...props}
        />
      </MemoryRouter>
    </LocaleProvider>,
  );
}

describe("AdminMemberReportsPage", () => {
  it("renders sign-in gate for signed-out callers without fetching reports", () => {
    const request = vi.fn();
    renderPage({
      status: "unauthenticated",
      account: null,
      client: { request } as unknown as HttpClient,
    });

    expect(
      screen.getByRole("heading", { name: "Vui lòng đăng nhập" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "Đăng nhập bằng tài khoản quản trị viên đang hoạt động để xem báo cáo thành viên.",
      ),
    ).toBeInTheDocument();
    expect(request).not.toHaveBeenCalled();
  });

  it("renders access denied for member without fetching reports", () => {
    const request = vi.fn();
    renderPage({
      status: "authenticated",
      account: memberAccount,
      client: { request } as unknown as HttpClient,
    });

    expect(
      screen.getByRole("heading", { name: "Không có quyền truy cập" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "Chỉ quản trị viên đang hoạt động mới có quyền xem danh sách báo cáo thành viên.",
      ),
    ).toBeInTheDocument();
    expect(request).not.toHaveBeenCalled();
  });

  it("renders access denied when the API returns 403 access-denied", async () => {
    const request = vi.fn().mockRejectedValueOnce(
      new ApiError({
        type: "urn:tripmind:problem:access-denied",
        title: "Administrator access required",
        status: 403,
        detail: "Only active administrators can inspect member reports.",
      }),
    );

    renderPage({
      client: { request } as unknown as HttpClient,
    });

    expect(
      await screen.findByRole("heading", { name: "Không có quyền truy cập" }),
    ).toBeInTheDocument();
  });

  it("loads read-only reports newest first and paginates with Load more", async () => {
    const user = userEvent.setup();
    const request = vi
      .fn()
      .mockResolvedValueOnce({
        items: [
          {
            reportId: REPORT_1_ID,
            reason: "Profile appears to impersonate another person",
            reportedAt: "2026-12-19T02:20:00Z",
            reporter: { accountId: REPORTER_ID, displayName: "Linh" },
            reportedMember: { accountId: REPORTED_ID, displayName: "Minh" },
          },
        ],
        nextCursor: "cursor-page-2",
      })
      .mockResolvedValueOnce({
        items: [
          {
            reportId: REPORT_2_ID,
            reason: "Repeated unsolicited messages",
            reportedAt: "2026-12-18T10:00:00Z",
            reporter: { accountId: REPORTER_ID, displayName: "Linh" },
            reportedMember: { accountId: REPORTED_ID, displayName: "Minh" },
          },
        ],
        nextCursor: null,
      });

    renderPage({ client: { request } as unknown as HttpClient });

    expect(
      await screen.findByText("Profile appears to impersonate another person"),
    ).toBeInTheDocument();
    expect(screen.getByText("Chế độ chỉ đọc")).toBeInTheDocument();
    expect(screen.getByText(REPORT_1_ID)).toBeInTheDocument();
    expect(screen.getByText("Linh")).toBeInTheDocument();
    expect(screen.getByText("Minh")).toBeInTheDocument();
    expect(request).toHaveBeenCalledWith("/admin/member-reports?limit=20", {
      auth: true,
      headers: { "Accept-Language": "vi" },
      signal: expect.any(AbortSignal),
    });

    await user.click(screen.getByRole("button", { name: "Tải thêm" }));

    expect(
      await screen.findByText("Repeated unsolicited messages"),
    ).toBeInTheDocument();
    expect(request).toHaveBeenLastCalledWith(
      "/admin/member-reports?limit=20&cursor=cursor-page-2",
      {
        auth: true,
        headers: { "Accept-Language": "vi" },
        signal: expect.any(AbortSignal),
      },
    );
    expect(
      screen.queryByRole("button", { name: "Tải thêm" }),
    ).not.toBeInTheDocument();
  });

  it("applies and clears UUID filters and surfaces 400 invalid-member-report-query inline", async () => {
    const user = userEvent.setup();
    const request = vi
      .fn()
      .mockResolvedValueOnce({ items: [], nextCursor: null })
      .mockRejectedValueOnce(
        new ApiError({
          type: "urn:tripmind:problem:invalid-member-report-query",
          title: "List parameters could not be accepted",
          status: 400,
          detail: "Provide a valid UUID for reporterId.",
        }),
      )
      .mockResolvedValueOnce({ items: [], nextCursor: null });

    renderPage({ client: { request } as unknown as HttpClient });

    expect(
      await screen.findByText("Chưa có báo cáo thành viên nào"),
    ).toBeInTheDocument();

    const reporterInput = screen.getByLabelText("Mã người báo cáo (UUID)");
    await user.type(reporterInput, "not-a-uuid");
    await user.click(screen.getByRole("button", { name: "Áp dụng bộ lọc" }));

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(
      "Bộ lọc hoặc tham số phân trang không hợp lệ. Vui lòng nhập đúng định dạng UUID.",
    );

    await user.click(screen.getByRole("button", { name: "Xóa bộ lọc" }));

    await waitFor(() => {
      expect(reporterInput).toHaveValue("");
    });
    expect(request).toHaveBeenLastCalledWith("/admin/member-reports?limit=20", {
      auth: true,
      headers: { "Accept-Language": "vi" },
      signal: expect.any(AbortSignal),
    });
  });

  it("calls onSessionExpired when the API returns 401", async () => {
    const onSessionExpired = vi.fn();
    const request = vi.fn().mockRejectedValueOnce(
      new ApiError({
        type: "urn:tripmind:problem:invalid-access-token",
        title: "Unauthorized",
        status: 401,
        detail: "Session expired",
      }),
    );

    renderPage({
      client: { request } as unknown as HttpClient,
      onSessionExpired,
    });

    await waitFor(() => {
      expect(onSessionExpired).toHaveBeenCalledTimes(1);
    });
  });
});
