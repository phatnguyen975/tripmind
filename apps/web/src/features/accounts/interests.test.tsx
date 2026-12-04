import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";
import { server } from "../../../tests/support/server";
import {
  createHttpClient,
  createSessionManager,
  type AccountRole,
} from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { AccountPage } from "./index";

const BASE_URL = "http://127.0.0.1:8080";
const ACCOUNT_ID = "94de09ab-2aa6-470e-a95b-b085983c7ff2";

function renderAccount(role: AccountRole = "member") {
  const sessionManager = createSessionManager({ baseUrl: BASE_URL });
  const httpClient = createHttpClient({ baseUrl: BASE_URL, sessionManager });
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const user = userEvent.setup();

  render(
    <LocaleProvider>
      <QueryClientProvider client={queryClient}>
        <AccountPage
          account={{
            id: ACCOUNT_ID,
            role,
            displayName: "Linh",
            avatarUrl: null,
          }}
          httpClient={httpClient}
          onSignedOut={vi.fn()}
        />
      </QueryClientProvider>
    </LocaleProvider>,
  );

  return { user, queryClient };
}

function mockInterests(initial: string[]) {
  let saved = initial;
  const putBodies: unknown[] = [];

  server.use(
    http.get(`${BASE_URL}/accounts/me/interests`, () =>
      HttpResponse.json({ interestTags: saved }),
    ),
    http.put(`${BASE_URL}/accounts/me/interests`, async ({ request }) => {
      const body = (await request.json()) as { interestTags: string[] };
      putBodies.push(body);
      saved = body.interestTags;
      return HttpResponse.json({ interestTags: saved });
    }),
  );

  return { putBodies, getSaved: () => saved };
}

