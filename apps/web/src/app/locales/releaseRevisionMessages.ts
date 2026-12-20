import type { SupportedLocale } from "@/shared/i18n";

const vi = {
  build: "Phiên bản",
  mismatchBadge: "Lệch",
  title: "Thông tin phiên bản triển khai",
  close: "Đóng",
  parity: "Trạng thái khớp",
  webRevision: "Web bundle",
  backendRevision: "Backend API (GET /version)",
  builtAt: "Thời điểm build",
  matched: "Khớp",
  mismatch: "Lệch phiên bản",
  unavailable: "API không khả dụng",
  backendUnreadable: "Không thể đọc",
  unbuilt: "Chưa đóng gói (dev)",
};

const en: typeof vi = {
  build: "Build",
  mismatchBadge: "Mismatch",
  title: "Deployed revision details",
  close: "Close",
  parity: "Release parity",
  webRevision: "Web bundle",
  backendRevision: "Backend API (GET /version)",
  builtAt: "Built at",
  matched: "Matched",
  mismatch: "Mismatch",
  unavailable: "API unavailable",
  backendUnreadable: "Unavailable",
  unbuilt: "Unbuilt (dev)",
};

export const releaseRevisionMessages: Record<SupportedLocale, typeof vi> = {
  vi,
  en,
};
