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

it("uses the approved Vietnamese administrator copy", () => {
  expect(stopFeedbackMessages.vi.admin).toMatchObject({
    navLink: "Báo cáo điểm dừng",
    queueTitle: "Quản trị báo cáo điểm dừng",
    queueIntro: "Theo dõi toàn bộ báo cáo và truy vết bằng chứng Agent Mode.",
    filterMode: "Chế độ",
    filterRunId: "Mã chạy (runId)",
    applyFilters: "Áp dụng bộ lọc",
    agentRunBadge: "Agent Run",
    detailTitle: "Chi tiết báo cáo & Bằng chứng chạy Agent",
    backToList: "Quay lại danh sách",
    evidenceTitle: "Bằng chứng chạy Agent (Đã lọc dữ liệu nhạy cảm)",
    runId: "Run ID",
    status: "Trạng thái",
    toolAttempts: "Lượt gọi công cụ",
    repairRounds: "Vòng sửa lỗi",
    processingTime: "Thời gian xử lý",
    violationsTitle: "Vi phạm bị chặn (Blocked Violations)",
    noViolations: "Không ghi nhận vi phạm bị chặn.",
    repairsTitle: "Các vòng sửa lỗi (Repair Rounds)",
    noRepairs: "Không có vòng sửa lỗi nào.",
    toolCallsTitle: "Lịch sử gọi công cụ (Tool Calls)",
    columns: {
      event: "#",
      tool: "Công cụ",
      origin: "Nguồn gọi",
      argumentsValid: "Tham số hợp lệ",
      outcome: "Kết quả",
      time: "Thời điểm",
      duration: "Thời lượng",
    },
    manualNotice:
      "Lịch trình Manual Mode — không có bằng chứng chạy Agent (originatingRunId: null).",
    signInTitle: "Yêu cầu đăng nhập (401)",
    signInBody:
      "Vui lòng đăng nhập bằng tài khoản thành viên hoặc quản trị viên.",
    signInAction: "Đăng nhập",
    filterScheduleId: "Mã lịch trình (scheduleId)",
    violationDate: "Ngày",
    violationPlace: "Địa điểm",
    violationStop: "Điểm dừng",
    noToolCalls: "Không ghi nhận lượt gọi công cụ.",
    notRecorded: "Không ghi nhận",
  });
});

it("uses the approved English administrator copy", () => {
  expect(stopFeedbackMessages.en.admin).toMatchObject({
    navLink: "Stop reports",
    queueTitle: "Stop report administration",
    queueIntro:
      "Review all traveler stop reports and trace Agent Mode run evidence.",
    filterMode: "Mode",
    filterRunId: "Run ID",
    applyFilters: "Apply filters",
    agentRunBadge: "Agent Run",
    detailTitle: "Report detail & Agent run evidence",
    backToList: "Back to list",
    evidenceTitle: "Sanitized Agent Run Evidence",
    runId: "Run ID",
    status: "Status",
    toolAttempts: "Tool attempts",
    repairRounds: "Repair rounds",
    processingTime: "Processing time",
    violationsTitle: "Blocked Violations",
    noViolations: "No blocked violations recorded.",
    repairsTitle: "Repair Rounds",
    noRepairs: "No repair rounds executed.",
    toolCallsTitle: "Tool Calls",
    columns: {
      event: "#",
      tool: "Tool",
      origin: "Origin",
      argumentsValid: "Args Valid",
      outcome: "Outcome",
      time: "Time",
      duration: "Duration",
    },
    manualNotice:
      "Manual Mode schedule — no Agent run provenance applies (originatingRunId: null).",
    signInTitle: "Sign-in required (401)",
    signInBody: "Sign in with an active member or administrator account.",
    signInAction: "Sign in",
    filterScheduleId: "Schedule ID",
    violationDate: "Date",
    violationPlace: "Place",
    violationStop: "Stop",
    noToolCalls: "No tool calls recorded.",
    notRecorded: "Not recorded",
  });
});
