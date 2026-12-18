import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { serveSession } from "../../tests/support/plans";
import { scheduleDetail, serveSchedule } from "../../tests/support/schedules";

const scheduleId = "9d2f4b6a-1c3e-4a5b-8d7f-000000000001";

function renderEdit(path = `/schedules/${scheduleId}/edit`) {
  localStorage.clear();
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const main = () => within(screen.getByRole("main"));

describe("Shared schedule edit page", () => {
  it("hydrates the editor from the accepted schedule and supports local stop edits", async () => {
    const user = userEvent.setup();
    serveSession("member");
    serveSchedule({
      ...scheduleDetail(),
      revision: 4,
      mode: "manual",
      sharedEdit: { revision: 4, state: "editable" },
    });
    renderEdit();

    const heading = await main().findByRole("heading", {
      level: 1,
      name: /12 thg 12, 2026/,
    });
    expect(heading).toBeVisible();
    expect(screen.getByText("Nhóm Saigon Weekend")).toBeVisible();

    // Remove all stops to verify empty-itinerary add action appears
    const removeButtons = main().getAllByRole("button", {
      name: /Xóa điểm dừng/,
    });
    for (const btn of removeButtons) {
      await user.click(btn);
    }
    expect(
      main().getByText("Chưa có điểm dừng nào trong lịch trình."),
    ).toBeVisible();
    expect(
      main().getAllByRole("button", { name: /Thêm điểm dừng/ }).length,
    ).toBeGreaterThan(0);
  });

  it("prompts for confirmation when leaving with unsaved changes", async () => {
    const user = userEvent.setup();
    serveSession("member");
    serveSchedule({
      ...scheduleDetail(),
      revision: 4,
      mode: "manual",
      sharedEdit: { revision: 4, state: "editable" },
    });
    renderEdit();

    await main().findByRole("heading", {
      level: 1,
      name: /12 thg 12, 2026/,
    });

    const removeButtons = main().getAllByRole("button", {
      name: /Xóa điểm dừng/,
    });
    await user.click(removeButtons[0]);

    const backLink = main().getByRole("link", {
      name: /Quay lại lịch trình/,
    });
    await user.click(backLink);

    const dialog = screen.getByRole("alertdialog");
    expect(dialog).toBeVisible();
    await user.click(within(dialog).getByRole("button", { name: /Ở lại/ }));
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });

  it("renders read-only explanation when schedule is past-date or individual", async () => {
    serveSession("member");
    serveSchedule({
      ...scheduleDetail(),
      revision: 2,
      sharedEdit: { revision: 2, state: "tripDatePast" },
    });
    renderEdit();

    await main().findByRole("heading", {
      level: 1,
      name: /12 thg 12, 2026/,
    });
    expect(
      screen.getByText(
        "Ngày bắt đầu chuyến đi đã qua nên lịch trình chỉ để xem.",
      ),
    ).toBeVisible();
    expect(main().queryByRole("button", { name: /Xóa điểm dừng/ })).toBeNull();
  });
});
