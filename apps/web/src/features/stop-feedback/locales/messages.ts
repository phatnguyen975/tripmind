import type { SupportedLocale } from "@/shared/i18n";

const vi = {
  reasons: {
    closed: {
      label: "Đã đóng cửa",
      description:
        "Địa điểm ngừng hoạt động hoặc đóng cửa vào khung giờ đã lên lịch.",
    },
    wrong_price: {
      label: "Sai giá",
      description: "Giá thực tế tại điểm dừng khác với mức giá đã kiểm chứng.",
    },
    too_far: {
      label: "Quá xa",
      description: "Khoảng cách hoặc thời gian di chuyển thực tế bất hợp lý.",
    },
    poor_fit: {
      label: "Không phù hợp",
      description:
        "Trải nghiệm thực tế không phù hợp với sở thích hoặc ngữ cảnh chuyến đi.",
    },
  },

  report: "Báo cáo",
  reportStop: "Báo cáo {place}",
  reported: "Đã báo cáo",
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
  invalidInputError:
    "Không thể ghi nhận báo cáo này. Hãy kiểm tra lại lựa chọn và thử lại.",
  submitError: "Không gửi được báo cáo. Hãy thử lại.",
  reloadError: "Không tải lại được lịch trình. Hãy thử lại.",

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
  individualSchedule: "Cá nhân",
  visit: "Lịch ghé: {time}",
  modes: { manual: "Tự lập lịch", agent: "Lập lịch với AI" },
  viewSchedule: "Quay lại lịch trình",

  loading: "Đang tải…",
  empty: "Chưa có báo cáo nào phù hợp.",
  showMore: "Xem thêm",
  loadError: "Không tải được báo cáo. Hãy thử lại.",
  tryAgain: "Thử lại",
  invalidQueryError:
    "Tham số lọc không hợp lệ (400 invalid-stop-report-query). Vui lòng kiểm tra lại bộ lọc.",
  notFoundTitle: "Không tìm thấy lịch trình hoặc báo cáo (404)",
  notFoundBody: "Tài nguyên không tồn tại hoặc bạn không còn quyền truy cập.",
  accessDeniedTitle: "Không có quyền truy cập (403)",
  accessDeniedBody:
    "Tài khoản hiện tại không có quyền thực hiện thao tác hoặc xem tài nguyên này.",

  // Administrator screens. Run status, call origin, argument validity and
  // outcome are keyed by the values the API records.
  admin: {
    navLink: "Báo cáo điểm dừng",
    queueTitle: "Quản trị báo cáo điểm dừng",
    queueIntro: "Theo dõi toàn bộ báo cáo và truy vết bằng chứng Agent Mode.",
    filterMode: "Chế độ",
    filterScheduleId: "Mã lịch trình (scheduleId)",
    filterRunId: "Mã chạy (runId)",
    applyFilters: "Áp dụng bộ lọc",
    agentRunBadge: "Agent Run",
    signInTitle: "Yêu cầu đăng nhập (401)",
    signInBody:
      "Vui lòng đăng nhập bằng tài khoản thành viên hoặc quản trị viên.",
    signInAction: "Đăng nhập",
    detailTitle: "Chi tiết báo cáo & Bằng chứng chạy Agent",
    backToList: "Quay lại danh sách",
    manualNotice:
      "Lịch trình Manual Mode — không có bằng chứng chạy Agent (originatingRunId: null).",
    evidenceTitle: "Bằng chứng chạy Agent (Đã lọc dữ liệu nhạy cảm)",
    runId: "Run ID",
    status: "Trạng thái",
    toolAttempts: "Lượt gọi công cụ",
    repairRounds: "Vòng sửa lỗi",
    processingTime: "Thời gian xử lý",
    violationsTitle: "Vi phạm bị chặn (Blocked Violations)",
    noViolations: "Không ghi nhận vi phạm bị chặn.",
    violationDate: "Ngày",
    violationPlace: "Địa điểm",
    violationStop: "Điểm dừng",
    repairsTitle: "Các vòng sửa lỗi (Repair Rounds)",
    noRepairs: "Không có vòng sửa lỗi nào.",
    toolCallsTitle: "Lịch sử gọi công cụ (Tool Calls)",
    noToolCalls: "Không ghi nhận lượt gọi công cụ.",
    columns: {
      event: "#",
      tool: "Công cụ",
      origin: "Nguồn gọi",
      argumentsValid: "Tham số hợp lệ",
      outcome: "Kết quả",
      time: "Thời điểm",
      duration: "Thời lượng",
    },
    notRecorded: "Không ghi nhận",
    runStatuses: {
      queued: "Đang chờ xử lý",
      processing: "Đang xử lý",
      awaiting_confirmation: "Chờ xác nhận",
      completed: "Đã hoàn tất",
      limited: "Đã chạm giới hạn",
      failed: "Không hoàn tất",
      cancelled: "Đã huỷ",
    },
    origins: { model: "Mô hình", backend: "Hệ thống" },
    argumentValidity: { valid: "Hợp lệ", invalid: "Không hợp lệ" },
    outcomes: {
      reserved: "Đã giữ chỗ",
      succeeded: "Thành công",
      rejected: "Bị từ chối",
      interrupted: "Bị gián đoạn",
      failed: "Thất bại",
    },
  },
};

