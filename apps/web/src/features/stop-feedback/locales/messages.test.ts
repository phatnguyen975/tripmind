import { expect, it } from "vitest";
import { stopFeedbackMessages } from "./messages";

/** Every message path with the placeholders its text names. */
function shape(messages: object, prefix = ""): [string, string[]][] {
  return Object.entries(messages).flatMap(([key, value]) =>
    typeof value === "string"
      ? [
          [prefix + key, (value.match(/\{\w+\}/g) ?? []).sort()] as [
            string,
            string[],
          ],
        ]
      : shape(value as object, `${prefix}${key}.`),
  );
}

it("has the same messages and placeholders in both languages", () => {
  const vi = shape(stopFeedbackMessages.vi);

  expect(vi.length).toBeGreaterThan(0);
  expect(Object.fromEntries(shape(stopFeedbackMessages.en))).toEqual(
    Object.fromEntries(vi),
  );
});

it("uses the approved Vietnamese copy", () => {
  expect(stopFeedbackMessages.vi).toMatchObject({
    report: "Báo cáo",
    reportedReason: "Đã báo cáo: {reason}",
    dialogTitle: "Báo cáo điểm dừng: {place}",
    chooseReason: "Chọn một lý do phù hợp nhất",
    submit: "Gửi báo cáo",
    cancel: "Hủy",
    reloadLatest: "Tải lại phiên bản mới nhất",
    success: "Đã ghi nhận báo cáo điểm dừng.",
    staleError:
      "Lịch trình vừa được cập nhật lên phiên bản mới hơn. Hãy tải lại phiên bản mới nhất trước khi báo cáo.",
    duplicateError:
      "Bạn đã gửi báo cáo với lý do này cho điểm dừng trên phiên bản hiện tại.",
    scheduleReportsTitle: "Báo cáo trên lịch trình này",
    filterReason: "Lý do",
    filterStop: "Điểm dừng",
    filterAll: "Tất cả",
    clearFilters: "Xóa bộ lọc",
    myReportsTitle: "Báo cáo điểm dừng của tôi",
    myReportsIntro:
      "Các báo cáo bạn đã gửi trên những lịch trình hiện còn quyền truy cập.",
    currentRevision: "Phiên bản hiện tại (v{revision})",
    priorRevision: "Phiên bản cũ (v{revision})",
    ownReport: "Của bạn",
    empty: "Chưa có báo cáo nào phù hợp.",
    showMore: "Xem thêm",
    invalidQueryError:
      "Tham số lọc không hợp lệ (400 invalid-stop-report-query). Vui lòng kiểm tra lại bộ lọc.",
    notFoundBody: "Tài nguyên không tồn tại hoặc bạn không còn quyền truy cập.",
    accessDeniedTitle: "Không có quyền truy cập (403)",
  });
});

it("uses the approved English copy", () => {
  expect(stopFeedbackMessages.en).toMatchObject({
    report: "Report",
    reportedReason: "Reported: {reason}",
    dialogTitle: "Report scheduled stop: {place}",
    chooseReason: "Select the reason that best describes the issue",
    submit: "Submit report",
    cancel: "Cancel",
    reloadLatest: "Reload latest schedule",
    success: "Stop report recorded.",
    staleError:
      "This itinerary has a newer revision. Reload the latest revision before reporting this stop.",
    duplicateError:
      "You already submitted this reason for the selected stop on this revision.",
    scheduleReportsTitle: "Reports on this schedule",
    filterReason: "Reason",
    filterStop: "Stop",
    filterAll: "All",
    clearFilters: "Clear filters",
    myReportsTitle: "My stop reports",
    myReportsIntro:
      "Reports you submitted on schedules you can currently access.",
    currentRevision: "Current revision (v{revision})",
    priorRevision: "Prior revision (v{revision})",
    ownReport: "Yours",
    empty: "No matching stop reports found.",
    showMore: "Show more",
    invalidQueryError:
      "Invalid list query parameter (400 invalid-stop-report-query). Check your filters.",
    notFoundBody:
      "The resource does not exist or you no longer have read access.",
    accessDeniedTitle: "Access denied (403)",
  });
});
