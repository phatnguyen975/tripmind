import type { SupportedLocale } from "@/shared/i18n";

// The administrator page at /admin/agent-limits (FEAT-008-T04). The copy
// follows the approved FEAT-008 UI prototype.
const vi = {
  navLink: "Giới hạn Agent Mode",
  documentTitle: "Giới hạn Agent Mode · TripMind",
  title: "Giới hạn Agent Mode",
  intro:
    "Đặt số lượt Agent Mode mới mỗi ngày. Lượt đặt lại lúc 00:00 giờ TP. Hồ Chí Minh. Thay đổi áp dụng ngay cho các lượt bắt đầu tiếp theo; lượt đã bắt đầu không bị ảnh hưởng.",
  loading: "Đang tải…",
  loadError: "Không tải được dữ liệu. Hãy thử lại.",
  tryAgain: "Thử lại",

  "scopeTitle.individual": "Lượt cá nhân mỗi tài khoản",
  "scopeTitle.group": "Lượt dùng chung mỗi nhóm",
  "scope.individual": "Cá nhân",
  "scope.group": "Nhóm",
  current: "Hiện tại",
  perDay: "lượt mỗi ngày",
  "status.default": "Mặc định",
  "status.changed": "Đã thay đổi",
  "status.paused": "Đang tạm khoá",
  revision: "Phiên bản {n}",
  lastChanged: "Đổi lần cuối {time}",
  neverChanged: "Chưa có thay đổi; đang dùng giá trị mặc định {n}.",

  inputLabel: "Số lượt mỗi ngày",
  inputHint: "Số nguyên từ 0 đến 100. Đặt 0 để tạm khoá lượt mới.",
  "save.individual": "Lưu lượt cá nhân",
  "save.group": "Lưu lượt nhóm",
  saving: "Đang lưu…",
  errorRequired: "Nhập số lượt mỗi ngày.",
  errorInvalid: "Nhập số nguyên từ 0 đến 100.",
  saved: "Đã lưu: {from} → {to}. Áp dụng ngay cho các lượt bắt đầu tiếp theo.",
  unchanged: "{scope} vẫn là {n}. Không có thay đổi nào được ghi.",
  alreadySet: "Hạn mức {scope} đã là {n}.",
  stale:
    "Hạn mức {scope} vừa được đổi ở nơi khác: hiện là {n} (phiên bản {rev}). Giá trị bạn nhập vẫn được giữ; kiểm tra lại rồi lưu nếu vẫn muốn đổi.",
  saveError: "Không lưu được. Giá trị bạn nhập vẫn được giữ; hãy thử lại.",

  "pauseTitle.individual": "Tạm khoá lượt Agent Mode cá nhân?",
  "pauseTitle.group": "Tạm khoá lượt Agent Mode nhóm?",
  "pauseBody.individual":
    "Từ bây giờ, mọi lượt Agent Mode cá nhân mới sẽ bị từ chối cho đến khi bạn đặt lại giá trị lớn hơn 0. Lượt đã bắt đầu vẫn tiếp tục và Manual Mode vẫn dùng được. Lượt nhóm không bị ảnh hưởng.",
  "pauseBody.group":
    "Từ bây giờ, mọi lượt Agent Mode nhóm mới sẽ bị từ chối cho đến khi bạn đặt lại giá trị lớn hơn 0. Lượt đã bắt đầu vẫn tiếp tục và Manual Mode vẫn dùng được. Lượt cá nhân không bị ảnh hưởng.",
  "pauseConfirm.individual": "Tạm khoá lượt cá nhân",
  "pauseConfirm.group": "Tạm khoá lượt nhóm",
  cancel: "Huỷ",
  close: "Đóng",

  historyTitle: "Lịch sử thay đổi",
  filterLabel: "Phạm vi",
  filterAll: "Tất cả",
  colTime: "Thời điểm",
  colScope: "Phạm vi",
  colChange: "Thay đổi",
  colAdmin: "Quản trị viên",
  historyRegion: "Bảng lịch sử thay đổi giới hạn",
  historyEmpty: "Chưa có thay đổi nào. Hai hạn mức đang dùng giá trị mặc định.",
  historyEmptyFiltered: "Chưa có thay đổi nào cho phạm vi này.",
  showAllScopes: "Xem tất cả phạm vi",
  showMore: "Xem thêm",

  deniedTitle: "Cần quyền quản trị",
  deniedBody:
    "Chỉ quản trị viên đang hoạt động mới xem và đổi giới hạn Agent Mode.",
  deniedAction: "Về trang kế hoạch",
  signInTitle: "Đăng nhập để tiếp tục",
  signInBody: "Phiên đăng nhập đã hết hạn hoặc bạn chưa đăng nhập.",
  signInAction: "Đăng nhập",
};

