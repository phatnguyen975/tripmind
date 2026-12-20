import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "@/shared/i18n";
import { MatchingConsentCard } from "./MatchingConsentCard";

function renderCard(
  consent: {
    optedIn: boolean;
    optedInAt: string | null;
    hasInterests: boolean;
  },
  handlers?: { onOptIn?: () => void; onOptOut?: () => void },
) {
  return render(
    <MemoryRouter>
      <LocaleProvider>
        <MatchingConsentCard
          consent={consent}
          isUpdating={false}
          updateError={null}
          onOptIn={handlers?.onOptIn ?? vi.fn()}
          onOptOut={handlers?.onOptOut ?? vi.fn()}
        />
      </LocaleProvider>
    </MemoryRouter>,
  );
}

describe("MatchingConsentCard", () => {
  it("disables Opt in and links to /account when hasInterests is false", () => {
    renderCard({ optedIn: false, optedInAt: null, hasInterests: false });
    expect(
      screen.getByRole("button", { name: "Tham gia tìm bạn đồng hành" }),
    ).toBeDisabled();
    expect(
      screen.getByRole("link", { name: "Cập nhật sở thích" }),
    ).toHaveAttribute("href", "/account");
  });

  it("calls onOptIn when opted out with interests", async () => {
    const user = userEvent.setup();
    const onOptIn = vi.fn();
    renderCard(
      { optedIn: false, optedInAt: null, hasInterests: true },
      { onOptIn },
    );
    await user.click(
      screen.getByRole("button", { name: "Tham gia tìm bạn đồng hành" }),
    );
    expect(onOptIn).toHaveBeenCalledTimes(1);
  });

  it("shows opted-in status and calls onOptOut", async () => {
    const user = userEvent.setup();
    const onOptOut = vi.fn();
    renderCard(
      {
        optedIn: true,
        optedInAt: "2026-12-19T02:00:00Z",
        hasInterests: true,
      },
      { onOptOut },
    );
    expect(screen.getByText("Đã tham gia")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Ngừng tham gia" }));
    expect(onOptOut).toHaveBeenCalledTimes(1);
  });
});
