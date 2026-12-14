import type { SupportedLocale } from "@/shared/i18n";

// The allowance group of the Agent Mode panel at /plans/:sessionId
// (FEAT-008-T05). The copy follows the approved FEAT-008 UI prototype, except
// that each refusal is one whole sentence per scope: filling a scope phrase
// into a shared template repeated words.
const vi = {
  title: "Lượt Agent Mode hôm nay",
  "chip.available": "Còn lượt",
  "chip.exhausted": "Hết lượt hôm nay",
  "chip.disabled": "Đang tạm khoá",
  "remaining.individual": "Còn {r} trong {l} lượt cá nhân hôm nay.",
  "remaining.group": "Còn {r} trong {l} lượt dùng chung của nhóm {g} hôm nay.",
  resetAt: "Đặt lại lúc {time}.",
  "reason.exhausted.individual":
    "Bạn đã dùng hết lượt Agent Mode cá nhân hôm nay. Có thể bắt đầu lượt mới sau {time}.",
  "reason.exhausted.group":
    "Nhóm đã dùng hết lượt Agent Mode dùng chung hôm nay. Có thể bắt đầu lượt mới sau {time}.",
  "reason.disabled.individual":
    "Quản trị viên đang tạm khoá lượt Agent Mode cá nhân mới. Thời điểm đặt lại không mở lại lượt.",
  "reason.disabled.group":
    "Quản trị viên đang tạm khoá lượt Agent Mode nhóm mới. Thời điểm đặt lại không mở lại lượt.",
  manualHint:
    "Bạn vẫn có thể chỉnh bản nháp trong trình soạn thảo bên dưới hoặc",
  manualLink: "tạo kế hoạch thủ công",
  refresh: "Làm mới số lượt",
  refreshed: "Đã cập nhật số lượt.",
  readFailed: "Không đọc được số lượt còn lại.",
  "rejected.exhausted.individual":
    "Không thể bắt đầu: bạn đã dùng hết lượt cá nhân hôm nay. Bản nháp của bạn không thay đổi. Có thể bắt đầu lượt mới sau {time}.",
  "rejected.exhausted.group":
    "Không thể bắt đầu: nhóm đã dùng hết lượt dùng chung hôm nay. Bản nháp của bạn không thay đổi. Có thể bắt đầu lượt mới sau {time}.",
  "rejected.disabled.individual":
    "Không thể bắt đầu: lượt Agent Mode cá nhân mới đang bị tạm khoá. Bản nháp của bạn không thay đổi.",
  "rejected.disabled.group":
    "Không thể bắt đầu: lượt Agent Mode nhóm mới đang bị tạm khoá. Bản nháp của bạn không thay đổi.",
};

const en: Record<keyof typeof vi, string> = {
  title: "Agent Mode runs today",
  "chip.available": "Runs left",
  "chip.exhausted": "Used up today",
  "chip.disabled": "Paused",
  "remaining.individual": "{r} of {l} individual runs left today.",
  "remaining.group": "{r} of {l} shared runs left today for {g}.",
  resetAt: "Resets at {time}.",
  "reason.exhausted.individual":
    "You have used all your individual Agent Mode runs today. You can start a new run after {time}.",
  "reason.exhausted.group":
    "Your group has used all its shared Agent Mode runs today. A new run can start after {time}.",
  "reason.disabled.individual":
    "An administrator has paused new individual Agent Mode runs. The daily reset does not restore them.",
  "reason.disabled.group":
    "An administrator has paused new group Agent Mode runs. The daily reset does not restore them.",
  manualHint: "You can still edit the draft in the editor below or",
  manualLink: "create a manual plan",
  refresh: "Refresh runs left",
  refreshed: "Runs left updated.",
  readFailed: "Couldn't read the runs left.",
  "rejected.exhausted.individual":
    "Couldn't start: individual runs are used up today. Your draft is unchanged. A new run can start after {time}.",
  "rejected.exhausted.group":
    "Couldn't start: the group's shared runs are used up today. Your draft is unchanged. A new run can start after {time}.",
  "rejected.disabled.individual":
    "Couldn't start: new individual runs are paused. Your draft is unchanged.",
  "rejected.disabled.group":
    "Couldn't start: the group's new shared runs are paused. Your draft is unchanged.",
};

export const agentAllowanceMessages: Record<SupportedLocale, typeof vi> = {
  vi,
  en,
};