describe("Account interests", () => {
  it("loads, saves and clears a member's interests", async () => {
    const { putBodies } = mockInterests(["architecture"]);
    const { user } = renderAccount();

    await user.click(await screen.findByRole("tab", { name: "Sở thích" }));
    expect(await screen.findByText("architecture")).toBeInTheDocument();

    await user.type(screen.getByLabelText(/Thêm sở thích/), "street food");
    await user.click(screen.getByRole("button", { name: "Thêm" }));
    expect(screen.getByText("street food")).toBeInTheDocument();
    expect(screen.getByText(/Bạn có thay đổi chưa lưu/)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Lưu thay đổi" }));
    expect(await screen.findByText(/Đã lưu sở thích/)).toBeInTheDocument();
    expect(putBodies.at(-1)).toEqual({
      interestTags: ["architecture", "street food"],
    });

    await user.click(screen.getByRole("button", { name: "Xóa architecture" }));
    await user.click(screen.getByRole("button", { name: "Xóa street food" }));
    await user.click(screen.getByRole("button", { name: "Lưu thay đổi" }));

    expect(
      await screen.findByText(/Bạn chưa thêm sở thích nào/),
    ).toBeInTheDocument();
    expect(putBodies.at(-1)).toEqual({ interestTags: [] });
  });

  it("preserves an unsaved draft when switching account tabs", async () => {
    mockInterests([]);
    const { user } = renderAccount();

    await user.click(await screen.findByRole("tab", { name: "Sở thích" }));
    await user.type(screen.getByLabelText(/Thêm sở thích/), "architecture");
    await user.click(screen.getByRole("button", { name: "Thêm" }));
    expect(screen.getByText("architecture")).toBeInTheDocument();

    await user.click(screen.getByRole("tab", { name: "Thông tin tài khoản" }));
    await user.click(screen.getByRole("tab", { name: "Sở thích" }));

    expect(screen.getByText("architecture")).toBeInTheDocument();
    expect(screen.getByText(/Bạn có thay đổi chưa lưu/)).toBeInTheDocument();
  });

  it("does not expose interests to privileged accounts", async () => {
    server.use(
      http.get(`${BASE_URL}/accounts/me/interests`, () => {
        throw new Error("Privileged accounts must not request interests");
      }),
    );
    renderAccount("admin");

    expect(
      screen.queryByRole("tab", { name: "Sở thích" }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("tab", { name: "Thông tin tài khoản" }),
    ).toBeInTheDocument();
  });

  it("preserves the draft and reports a server validation failure", async () => {
    server.use(
      http.get(`${BASE_URL}/accounts/me/interests`, () =>
        HttpResponse.json({ interestTags: ["architecture"] }),
      ),
      http.put(`${BASE_URL}/accounts/me/interests`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:invalid-input",
            title: "Invalid request fields",
            status: 422,
            detail: "Correct the listed fields and try again.",
            errors: [
              {
                pointer: "/interestTags/0",
                code: "invalid",
                message: "Enter a nonblank tag of at most 64 characters.",
              },
            ],
          },
          {
            status: 422,
            headers: { "Content-Type": "application/problem+json" },
          },
        ),
      ),
    );
    const { user } = renderAccount();

    await user.click(await screen.findByRole("tab", { name: "Sở thích" }));
    expect(await screen.findByText("architecture")).toBeInTheDocument();
    await user.type(screen.getByLabelText(/Thêm sở thích/), "food");
    await user.click(screen.getByRole("button", { name: "Thêm" }));
    await user.click(screen.getByRole("button", { name: "Lưu thay đổi" }));

    expect(
      await screen.findByText("Enter a nonblank tag of at most 64 characters."),
    ).toBeInTheDocument();
    expect(screen.getByText("architecture")).toBeInTheDocument();
    expect(screen.getByText("food")).toBeInTheDocument();
    expect(screen.getByLabelText(/Thêm sở thích/)).toHaveFocus();
  });

  it("shows an access failure without exposing interests", async () => {
    server.use(
      http.get(`${BASE_URL}/accounts/me/interests`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:access-denied",
            title: "Account is not eligible for this operation",
            status: 403,
            detail: "Your account cannot perform this action.",
          },
          {
            status: 403,
            headers: { "Content-Type": "application/problem+json" },
          },
        ),
      ),
    );
    const { user } = renderAccount();

    await user.click(await screen.findByRole("tab", { name: "Sở thích" }));

    expect(
      await screen.findByText(/không thể xem hoặc chỉnh sửa sở thích/),
    ).toBeInTheDocument();
    expect(screen.queryByLabelText(/Thêm sở thích/)).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Lưu thay đổi" }),
    ).not.toBeInTheDocument();
  });

  it("retries a failed interests load", async () => {
    let attempts = 0;
    server.use(
      http.get(`${BASE_URL}/accounts/me/interests`, () => {
        attempts += 1;
        if (attempts === 1) {
          return HttpResponse.json(
            {
              type: "urn:tripmind:problem:internal-error",
              title: "Server error",
              status: 500,
              detail: "Try again.",
            },
            {
              status: 500,
              headers: { "Content-Type": "application/problem+json" },
            },
          );
        }
        return HttpResponse.json({ interestTags: ["architecture"] });
      }),
    );
    const { user } = renderAccount();

    await user.click(await screen.findByRole("tab", { name: "Sở thích" }));
    expect(
      await screen.findByText(/Không thể tải hoặc lưu sở thích/),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Thử lại" }));

    expect(await screen.findByText("architecture")).toBeInTheDocument();
  });

  it("validates blank, overlong, duplicate and over-limit tags", async () => {
    mockInterests([]);
    const { user } = renderAccount();

    await user.click(await screen.findByRole("tab", { name: "Sở thích" }));
    const input = screen.getByLabelText(/Thêm sở thích/);
    const addButton = screen.getByRole("button", { name: "Thêm" });

    await user.click(addButton);
    expect(
      await screen.findByText(/Nhập sở thích trước khi thêm/),
    ).toBeInTheDocument();

    await user.type(input, "x".repeat(65));
    await user.click(addButton);
    expect(
      await screen.findByText(/Sở thích tối đa 64 ký tự/),
    ).toBeInTheDocument();

    await user.clear(input);
    await user.type(input, "architecture");
    await user.click(addButton);
    expect(screen.getByText("architecture")).toBeInTheDocument();

    await user.type(input, " architecture ");
    await user.click(addButton);
    expect(
      await screen.findByText(/Sở thích này đã có trong danh sách/),
    ).toBeInTheDocument();
  });

  it("reports the 20-tag limit without removing existing tags", async () => {
    const tags = Array.from({ length: 20 }, (_, index) => `tag-${index}`);
    mockInterests(tags);
    const { user } = renderAccount();

    await user.click(await screen.findByRole("tab", { name: "Sở thích" }));
    expect(await screen.findByText("tag-0")).toBeInTheDocument();
    await user.type(screen.getByLabelText(/Thêm sở thích/), "architecture");
    await user.click(screen.getByRole("button", { name: "Thêm" }));

    expect(await screen.findAllByText(/tối đa 20 sở thích/)).not.toHaveLength(
      0,
    );
    expect(screen.getByText("tag-19")).toBeInTheDocument();
    expect(screen.queryByText("architecture")).not.toBeInTheDocument();
  });

  it("shows a retryable service failure when saving fails", async () => {
    server.use(
      http.get(`${BASE_URL}/accounts/me/interests`, () =>
        HttpResponse.json({ interestTags: [] }),
      ),
      http.put(`${BASE_URL}/accounts/me/interests`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:internal-error",
            title: "Server error",
            status: 500,
            detail: "Try again.",
          },
          {
            status: 500,
            headers: { "Content-Type": "application/problem+json" },
          },
        ),
      ),
    );
    const { user } = renderAccount();

    await user.click(await screen.findByRole("tab", { name: "Sở thích" }));
    await user.type(screen.getByLabelText(/Thêm sở thích/), "architecture");
    await user.click(screen.getByRole("button", { name: "Thêm" }));
    await user.click(screen.getByRole("button", { name: "Lưu thay đổi" }));

    expect(
      await screen.findByText(/Không thể tải hoặc lưu sở thích/),
    ).toBeInTheDocument();
    expect(screen.getByText("architecture")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Thử lại" })).toBeInTheDocument();
  });

  it("keeps edits made while a save is in flight", async () => {
    let releaseSave!: () => void;
    const saveGate = new Promise<void>((resolve) => {
      releaseSave = resolve;
    });
    let requestSeen!: () => void;
    const seen = new Promise<void>((resolve) => {
      requestSeen = resolve;
    });
    server.use(
      http.get(`${BASE_URL}/accounts/me/interests`, () =>
        HttpResponse.json({ interestTags: ["architecture"] }),
      ),
      http.put(`${BASE_URL}/accounts/me/interests`, async () => {
        requestSeen();
        await saveGate;
        return HttpResponse.json({
          interestTags: ["architecture", "street food"],
        });
      }),
    );
    const { user } = renderAccount();

    await user.click(await screen.findByRole("tab", { name: "Sở thích" }));
    expect(await screen.findByText("architecture")).toBeInTheDocument();
    await user.type(screen.getByLabelText(/Thêm sở thích/), "street food");
    await user.click(screen.getByRole("button", { name: "Thêm" }));
    await user.click(screen.getByRole("button", { name: "Lưu thay đổi" }));

    await seen;
    await user.type(screen.getByLabelText(/Thêm sở thích/), "coffee");
    await user.click(screen.getByRole("button", { name: "Thêm" }));
    expect(screen.getByText("coffee")).toBeInTheDocument();

    releaseSave();
    await waitFor(() => {
      expect(screen.queryByText(/Đã lưu sở thích/)).not.toBeInTheDocument();
    });
    expect(screen.getByText("street food")).toBeInTheDocument();
    expect(screen.getByText("coffee")).toBeInTheDocument();
    expect(screen.getByText(/Bạn có thay đổi chưa lưu/)).toBeInTheDocument();
  });

  it("preserves the draft when a save is rejected for access", async () => {
    server.use(
      http.get(`${BASE_URL}/accounts/me/interests`, () =>
        HttpResponse.json({ interestTags: ["architecture"] }),
      ),
      http.put(`${BASE_URL}/accounts/me/interests`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:access-denied",
            title: "Account is not eligible for this operation",
            status: 403,
            detail: "Your account cannot perform this action.",
          },
          {
            status: 403,
            headers: { "Content-Type": "application/problem+json" },
          },
        ),
      ),
    );
    const { user } = renderAccount();

    await user.click(await screen.findByRole("tab", { name: "Sở thích" }));
    expect(await screen.findByText("architecture")).toBeInTheDocument();
    await user.type(screen.getByLabelText(/Thêm sở thích/), "food");
    await user.click(screen.getByRole("button", { name: "Thêm" }));
    await user.click(screen.getByRole("button", { name: "Lưu thay đổi" }));

    expect(
      await screen.findByText(/không thể xem hoặc chỉnh sửa sở thích/),
    ).toBeInTheDocument();
    expect(screen.getByText("architecture")).toBeInTheDocument();
    expect(screen.getByText("food")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Thử lại" }),
    ).not.toBeInTheDocument();
  });
});
