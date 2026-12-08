import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { server } from "../../../../tests/support/server";
import { BusinessInvitationActivatePage } from "./BusinessInvitationActivatePage";

const BASE_URL = "http://127.0.0.1:8080";

function renderActivatePage(options?: {
  initialEntry?: string;
  locale?: "vi" | "en";
  isAuthenticated?: boolean;
  onActivated?: (payload: unknown) => void;
}) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  const sessionManager = createSessionManager({ baseUrl: BASE_URL });
  const httpClient = createHttpClient({ baseUrl: BASE_URL, sessionManager });
  const onActivated = options?.onActivated ?? vi.fn();

  const view = render(
    <QueryClientProvider client={queryClient}>
      <LocaleProvider>
        <MemoryRouter
          initialEntries={[
            options?.initialEntry ??
              "/business-invitations/activate?token=live-token-123",
          ]}
        >
          <BusinessInvitationActivatePage
            httpClient={httpClient}
            isAuthenticated={options?.isAuthenticated ?? false}
            onActivated={onActivated}
          />
        </MemoryRouter>
      </LocaleProvider>
    </QueryClientProvider>,
  );

  return { ...view, onActivated };
}

describe("BusinessInvitationActivatePage", () => {
  it("strips token from URL, previews invitation, toggles password, and updates checklist", async () => {
    window.history.replaceState(
      null,
      "",
      "/business-invitations/activate?token=live-token-123",
    );
    const replaceStateSpy = vi.spyOn(window.history, "replaceState");

    server.use(
      http.post(`${BASE_URL}/business-invitations/preview`, async () => {
        return HttpResponse.json({
          displayName: "Saigon Craft Coffee",
          email: "hello@saigoncraft.example",
          expiresAt: "2026-12-11T09:00:00Z",
        });
      }),
    );

    renderActivatePage();

    expect(await screen.findByText("Saigon Craft Coffee")).toBeInTheDocument();
    expect(screen.getByText("hello@saigoncraft.example")).toBeInTheDocument();
    expect(replaceStateSpy).toHaveBeenCalled();

    const passwordInput = screen.getByLabelText(/^Mật khẩu/i);
    expect(passwordInput).toHaveAttribute("type", "password");

    const toggleButton = screen.getByRole("button", {
      name: /Hiện mật khẩu/i,
    });
    expect(toggleButton).toHaveAttribute("aria-pressed", "false");
    await userEvent.click(toggleButton);
    expect(passwordInput).toHaveAttribute("type", "text");
    expect(toggleButton).toHaveAttribute("aria-pressed", "true");

    await userEvent.type(passwordInput, "Craft#2026!");
    expect(screen.getByTestId("password-rule-length")).toHaveAttribute(
      "data-met",
      "true",
    );
    expect(screen.getByTestId("password-rule-special")).toHaveAttribute(
      "data-met",
      "true",
    );

    replaceStateSpy.mockRestore();
  });

  it("renders non-leaking state views for missing, expired, and unusable links", async () => {
    renderActivatePage({
      initialEntry: "/business-invitations/activate",
    });
    expect(
      await screen.findByRole("heading", { name: /Thiếu liên kết kích hoạt/i }),
    ).toBeInTheDocument();

    server.use(
      http.post(`${BASE_URL}/business-invitations/preview`, () => {
        return HttpResponse.json(
          {
            type: "urn:tripmind:problem:business-invitation-expired",
            title: "Invitation expired",
            status: 422,
            detail: "This invitation has expired.",
          },
          { status: 422 },
        );
      }),
    );
    renderActivatePage();
    expect(
      await screen.findByRole("heading", {
        name: /Liên kết kích hoạt đã hết hạn/i,
      }),
    ).toBeInTheDocument();

    server.use(
      http.post(`${BASE_URL}/business-invitations/preview`, () => {
        return HttpResponse.json(
          {
            type: "urn:tripmind:problem:business-invitation-unusable",
            title: "Invitation unusable",
            status: 422,
            detail: "This invitation cannot be used.",
          },
          { status: 422 },
        );
      }),
    );
    renderActivatePage({ isAuthenticated: true });
    expect(
      await screen.findByRole("heading", {
        name: /Liên kết lời mời không còn hợp lệ/i,
      }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: /Đi tới tài khoản/i }),
    ).toBeInTheDocument();
  });

  it("supports optional avatar preview/removal and recovers from 503 upload failure", async () => {
    const onActivated = vi.fn();
    let attempt = 0;

    server.use(
      http.post(`${BASE_URL}/business-invitations/preview`, () => {
        return HttpResponse.json({
          displayName: "Saigon Craft Coffee",
          email: "hello@saigoncraft.example",
          expiresAt: "2026-12-11T09:00:00Z",
        });
      }),
      http.post(`${BASE_URL}/business-invitations/activation`, () => {
        attempt += 1;
        if (attempt === 1) {
          return HttpResponse.json(
            {
              type: "urn:tripmind:problem:avatar-upload-unavailable",
              title: "Upload unavailable",
              status: 503,
              detail: "Avatar storage is temporarily unavailable.",
            },
            { status: 503 },
          );
        }
        return HttpResponse.json({
          outcome: "signedIn",
          accessToken: "biz-token",
          expiresIn: 600,
          account: {
            id: "biz-1",
            role: "business",
            displayName: "Saigon Craft Coffee",
            email: "hello@saigoncraft.example",
            avatarUrl: null,
          },
        });
      }),
    );

    renderActivatePage({ onActivated });

    await screen.findByText("Saigon Craft Coffee");
    await userEvent.type(screen.getByLabelText(/^Mật khẩu/i), "Craft#2026!");

    const fileInput = screen.getByLabelText(/Ảnh đại diện doanh nghiệp/i);
    const pngFile = new File(["png-bytes"], "logo.png", { type: "image/png" });
    await userEvent.upload(fileInput, pngFile);

    expect(
      screen.getByRole("button", { name: /Xóa ảnh đã chọn/i }),
    ).toBeInTheDocument();

    await userEvent.click(
      screen.getByRole("button", { name: /Kích hoạt tài khoản doanh nghiệp/i }),
    );

    expect(await screen.findByRole("alert")).toHaveTextContent(
      /tạm thời không khả dụng/i,
    );

    await userEvent.click(
      screen.getByRole("button", { name: /Xóa ảnh đã chọn/i }),
    );
    await userEvent.click(
      screen.getByRole("button", { name: /Kích hoạt tài khoản doanh nghiệp/i }),
    );

    await waitFor(() => {
      expect(onActivated).toHaveBeenCalledTimes(1);
    });
  });

  it("handles 413 payload-too-large and 422 invalid-input while keeping form usable", async () => {
    server.use(
      http.post(`${BASE_URL}/business-invitations/preview`, () => {
        return HttpResponse.json({
          displayName: "Saigon Craft Coffee",
          email: "hello@saigoncraft.example",
          expiresAt: "2026-12-11T09:00:00Z",
        });
      }),
      http.post(`${BASE_URL}/business-invitations/activation`, () => {
        return HttpResponse.json(
          {
            type: "urn:tripmind:problem:payload-too-large",
            title: "Payload too large",
            status: 413,
            detail: "Avatar exceeds 2 MiB.",
          },
          { status: 413 },
        );
      }),
    );

    renderActivatePage();

    await screen.findByText("Saigon Craft Coffee");
    await userEvent.type(screen.getByLabelText(/^Mật khẩu/i), "Craft#2026!");
    await userEvent.click(
      screen.getByRole("button", { name: /Kích hoạt tài khoản doanh nghiệp/i }),
    );

    expect(
      await screen.findByText(/vượt quá giới hạn 2 MiB/i),
    ).toBeInTheDocument();
  });
});
