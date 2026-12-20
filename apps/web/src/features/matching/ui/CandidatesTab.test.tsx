import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { ApiError, type HttpClient } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { CandidatesTab } from "./CandidatesTab";

const candidate1 = {
  memberId: "9c1e5b7a-3d2f-4a8e-8b6c-1d2e3f4a5b6c",
  displayName: "Minh",
  avatarUrl: null,
  email: "minh@example.com",
  interestTags: ["museums", "coffee"],
  matchScore: 84,
};

const candidate2 = {
  memberId: "2b4d6f8a-1c3e-4a5b-9d7f-8e0a1b2c3d4e",
  displayName: "An",
  avatarUrl: null,
  email: "an@example.com",
  interestTags: ["architecture"],
  matchScore: 67,
};

function renderCandidatesTab(request: ReturnType<typeof vi.fn>) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const client = { request } as unknown as HttpClient;
  return render(
    <QueryClientProvider client={queryClient}>
      <LocaleProvider>
        <CandidatesTab
          accountId="acc-1"
          client={client}
          onRequestBlock={vi.fn()}
          onRequestReport={vi.fn()}
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

describe("CandidatesTab", () => {
  it("shows zero cards and retry banner on initial 503 matching-unavailable", async () => {
    const request = vi.fn().mockRejectedValueOnce(
      new ApiError({
        type: "urn:tripmind:problem:matching-unavailable",
        title: "Unavailable",
        status: 503,
        detail: "Scoring unavailable",
      }),
    );
    renderCandidatesTab(request);

    expect(
      await screen.findByText(/Tạm thời không thể tính điểm phù hợp/),
    ).toBeInTheDocument();
    expect(screen.queryByText("Minh")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Thử lại" })).toBeInTheDocument();
  });

  it("preserves prior pages when load more returns 503", async () => {
    const user = userEvent.setup();
    const request = vi
      .fn()
      .mockResolvedValueOnce({ items: [candidate1], nextCursor: "page-2" })
      .mockRejectedValueOnce(
        new ApiError({
          type: "urn:tripmind:problem:matching-unavailable",
          title: "Unavailable",
          status: 503,
          detail: "Scoring unavailable",
        }),
      );
    renderCandidatesTab(request);

    expect(await screen.findByText("Minh")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Tải thêm" }));

    expect(
      await screen.findByText(/Các ứng viên đã tải vẫn được giữ nguyên/),
    ).toBeInTheDocument();
    expect(screen.getByText("Minh")).toBeInTheDocument();
  });

  it("opens profile modal with mailto link and interest tags", async () => {
    const user = userEvent.setup();
    const request = vi.fn().mockResolvedValueOnce({
      items: [candidate1, candidate2],
      nextCursor: null,
    });
    renderCandidatesTab(request);

    await screen.findByText("Minh");
    const viewButtons = screen.getAllByRole("button", { name: "Xem hồ sơ" });
    await user.click(viewButtons[0]!);

    await waitFor(() => {
      expect(
        screen.getByRole("link", { name: "minh@example.com" }),
      ).toHaveAttribute("href", "mailto:minh@example.com");
    });
    expect(screen.getByText("museums")).toBeInTheDocument();
    expect(screen.getByText("coffee")).toBeInTheDocument();
  });
});