const en: Record<keyof typeof vi, string> = {
  navLink: "Agent Mode limits",
  documentTitle: "Agent Mode limits · TripMind",
  title: "Agent Mode limits",
  intro:
    "Set how many new Agent Mode runs are allowed each day. Runs reset at 00:00 Ho Chi Minh City time. Changes apply to the next starts immediately; runs already started are not affected.",
  loading: "Loading…",
  loadError: "Couldn't load the data. Try again.",
  tryAgain: "Try again",

  "scopeTitle.individual": "Individual runs per account",
  "scopeTitle.group": "Shared runs per group",
  "scope.individual": "Individual",
  "scope.group": "Group",
  current: "Current",
  perDay: "runs per day",
  "status.default": "Default",
  "status.changed": "Changed",
  "status.paused": "Paused",
  revision: "Revision {n}",
  lastChanged: "Last changed {time}",
  neverChanged: "Not changed yet; using the default of {n}.",

  inputLabel: "Runs per day",
  inputHint: "A whole number from 0 to 100. Set 0 to pause new runs.",
  "save.individual": "Save individual runs",
  "save.group": "Save group runs",
  saving: "Saving…",
  errorRequired: "Enter the runs per day.",
  errorInvalid: "Enter a whole number from 0 to 100.",
  saved: "Saved: {from} → {to}. It applies to the next starts immediately.",
  unchanged: "{scope} is still {n}. No change was recorded.",
  alreadySet: "The {scope} limit is already {n}.",
  stale:
    "The {scope} limit was just changed elsewhere: it is now {n} (revision {rev}). Your entry is kept; review it and save again if you still want to change it.",
  saveError: "Couldn't save. Your entry is kept; try again.",

  "pauseTitle.individual": "Pause individual Agent Mode runs?",
  "pauseTitle.group": "Pause group Agent Mode runs?",
  "pauseBody.individual":
    "From now on, every new individual Agent Mode run is refused until you set a value above 0. Runs already started continue and Manual Mode stays available. Group runs are not affected.",
  "pauseBody.group":
    "From now on, every new group Agent Mode run is refused until you set a value above 0. Runs already started continue and Manual Mode stays available. Individual runs are not affected.",
  "pauseConfirm.individual": "Pause individual runs",
  "pauseConfirm.group": "Pause group runs",
  cancel: "Cancel",
  close: "Close",

  historyTitle: "Change history",
  filterLabel: "Scope",
  filterAll: "All",
  colTime: "Time",
  colScope: "Scope",
  colChange: "Change",
  colAdmin: "Administrator",
  historyRegion: "Limit change history table",
  historyEmpty: "No changes yet. Both limits use their defaults.",
  historyEmptyFiltered: "No changes for this scope yet.",
  showAllScopes: "Show all scopes",
  showMore: "Show more",

  deniedTitle: "Administrator access required",
  deniedBody:
    "Only active administrators can view and change Agent Mode limits.",
  deniedAction: "Go to plans",
  signInTitle: "Sign in to continue",
  signInBody: "Your session has ended or you are not signed in.",
  signInAction: "Sign in",
};

export const agentLimitsMessages: Record<
  SupportedLocale,
  Record<keyof typeof vi, string>
> = { vi, en };
