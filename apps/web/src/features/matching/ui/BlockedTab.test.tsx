import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { HttpClient } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { BlockedTab } from "./BlockedTab";

const blockedMember = {
  memberId: "9c1e5b7a-3d2f-4a8e-8b6c-1d2e3f4a5b6c",
  displayName: "Minh",
  avatarUrl: null,
  blockedAt: "2026-12-19T02:15:00Z",
};

describe("BlockedTab", () => {
  it("lists outgoing blocks and calls DELETE on unblock", async () => {
    const user = userEvent.setup();
    const request = vi
      .fn()
      .mockResolvedValueOnce({ items: [blockedMember], nextCursor: null })
      .mockResolvedValueOnce(undefined)
      .mockResolvedValueOnce({ items: [], nextCursor: null });

    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    const onUnblocked = vi.fn();

    render(
      <QueryClientProvider client={queryClient}>
        <LocaleProvider>
          <BlockedTab
            accountId="acc-1"
            client={{ request } as unknown as HttpClient}
            onUnblocked={onUnblocked}
          />
        </LocaleProvider>
      </QueryClientProvider>,
    );

    expect(await screen.findByText("Minh")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Bỏ chặn" }));

    expect(request).toHaveBeenCalledWith(
      `/matching/blocks/${blockedMember.memberId}`,
      {
        method: "DELETE",
        auth: true,
        headers: { "Accept-Language": "vi" },
      },
    );
    expect(onUnblocked).toHaveBeenCalledWith(blockedMember);
  });
});