export type StopFeedbackMessages = typeof vi;

const en: StopFeedbackMessages = {
  reasons: {
    closed: {
      label: "Closed",
      description:
        "The place was closed or unavailable during the scheduled time.",
    },
    wrong_price: {
      label: "Wrong price",
      description:
        "Actual prices differed from the checked price shown in the schedule.",
    },
    too_far: {
      label: "Too far away",
      description: "Actual travel distance or motorbike time was impractical.",
    },
    poor_fit: {
      label: "Poor fit",
      description: "The stop did not fit the trip preferences or context.",
    },
  },

  report: "Report",
  reportStop: "Report {place}",
  reported: "Reported",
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
  invalidInputError:
    "This report could not be accepted. Check your choice and try again.",
  submitError: "The report could not be sent. Try again.",
  reloadError: "The schedule could not be reloaded. Try again.",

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
  individualSchedule: "Individual",
  visit: "Visit: {time}",
  modes: { manual: "Manual planning", agent: "Plan with AI" },
  viewSchedule: "Back to schedule",

  loading: "Loading…",
  empty: "No matching stop reports found.",
  showMore: "Show more",
  loadError: "The reports could not be loaded. Try again.",
  tryAgain: "Try again",
  invalidQueryError:
    "Invalid list query parameter (400 invalid-stop-report-query). Check your filters.",
  notFoundTitle: "Schedule or report not found (404)",
  notFoundBody:
    "The resource does not exist or you no longer have read access.",
  accessDeniedTitle: "Access denied (403)",
  accessDeniedBody: "Your current account role cannot access this resource.",

  admin: {
    navLink: "Stop reports",
    queueTitle: "Stop report administration",
    queueIntro:
      "Review all traveler stop reports and trace Agent Mode run evidence.",
    filterMode: "Mode",
    filterScheduleId: "Schedule ID",
    filterRunId: "Run ID",
    applyFilters: "Apply filters",
    agentRunBadge: "Agent Run",
    signInTitle: "Sign-in required (401)",
    signInBody: "Sign in with an active member or administrator account.",
    signInAction: "Sign in",
    detailTitle: "Report detail & Agent run evidence",
    backToList: "Back to list",
    manualNotice:
      "Manual Mode schedule — no Agent run provenance applies (originatingRunId: null).",
    evidenceTitle: "Sanitized Agent Run Evidence",
    runId: "Run ID",
    status: "Status",
    toolAttempts: "Tool attempts",
    repairRounds: "Repair rounds",
    processingTime: "Processing time",
    violationsTitle: "Blocked Violations",
    noViolations: "No blocked violations recorded.",
    violationDate: "Date",
    violationPlace: "Place",
    violationStop: "Stop",
    repairsTitle: "Repair Rounds",
    noRepairs: "No repair rounds executed.",
    toolCallsTitle: "Tool Calls",
    noToolCalls: "No tool calls recorded.",
    columns: {
      event: "#",
      tool: "Tool",
      origin: "Origin",
      argumentsValid: "Args Valid",
      outcome: "Outcome",
      time: "Time",
      duration: "Duration",
    },
    notRecorded: "Not recorded",
    runStatuses: {
      queued: "Queued",
      processing: "Processing",
      awaiting_confirmation: "Awaiting confirmation",
      completed: "Completed",
      limited: "Limit reached",
      failed: "Failed",
      cancelled: "Cancelled",
    },
    origins: { model: "Model", backend: "Backend" },
    argumentValidity: { valid: "Valid", invalid: "Invalid" },
    outcomes: {
      reserved: "Reserved",
      succeeded: "Succeeded",
      rejected: "Rejected",
      interrupted: "Interrupted",
      failed: "Failed",
    },
  },
};

export const stopFeedbackMessages: Record<
  SupportedLocale,
  StopFeedbackMessages
> = { vi, en };
