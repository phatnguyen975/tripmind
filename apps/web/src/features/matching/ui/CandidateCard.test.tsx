import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "@/shared/i18n";
import type { MatchingCandidate } from "../api/matchingSchemas";
import { CandidateCard } from "./CandidateCard";

const candidate: MatchingCandidate = {
  memberId: "9c1e5b7a-3d2f-4a8e-8b6c-1d2e3f4a5b6c",
  displayName: "Minh",
  avatarUrl: null,
  email: "minh@example.com",
  interestTags: ["museums", "coffee"],
  matchScore: 84,
};

describe("CandidateCard", () => {
  it("renders display name, numeric percentage chip, and action buttons", async () => {
    const user = userEvent.setup();
    const onViewProfile = vi.fn();
    const onBlock = vi.fn();
    const onReport = vi.fn();

    render(
      <LocaleProvider>
        <CandidateCard
          candidate={candidate}
          onViewProfile={onViewProfile}
          onBlock={onBlock}
          onReport={onReport}
        />
      </LocaleProvider>,
    );

    expect(screen.getByText("Minh")).toBeInTheDocument();
    expect(screen.getByText("84% phù hợp")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Xem hồ sơ" }));
    expect(onViewProfile).toHaveBeenCalledTimes(1);

    await user.click(screen.getByRole("button", { name: "Chặn" }));
    expect(onBlock).toHaveBeenCalledTimes(1);

    await user.click(screen.getByRole("button", { name: "Báo cáo" }));
    expect(onReport).toHaveBeenCalledTimes(1);
  });
});
