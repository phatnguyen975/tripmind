import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "@/shared/i18n";
import type { MatchingCandidate } from "../api/matchingSchemas";
import { ReportMemberDialog } from "./ReportMemberDialog";

const candidate: MatchingCandidate = {
  memberId: "9c1e5b7a-3d2f-4a8e-8b6c-1d2e3f4a5b6c",
  displayName: "Minh",
  avatarUrl: null,
  email: "minh@example.com",
  interestTags: ["museums"],
  matchScore: 84,
};

describe("ReportMemberDialog", () => {
  it("shows inline role=alert for blank reason and does not submit", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();

    render(
      <LocaleProvider>
        <ReportMemberDialog
          candidate={candidate}
          isSubmitting={false}
          submitError={null}
          onSubmit={onSubmit}
          onClose={vi.fn()}
        />
      </LocaleProvider>,
    );

    await user.click(screen.getByRole("button", { name: "Gửi báo cáo" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Vui lòng nhập lý do báo cáo.",
    );
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it("preserves draft text and idempotency key on network retry", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();

    const { rerender } = render(
      <LocaleProvider>
        <ReportMemberDialog
          candidate={candidate}
          isSubmitting={false}
          submitError={null}
          onSubmit={onSubmit}
          onClose={vi.fn()}
        />
      </LocaleProvider>,
    );

    await user.type(
      screen.getByLabelText("Lý do báo cáo"),
      "Fake profile impersonation",
    );
    await user.click(screen.getByRole("button", { name: "Gửi báo cáo" }));

    expect(onSubmit).toHaveBeenCalledTimes(1);
    const firstKey = onSubmit.mock.calls[0]![0].idempotencyKey;

    rerender(
      <LocaleProvider>
        <ReportMemberDialog
          candidate={candidate}
          isSubmitting={false}
          submitError={{ kind: "network" }}
          onSubmit={onSubmit}
          onClose={vi.fn()}
        />
      </LocaleProvider>,
    );

    expect(screen.getByLabelText("Lý do báo cáo")).toHaveValue(
      "Fake profile impersonation",
    );
    await user.click(
      screen.getByRole("button", { name: "Thử lại gửi báo cáo" }),
    );
    expect(onSubmit).toHaveBeenCalledTimes(2);
    expect(onSubmit.mock.calls[1]![0].idempotencyKey).toBe(firstKey);
  });
});
