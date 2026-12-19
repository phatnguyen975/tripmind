import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { beforeAll, describe, expect, it, vi } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { api, problem, serveSession } from "../../tests/support/plans";
import {
  cathedralStopId,
  itineraryRevisitingCathedral,
  lateStopId,
  scheduleDetail,
} from "../../tests/support/schedules";
import { server } from "../../tests/support/server";
import { individualManualReport } from "../../tests/support/stopFeedbackFixtures";

// jsdom has no modal dialog.
beforeAll(() => {
  if (!HTMLDialogElement.prototype.showModal) {
    HTMLDialogElement.prototype.showModal = function showModal() {
      this.setAttribute("open", "");
    };
  }
  if (!HTMLDialogElement.prototype.close) {
    HTMLDialogElement.prototype.close = function close() {
      this.removeAttribute("open");
    };
  }
});

const scheduleId = "9d2f4b6a-1c3e-4a5b-8d7f-000000000001";
const wharfStopId = "8d0f2b4c-6e8a-4c0d-9f3b-5a7c9e1f3b46";
const cathedral = "Nhà thờ Đức Bà Sài Gòn";
const wharf = "Bến Nhà Rồng";
const success = "Đã ghi nhận báo cáo điểm dừng.";

type Submission = { revision: number; stopId: string; reason: string };
type Report = Record<string, unknown> & {
  revision: number;
  reason: string;
  stop: Record<string, unknown> & { stopId: string };
};

/** A report of the member's own on a stop of the served schedule. */
function report({ revision, stopId, reason }: Submission, index = 1): Report {
  const place = {
    [cathedralStopId]: cathedral,
    [wharfStopId]: wharf,
    [lateStopId]: "Chợ Bến Thành",
  }[stopId]!;
  return {
    ...individualManualReport,
    reportId: `8e1c4a90-2d3f-4b7a-9c5e-${String(index).padStart(12, "0")}`,
    scheduleId,
    revision,
    stop: {
      ...individualManualReport.stop,
      stopId,
      place: { ...individualManualReport.stop.place, nameVi: place },
    },
    reason,
  };
}

const withoutStop = (stopId: string, revision: number) => {
  const detail = scheduleDetail({ revision });
  return {
    ...detail,
    itinerary: detail.itinerary.map((day) => ({
      ...day,
      stops: day.stops.filter((stop) => stop.stopId !== stopId),
    })),
  };
};

/**
 * The saved schedule and its reports as the server holds them. A test changes
 * `schedule`, `stored` or `submit` to decide what the next request finds.
 */
function serveWorld() {
  const world = {
    revision: 1,
    schedule: (): Response =>
      HttpResponse.json(scheduleDetail({ revision: world.revision })),
    stored: [] as Report[],
    scheduleReads: 0,
    posts: [] as Submission[],
    submit: (body: Submission): Response | Promise<Response> => {
      const created = report(body, world.stored.length + 1);
      world.stored.push(created);
      return HttpResponse.json(created, { status: 201 });
    },
  };
  server.use(
    http.get(`${api}/schedules/:id`, () => {
      world.scheduleReads += 1;
      return world.schedule();
    }),
    http.get(`${api}/schedules/:id/stop-reports`, ({ request }) => {
      const revision = new URL(request.url).searchParams.get("revision");
      const items = world.stored
        .filter((item) => !revision || item.revision === Number(revision))
        .map((item) => ({
          ...item,
          isCurrentRevision: item.revision === world.revision,
        }));
      return HttpResponse.json({ items, nextCursor: null });
    }),
    http.post(`${api}/schedules/:id/stop-reports`, async ({ request }) => {
      const body = (await request.json()) as Submission;
      world.posts.push(body);
      return world.submit(body);
    }),
  );
  return world;
}

