import type { SupportedLocale } from "@/shared/i18n";

const vi = {
  build: "Phiên bản",
  mismatchBadge: "Lệch",
  title: "Thông tin phiên bản triển khai",
  close: "Đóng",
  parity: "Trạng thái khớp",
  apiVersion: "Phiên bản API",
  webRevision: "Web bundle",
  backendRevision: "Backend API",
  builtAt: "Thời điểm build",
  matched: "Khớp",
  mismatch: "Lệch phiên bản",
  unavailable: "API không khả dụng",
  backendUnreadable: "Không thể đọc",
  unbuilt: "Chưa đóng gói (dev)",
  copy: "Sao chép",
  copied: "Đã sao chép",
  copiedAnnouncement: "Đã sao chép mã phiên bản.",
  recheck: "Kiểm tra lại API",
  recheckedAnnouncement: "Đã cập nhật trạng thái phiên bản từ API.",
};

const en: typeof vi = {
  build: "Build",
  mismatchBadge: "Mismatch",
  title: "Deployed revision details",
  close: "Close",
  parity: "Release parity",
  apiVersion: "API version",
  webRevision: "Web bundle",
  backendRevision: "Backend API",
  builtAt: "Built at",
  matched: "Matched",
  mismatch: "Mismatch",
  unavailable: "API unavailable",
  backendUnreadable: "Unavailable",
  unbuilt: "Unbuilt (dev)",
  copy: "Copy",
  copied: "Copied",
  copiedAnnouncement: "Copied revision to clipboard.",
  recheck: "Recheck API",
  recheckedAnnouncement: "Rechecked backend version status.",
};

export const releaseRevisionMessages: Record<SupportedLocale, typeof vi> = {
  vi,
  en,
};
