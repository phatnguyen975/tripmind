import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { serveSession } from "../../tests/support/plans";
import { scheduleDetail, serveSchedule } from "../../tests/support/schedules";
import { server } from "../../tests/support/server";

const api = "http://127.0.0.1:8080";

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

  it("evaluates proposal, shows violations with Go to stop focus, and submits reviewed update", async () => {
    const user = userEvent.setup();
    serveSession("member");
    const base = {
      ...scheduleDetail(),
      revision: 4,
      mode: "manual" as const,
      sharedEdit: { revision: 4, state: "editable" as const },
    };
    serveSchedule(base);

    const stopId = base.itinerary[0].stops[0].stopId;
    let evalCount = 0;
    server.use(
      http.post(`${api}/schedules/:id/evaluation`, () => {
        evalCount += 1;
        if (evalCount === 1) {
          return HttpResponse.json({
            revision: 4,
            evaluatedAt: "2026-12-15T03:00:00Z",
            release: { version: "hcm-r1" },
            currentGroupBudgetVnd: 200000,
            participants: [
              {
                participantId: base.participants[0].participantId,
                displayName: base.participants[0].displayName,
                estimateVnd: 50000,
                complete: true,
                exceedsApplicableCap: false,
              },
            ],
            stops: [],
            totalVnd: 50000,
            violations: [
              {
                code: "rainRisk",
                message: "Mưa lớn ngoài trời",
                date: "2026-12-12",
                stopId,
              },
            ],
            warnings: [],
            reviewDigest: null,
          });
        }
        return HttpResponse.json({
          revision: 4,
          evaluatedAt: "2026-12-15T03:01:00Z",
          release: { version: "hcm-r1" },
          currentGroupBudgetVnd: 200000,
          participants: [
            {
              participantId: base.participants[0].participantId,
              displayName: base.participants[0].displayName,
              estimateVnd: 50000,
              complete: true,
              exceedsApplicableCap: false,
            },
          ],
          stops: [],
          totalVnd: 50000,
          violations: [],
          warnings: [
            {
              code: "holidayUnverified",
              message: "Giờ lễ chưa xác minh",
              date: "2026-12-12",
              civilDate: null,
              stopId: null,
            },
          ],
          reviewDigest: "r1.valid-digest",
        });
      }),
      http.patch(`${api}/schedules/:id`, () =>
        HttpResponse.json({
          ...base,
          revision: 5,
          sharedEdit: { revision: 5, state: "editable" },
        }),
      ),
    );

    renderEdit();
    await main().findByRole("heading", { level: 1, name: /12 thg 12, 2026/ });

    // First evaluation returns blocking violation with Go to stop
    await user.click(
      main().getByRole("button", { name: /Kiểm tra và xem lại/ }),
    );
    expect(await screen.findByText("Mưa lớn ngoài trời")).toBeVisible();
    await user.click(screen.getByRole("button", { name: /Đi tới điểm dừng/ }));

    // Second evaluation succeeds and opens Review Changes modal
    await user.click(
      main().getByRole("button", { name: /Kiểm tra và xem lại/ }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: /Xem lại thay đổi/,
    });
    expect(within(dialog).getByText("Giờ lễ chưa xác minh")).toBeVisible();

    await user.click(
      within(dialog).getByRole("button", {
        name: /Cập nhật lịch trình nhóm/,
      }),
    );

    expect(
      await main().findByText(/Đã cập nhật lịch trình nhóm/),
    ).toBeVisible();
  });

  it("handles 409 review-required by showing revised total and requiring re-confirmation", async () => {
    const user = userEvent.setup();
    serveSession("member");
    const base = {
      ...scheduleDetail(),
      revision: 4,
      mode: "manual" as const,
      sharedEdit: { revision: 4, state: "editable" as const },
    };
    serveSchedule(base);

    let patchCount = 0;
    server.use(
      http.post(`${api}/schedules/:id/evaluation`, () =>
        HttpResponse.json({
          revision: 4,
          evaluatedAt: "2026-12-15T03:00:00Z",
          release: { version: "hcm-r1" },
          currentGroupBudgetVnd: 200000,
          participants: [],
          stops: [],
          totalVnd: 50000,
          violations: [],
          warnings: [],
          reviewDigest: "r1.old-digest",
        }),
      ),
      http.patch(`${api}/schedules/:id`, () => {
        patchCount += 1;
        if (patchCount === 1) {
          return HttpResponse.json(
            {
              type: "urn:tripmind:problem:shared-schedule-review-required",
              title: "Review updated estimate",
              status: 409,
              detail: "Estimate changed.",
              evaluation: {
                revision: 4,
                evaluatedAt: "2026-12-15T03:01:00Z",
                release: { version: "hcm-r1" },
                currentGroupBudgetVnd: 200000,
                participants: [],
                stops: [],
                totalVnd: 75000,
                violations: [],
                warnings: [],
                reviewDigest: "r1.new-digest",
              },
            },
            { status: 409 },
          );
        }
        return HttpResponse.json({
          ...base,
          revision: 5,
          sharedEdit: { revision: 5, state: "editable" },
        });
      }),
    );

    renderEdit();
    await main().findByRole("heading", { level: 1, name: /12 thg 12, 2026/ });
    await user.click(
      main().getByRole("button", { name: /Kiểm tra và xem lại/ }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: /Xem lại thay đổi/,
    });
    await user.click(
      within(dialog).getByRole("button", {
        name: /Cập nhật lịch trình nhóm/,
      }),
    );

    // Revised estimate notice appears in modal
    expect(
      await within(dialog).findByText(/Tổng mới:\s*75\.000/),
    ).toBeVisible();
    await user.click(
      within(dialog).getByRole("button", {
        name: /Cập nhật lịch trình nhóm/,
      }),
    );
    expect(
      await main().findByText(/Đã cập nhật lịch trình nhóm/),
    ).toBeVisible();
  });

  it("handles 409 revision-stale by fetching latest schedule and showing day-by-day comparison", async () => {
    const user = userEvent.setup();
    serveSession("member");
    const base = {
      ...scheduleDetail(),
      revision: 4,
      mode: "manual" as const,
      sharedEdit: { revision: 4, state: "editable" as const },
    };
    const latest = {
      ...base,
      revision: 5,
      sharedEdit: { revision: 5, state: "editable" as const },
    };

    let getCount = 0;
    server.use(
      http.get(`${api}/schedules/:id`, () => {
        getCount += 1;
        return HttpResponse.json(getCount === 1 ? base : latest);
      }),
      http.post(`${api}/schedules/:id/evaluation`, () =>
        HttpResponse.json({
          revision: 4,
          evaluatedAt: "2026-12-15T03:00:00Z",
          release: { version: "hcm-r1" },
          currentGroupBudgetVnd: 200000,
          participants: [],
          stops: [],
          totalVnd: 50000,
          violations: [],
          warnings: [],
          reviewDigest: "r1.digest",
        }),
      ),
      http.patch(`${api}/schedules/:id`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:shared-schedule-revision-stale",
            title: "This itinerary changed",
            status: 409,
            detail: "Open the latest itinerary.",
          },
          { status: 409 },
        ),
      ),
    );

    renderEdit();
    await main().findByRole("heading", { level: 1, name: /12 thg 12, 2026/ });
    await user.click(
      main().getByRole("button", { name: /Kiểm tra và xem lại/ }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: /Xem lại thay đổi/,
    });
    await user.click(
      within(dialog).getByRole("button", {
        name: /Cập nhật lịch trình nhóm/,
      }),
    );

    expect(
      await main().findByRole("heading", {
        name: /Lịch trình đã được cập nhật bởi thành viên khác/,
      }),
    ).toBeVisible();
    expect(main().getByText(/Lịch trình đã lưu mới nhất/)).toBeVisible();
    expect(main().getByText(/Thay đổi bạn vừa thử/)).toBeVisible();

    await user.click(
      main().getByRole("button", { name: /Bắt đầu từ bản mới nhất/ }),
    );
    expect(
      main().getByText(/Đang giữ bảng đối chiếu để bạn áp dụng lại thủ công/),
    ).toBeVisible();
  });

  it("handles lost PATCH response by requiring refresh before resubmitting", async () => {
    const user = userEvent.setup();
    serveSession("member");
    const base = {
      ...scheduleDetail(),
      revision: 4,
      mode: "manual" as const,
      sharedEdit: { revision: 4, state: "editable" as const },
    };
    serveSchedule(base);

    server.use(
      http.post(`${api}/schedules/:id/evaluation`, () =>
        HttpResponse.json({
          revision: 4,
          evaluatedAt: "2026-12-15T03:00:00Z",
          release: { version: "hcm-r1" },
          currentGroupBudgetVnd: 200000,
          participants: [],
          stops: [],
          totalVnd: 50000,
          violations: [],
          warnings: [],
          reviewDigest: "r1.digest",
        }),
      ),
      http.patch(`${api}/schedules/:id`, () => HttpResponse.error()),
    );

    renderEdit();
    await main().findByRole("heading", { level: 1, name: /12 thg 12, 2026/ });
    await user.click(
      main().getByRole("button", { name: /Kiểm tra và xem lại/ }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: /Xem lại thay đổi/,
    });
    await user.click(
      within(dialog).getByRole("button", {
        name: /Cập nhật lịch trình nhóm/,
      }),
    );

    expect(
      await main().findByRole("button", {
        name: /Làm mới lịch trình mới nhất/,
      }),
    ).toBeVisible();
  });
});
