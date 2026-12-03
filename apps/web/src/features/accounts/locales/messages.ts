import type { AccountRole } from "@/shared/api";
import type { SupportedLocale } from "@/shared/i18n";

export const accountMessages = {
  vi: {
    signInTitle: "Đăng nhập",
    signInSubtitle: "Tiếp tục với tài khoản TripMind của bạn.",
    emailLabel: "Email",
    emailPlaceholder: "user@tripmind.com",
    passwordLabel: "Mật khẩu",
    signInSubmit: "Đăng nhập",
    signingIn: "Đang đăng nhập…",
    emailRequired: "Vui lòng nhập địa chỉ email.",
    emailInvalid: "Vui lòng nhập địa chỉ email hợp lệ.",
    passwordRequired: "Vui lòng nhập mật khẩu.",
    signInRejected:
      "Không thể đăng nhập. Vui lòng kiểm tra lại thông tin hoặc thử lại sau.",
    rateLimited: "Bạn đã thử quá nhiều lần. Vui lòng đợi trước khi thử lại.",
    originNotAllowed:
      "Vui lòng mở TripMind từ địa chỉ web chính thức và thử lại.",
    serviceError: "Không thể kết nối máy chủ. Vui lòng thử lại sau.",
    signedOutNotice: "Bạn đã đăng xuất khỏi phiên làm việc.",
    sessionExpiredNotice:
      "Phiên đăng nhập đã hết hạn hoặc không thể làm mới. Vui lòng đăng nhập lại.",
    accountTitle: "Tài khoản",
    accountIntro: "Quản lý thông tin tài khoản TripMind của bạn.",
    accountSections: "Các mục tài khoản",
    accountInfoTab: "Thông tin tài khoản",
    displayNameLabel: "Tên hiển thị",
    roleLabel: "Vai trò",
    signOutButton: "Đăng xuất",
    signingOut: "Đang đăng xuất…",
    roles: {
      member: "Thành viên",
      business: "Tài khoản doanh nghiệp",
      admin: "Quản trị viên",
    } satisfies Record<AccountRole, string>,
  },
  en: {
    signInTitle: "Sign in",
    signInSubtitle: "Continue with your TripMind account.",
    emailLabel: "Email",
    emailPlaceholder: "user@tripmind.com",
    passwordLabel: "Password",
    signInSubmit: "Sign in",
    signingIn: "Signing in…",
    emailRequired: "Enter your email address.",
    emailInvalid: "Enter a valid email address.",
    passwordRequired: "Enter your password.",
    signInRejected:
      "Sign-in could not be completed. Check your credentials and try again.",
    rateLimited: "Too many attempts. Please wait before trying again.",
    originNotAllowed: "Open TripMind from its official web address and retry.",
    serviceError: "Unable to reach the server. Please try again.",
    signedOutNotice: "You have signed out.",
    sessionExpiredNotice:
      "Your session expired or could not be renewed. Please sign in again.",
    accountTitle: "Account",
    accountIntro: "Manage your TripMind account details.",
    accountSections: "Account sections",
    accountInfoTab: "Account info",
    displayNameLabel: "Display name",
    roleLabel: "Role",
    signOutButton: "Sign out",
    signingOut: "Signing out…",
    roles: {
      member: "Member",
      business: "Business account",
      admin: "Administrator",
    } satisfies Record<AccountRole, string>,
  },
} as const;

export function getAccountMessages(locale: SupportedLocale) {
  return accountMessages[locale];
}