function open(locale: "vi" | "en" = "vi") {
  serveSession("member");
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
  render(
    <MemoryRouter initialEntries={[`/schedules/${scheduleId}`]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
  return userEvent.setup();
}

type User = ReturnType<typeof userEvent.setup>;

const reportButton = (place: string) =>
  screen.findByRole("button", { name: `Báo cáo ${place}` });

async function openModal(user: User, place = cathedral) {
  await user.click(await reportButton(place));
  return within(await screen.findByRole("dialog"));
}

const radio = (modal: ReturnType<typeof within>, label: string) =>
  modal.getByRole("radio", { name: new RegExp(`^${label}`) });

const submitButton = (modal: ReturnType<typeof within>) =>
  modal.getByRole("button", { name: "Gửi báo cáo" });

async function send(user: User, place = cathedral, reason = "Đã đóng cửa") {
  const modal = await openModal(user, place);
  await user.click(radio(modal, reason));
  await user.click(submitButton(modal));
  return modal;
}

const card = async (place: string) =>
  (await reportButton(place)).closest("li")!;

const section = async () =>
  within(
    (
      await screen.findByRole("heading", {
        name: "Báo cáo trên lịch trình này",
      })
    ).closest("section")!,
  );

const closed = () =>
  vi.waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

describe("the Report button and its modal", () => {
  it("is on every stop card, named with its place", async () => {
    serveWorld();
    open();

    for (const place of [cathedral, wharf, "Chợ Bến Thành"]) {
      expect(await reportButton(place)).toHaveTextContent("Báo cáo");
    }
  });

  it("tells apart two visits to one place by when they start", async () => {
    const world = serveWorld();
    world.schedule = () =>
      HttpResponse.json(
        scheduleDetail({ itinerary: itineraryRevisitingCathedral() }),
      );
    const user = open();
    const again = `${cathedral} (23:30 13 thg 12, 2026)`;

    expect(
      await reportButton(`${cathedral} (09:00 12 thg 12, 2026)`),
    ).toBeVisible();
    // A place visited once keeps its plain name.
    expect(await reportButton(wharf)).toBeVisible();
    await openModal(user, again);
    expect(screen.getByRole("dialog")).toHaveAccessibleName(
      `Báo cáo điểm dừng: ${again}`,
    );
  });

  it("opens titled with the place, with focus inside and no reason chosen", async () => {
    serveWorld();
    const user = open();
    const modal = await openModal(user, wharf);

    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveAttribute("id", "report-dialog");
    expect(dialog).toHaveAccessibleName(`Báo cáo điểm dừng: ${wharf}`);
    expect(dialog).toContainElement(document.activeElement as HTMLElement);
    const reasons = modal.getAllByRole("radio");
    expect(reasons).toHaveLength(4);
    for (const reason of reasons) expect(reason).not.toBeChecked();
    expect(radio(modal, "Sai giá")).toHaveAccessibleDescription(
      "Giá thực tế tại điểm dừng khác với mức giá đã kiểm chứng.",
    );
    expect(submitButton(modal)).toBeDisabled();

    await user.click(radio(modal, "Sai giá"));
    expect(submitButton(modal)).toBeEnabled();
  });

  it("uses English labels and place names", async () => {
    serveWorld();
    const user = open("en");
    await user.click(
      await screen.findByRole("button", {
        name: "Report Saigon Notre-Dame Cathedral Basilica",
      }),
    );
    const dialog = await screen.findByRole("dialog");

    expect(dialog).toHaveAccessibleName(
      "Report scheduled stop: Saigon Notre-Dame Cathedral Basilica",
    );
    const modal = within(dialog);
    for (const label of ["Closed", "Wrong price", "Too far away", "Poor fit"]) {
      expect(radio(modal, label)).toBeEnabled();
    }
    expect(modal.getByRole("button", { name: "Submit report" })).toBeDisabled();
    expect(modal.getByRole("button", { name: "Cancel" })).toBeEnabled();
  });

  it("disables only the reasons already reported on that stop", async () => {
    const world = serveWorld();
    world.revision = 2;
    world.stored = [
      report({ revision: 2, stopId: cathedralStopId, reason: "closed" }, 1),
      report({ revision: 2, stopId: wharfStopId, reason: "too_far" }, 2),
      report({ revision: 1, stopId: cathedralStopId, reason: "poor_fit" }, 3),
    ];
    const user = open();
    expect(
      await within(await card(cathedral)).findByText("Đã báo cáo: Đã đóng cửa"),
    ).toBeVisible();
    const modal = await openModal(user);

    const reported = modal.getByRole("radio", {
      name: "Đã đóng cửa Đã báo cáo",
    });
    expect(reported).toBeDisabled();
    for (const label of ["Sai giá", "Quá xa", "Không phù hợp"]) {
      expect(radio(modal, label)).toBeEnabled();
      expect(radio(modal, label)).not.toHaveAccessibleName(/Đã báo cáo/);
    }
  });
});

describe("submitting a report", () => {
  it.each([
    ["closed", "Đã đóng cửa"],
    ["wrong_price", "Sai giá"],
    ["too_far", "Quá xa"],
    ["poor_fit", "Không phù hợp"],
  ])("records %s and shows it", async (reason, label) => {
    const world = serveWorld();
    const user = open();
    const reports = await section();

    await send(user, wharf, label);
    await closed();

    expect(world.posts).toEqual([{ revision: 1, stopId: wharfStopId, reason }]);
    expect(await reportButton(wharf)).toHaveFocus();
    const banner = await screen.findByText(success);
    expect(banner.closest("[aria-live='polite']")).not.toBeNull();
    expect(
      await within(await card(wharf)).findByText(`Đã báo cáo: ${label}`),
    ).toBeVisible();
    const item = await reports.findByRole("listitem");
    expect(within(item).getByText(label)).toBeVisible();
    expect(world.scheduleReads).toBe(1);
  });

  it("is sent once, and nothing closes the modal while it is pending", async () => {
    const world = serveWorld();
    let release!: () => void;
    const held = new Promise<void>((resolve) => (release = resolve));
    world.submit = async (body) => {
      await held;
      return HttpResponse.json(report(body), { status: 201 });
    };
    const user = open();
    const modal = await openModal(user);
    await user.click(radio(modal, "Quá xa"));

    // Two presses before the button can be drawn disabled.
    fireEvent.click(submitButton(modal));
    fireEvent.click(submitButton(modal));

    await vi.waitFor(() => expect(submitButton(modal)).toBeDisabled());
    expect(modal.getByRole("button", { name: "Hủy" })).toBeDisabled();
    fireEvent(
      screen.getByRole("dialog"),
      new Event("cancel", { cancelable: true }),
    );
    expect(screen.getByRole("dialog")).toBeVisible();

    // A browser may close it anyway, on a second Escape.
    const dialog = screen.getByRole<HTMLDialogElement>("dialog");
    dialog.close();
    fireEvent(dialog, new Event("close"));
    expect(screen.getByRole("dialog")).toBeVisible();
    release();
    await closed();
    expect(world.posts).toHaveLength(1);
  });
});

describe("reading the reports again after submitting", () => {
  it.each([
    ["the shown reports", [{ revision: 1, stopId: wharfStopId }], 1],
    ["the empty result", [], 0],
  ])("says so when it fails, keeping %s", async (_, stored, shown) => {
    serveWorld();
    let listReads = 0;
    server.use(
      http.get(`${api}/schedules/:id/stop-reports`, ({ request }) => {
        const own = new URL(request.url).searchParams.has("revision");
        // The second read of the list is the one after the submission.
        if (!own && ++listReads === 2) return problem("internal-error", 500);
        const items = own
          ? []
          : stored.map((item) => report({ ...item, reason: "too_far" }));
        return HttpResponse.json({ items, nextCursor: null });
      }),
    );
    const user = open();
    const reports = await section();

    await send(user);
    await closed();

    expect(await reports.findByRole("alert")).toHaveTextContent(
      "Không tải được báo cáo. Hãy thử lại.",
    );
    expect(reports.queryAllByRole("listitem")).toHaveLength(shown);
    await user.click(reports.getByRole("button", { name: "Thử lại" }));
    await vi.waitFor(() => expect(reports.queryByRole("alert")).toBeNull());
  });
});

describe("a report on a revision that is no longer current", () => {
  const stale = () =>
    problem("stop-report-revision-stale", 409, { currentRevision: 2 });
  const staleMessage =
    "Lịch trình vừa được cập nhật lên phiên bản mới hơn. Hãy tải lại phiên bản mới nhất trước khi báo cáo.";
  const reload = (modal: ReturnType<typeof within>) =>
    modal.getByRole("button", { name: "Tải lại phiên bản mới nhất" });

  /** Refuses the first report because the schedule moved to revision 2. */
  function serveStale() {
    const world = serveWorld();
    const accept = world.submit;
    world.submit = (body) => {
      if (world.posts.length > 1) return accept(body);
      world.revision = 2;
      return stale();
    };
    return world;
  }

  it("reloads the schedule, then reports the new revision", async () => {
    const world = serveStale();
    world.stored = [
      report({ revision: 1, stopId: wharfStopId, reason: "too_far" }),
    ];
    const user = open();
    const reports = await section();
    expect(await reports.findByText("Phiên bản hiện tại (v1)")).toBeVisible();

    const modal = await send(user);
    expect(await modal.findByRole("alert")).toHaveTextContent(staleMessage);
    expect(modal.getByRole("alert")).toHaveFocus();
    await user.click(reload(modal));
    await closed();

    expect(world.scheduleReads).toBe(2);
    await vi.waitFor(async () =>
      expect(await reportButton(cathedral)).toHaveFocus(),
    );
    expect(await reports.findByText("Phiên bản cũ (v1)")).toBeVisible();
    await send(user);
    await closed();
    expect(world.posts.map((post) => post.revision)).toEqual([1, 2]);
  });

  it("focuses the page heading when the stop is not on the new revision", async () => {
    const world = serveStale();
    const user = open();
    const modal = await send(user, wharf);
    world.schedule = () => HttpResponse.json(withoutStop(wharfStopId, 2));

    await user.click(
      await modal.findByRole("button", { name: "Tải lại phiên bản mới nhất" }),
    );
    await closed();

    await vi.waitFor(() =>
      expect(screen.getByRole("heading", { level: 1 })).toHaveFocus(),
    );
    expect(
      screen.queryByRole("button", { name: `Báo cáo ${wharf}` }),
    ).toBeNull();
  });

  it("drops the stop filter when that stop left the schedule", async () => {
    const world = serveStale();
    const user = open();
    const reports = await section();
    const filter = () => reports.getByRole("combobox", { name: /^Điểm dừng/ });
    await user.click(filter());
    await user.click(screen.getByRole("option", { name: wharf }));
    const modal = await send(user);
    world.schedule = () => HttpResponse.json(withoutStop(wharfStopId, 2));

    await user.click(
      await modal.findByRole("button", { name: "Tải lại phiên bản mới nhất" }),
    );
    await closed();

    await vi.waitFor(() => expect(filter()).toHaveTextContent("Tất cả"));
  });

  it("stays in the modal when the reload fails", async () => {
    const world = serveStale();
    const served = world.schedule;
    const user = open();
    const modal = await send(user);
    world.schedule = () => problem("internal-error", 500);

    await user.click(
      await modal.findByRole("button", { name: "Tải lại phiên bản mới nhất" }),
    );
    await vi.waitFor(() =>
      expect(modal.getByRole("alert")).toHaveTextContent(
        "Không tải lại được lịch trình. Hãy thử lại.",
      ),
    );
    expect(modal.getByRole("alert")).toHaveFocus();
    world.schedule = served;
    await user.click(reload(modal));
    await closed();
    expect(world.scheduleReads).toBe(3);
  });

  it("shows the not-found page when the schedule is gone on reload", async () => {
    const world = serveStale();
    const user = open();
    const modal = await send(user);
    world.schedule = () => problem("schedule-not-found", 404);

    await user.click(
      await modal.findByRole("button", { name: "Tải lại phiên bản mới nhất" }),
    );

    expect(
      await screen.findByRole("heading", { name: "Không tìm thấy lịch trình" }),
    ).toBeVisible();
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

describe("a report the server refuses", () => {
  it("disables a duplicate reason once the own reports are read again", async () => {
    const world = serveWorld();
    world.submit = (body) => {
      world.stored.push(report(body));
      return problem("stop-report-duplicate", 409);
    };
    const user = open();
    const modal = await send(user);

    expect(await modal.findByRole("alert")).toHaveTextContent(
      "Bạn đã gửi báo cáo với lý do này cho điểm dừng trên phiên bản hiện tại.",
    );
    await vi.waitFor(() => expect(radio(modal, "Đã đóng cửa")).toBeDisabled());
    expect(submitButton(modal)).toBeDisabled();
    expect(modal.getByRole("alert")).toBeVisible();
    expect(modal.getByRole("alert")).toHaveFocus();
  });

  it("explains a rejected body in an alert", async () => {
    const world = serveWorld();
    world.submit = () => problem("invalid-input", 422);
    const user = open();
    const modal = await send(user);

    expect(await modal.findByRole("alert")).toHaveTextContent(
      "Không thể ghi nhận báo cáo này. Hãy kiểm tra lại lựa chọn và thử lại.",
    );
    expect(modal.getByRole("alert")).toHaveFocus();
  });

  it.each([
    ["a server error", () => problem("internal-error", 500)],
    ["a network failure", () => HttpResponse.error()],
  ])("keeps the chosen reason after %s", async (_, failure) => {
    const world = serveWorld();
    const accept = world.submit;
    world.submit = (body) =>
      world.posts.length === 1 ? failure() : accept(body);
    const user = open();
    const modal = await send(user, cathedral, "Sai giá");

    expect(await modal.findByRole("alert")).toHaveTextContent(
      "Không gửi được báo cáo. Hãy thử lại.",
    );
    expect(modal.getByRole("alert")).toHaveFocus();
    expect(radio(modal, "Sai giá")).toBeChecked();
    await user.click(submitButton(modal));
    await closed();

    expect(world.posts.map((post) => post.reason)).toEqual([
      "wrong_price",
      "wrong_price",
    ]);
  });

  it("shows the not-found page on a 404", async () => {
    const world = serveWorld();
    world.submit = () => problem("schedule-not-found", 404);
    const user = open();
    await send(user);

    expect(
      await screen.findByRole("heading", { name: "Không tìm thấy lịch trình" }),
    ).toBeVisible();
    expect(screen.queryByRole("dialog")).toBeNull();
    await vi.waitFor(() =>
      expect(screen.getByRole("heading", { level: 1 })).toHaveFocus(),
    );
  });

  it("returns to sign-in on a 401", async () => {
    const world = serveWorld();
    world.submit = () => problem("invalid-access-token", 401);
    const user = open();
    await send(user);

    expect(
      await screen.findByRole("heading", { name: "Đăng nhập", level: 1 }),
    ).toBeVisible();
  });

  it("shows the ineligible page on a 403", async () => {
    const world = serveWorld();
    world.submit = () => problem("access-denied", 403);
    const user = open();
    await send(user);

    expect(
      await screen.findByRole("heading", {
        name: "Tài khoản này không lập được kế hoạch",
      }),
    ).toBeVisible();
  });
});

describe("closing the modal without reporting", () => {
  it.each([
    [
      "Cancel",
      (user: User) => user.click(screen.getByRole("button", { name: "Hủy" })),
    ],
    [
      "the dialog's cancel event",
      async () => {
        fireEvent(
          screen.getByRole("dialog"),
          new Event("cancel", { cancelable: true }),
        );
      },
    ],
  ])("returns to the button after %s", async (_, close) => {
    const world = serveWorld();
    const user = open();
    const modal = await openModal(user, wharf);
    await user.click(radio(modal, "Quá xa"));

    await close(user);
    await closed();

    expect(await reportButton(wharf)).toHaveFocus();
    expect(world.posts).toEqual([]);
  });
});
