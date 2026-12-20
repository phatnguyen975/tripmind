import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "@/shared/i18n";
import { MatchingTabs } from "./MatchingTabs";

describe("MatchingTabs", () => {
  it("supports ArrowRight, ArrowLeft, Home, and End keyboard navigation", async () => {
    const user = userEvent.setup();
    const onSelectTab = vi.fn();
    render(
      <LocaleProvider>
        <MatchingTabs activeTab="candidates" onSelectTab={onSelectTab} />
      </LocaleProvider>,
    );

    const candidatesTab = screen.getByRole("tab", { name: "Ứng viên phù hợp" });
    candidatesTab.focus();
    await user.keyboard("{ArrowRight}");
    expect(onSelectTab).toHaveBeenCalledWith("blocked");

    await user.keyboard("{Home}");
    expect(onSelectTab).toHaveBeenCalledWith("candidates");

    await user.keyboard("{End}");
    expect(onSelectTab).toHaveBeenCalledWith("blocked");

    await user.keyboard("{ArrowLeft}");
    expect(onSelectTab).toHaveBeenCalledWith("candidates");
  });
});
