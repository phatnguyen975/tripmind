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
    registerTitle: "Tạo tài khoản",
    registerSubtitle: "Đăng ký tài khoản TripMind bằng email của bạn.",
    displayNamePlaceholder: "Tên hiển thị",
    displayNameRequired: "Vui lòng nhập tên hiển thị.",
    displayNameTooLong: "Tên hiển thị tối đa 120 ký tự.",
    passwordGuidance:
      "Dùng ít nhất 8 ký tự gồm chữ hoa, chữ thường, chữ số và ký tự đặc biệt (không tính khoảng trắng).",
    passwordWeak:
      "Dùng ít nhất 8 ký tự gồm chữ hoa, chữ thường, chữ số và ký tự đặc biệt.",
    registerSubmit: "Tạo tài khoản",
    registering: "Đang tạo tài khoản…",
    registrationUnavailable:
      "Không thể đăng ký với địa chỉ này. Hãy đăng nhập nếu bạn đã có tài khoản hoặc tiếp tục xác thực ở tab ban đầu.",
    noAccountPrompt: "Chưa có tài khoản?",
    createAccountLink: "Tạo tài khoản",
    hasAccountPrompt: "Đã có tài khoản?",
    signInLink: "Đăng nhập",
    verifyTitle: "Xác thực email",
    verifySubtitleWithEmail: "Nhập mã xác thực đã gửi tới",
    verifySubtitleGeneric: "Nhập mã xác thực đã gửi tới email đăng ký của bạn.",
    verifyExpiryHint:
      "Mã có hiệu lực trong 10 phút. Nếu bạn tải lại trang, hãy nhập lại mật khẩu để hoàn tất.",
    codeLabel: "Mã xác thực",
    codePlaceholder: "012345",
    codeRequired: "Vui lòng nhập mã xác thực.",
    codeTooLong: "Mã xác thực tối đa 32 ký tự.",
    verifySubmit: "Xác thực và tiếp tục",
    verifying: "Đang xác thực…",
    resendButton: "Gửi lại mã",
    resendWaitPrefix: "Gửi lại sau",
    resending: "Đang gửi lại…",
    resendSuccess: "Đã gửi mã xác thực mới. Vui lòng dùng mã mới nhất.",
    deliveryUnavailable:
      "Hiện không thể gửi email xác thực. Bạn có thể bấm gửi lại mã khi hết thời gian chờ.",
    verificationRejected:
      "Mã xác thực không đúng, đã hết hạn hoặc không hợp lệ. Vui lòng kiểm tra lại hoặc yêu cầu mã mới.",
    registrationExpired:
      "Đăng ký đã hết hạn hoặc không còn khả dụng. Vui lòng bắt đầu đăng ký mới.",
    restartRegistration: "Bắt đầu đăng ký mới",
    changeEmailLink: "Dùng email khác",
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
    registerTitle: "Create account",
    registerSubtitle: "Register a TripMind account with your email.",
    displayNamePlaceholder: "Display name",
    displayNameRequired: "Enter your display name.",
    displayNameTooLong: "Display name must be 120 characters or fewer.",
    passwordGuidance:
      "Use eight or more characters with uppercase, lowercase, a digit and a special character (excluding whitespace).",
    passwordWeak:
      "Use eight or more characters with uppercase, lowercase, a digit and a special character.",
    registerSubmit: "Create account",
    registering: "Creating account…",
    registrationUnavailable:
      "Registration is unavailable for this address. Sign in for an existing account or resume verification from the original tab.",
    noAccountPrompt: "New to TripMind?",
    createAccountLink: "Create account",
    hasAccountPrompt: "Already have an account?",
    signInLink: "Sign in",
    verifyTitle: "Verify your email",
    verifySubtitleWithEmail: "Enter the verification code sent to",
    verifySubtitleGeneric:
      "Enter the verification code sent to your registration email.",
    verifyExpiryHint:
      "Codes expire in 10 minutes. If you reloaded this tab, enter your password again to finish.",
    codeLabel: "Verification code",
    codePlaceholder: "012345",
    codeRequired: "Enter the verification code from your email.",
    codeTooLong: "Verification code must be 32 characters or fewer.",
    verifySubmit: "Verify and continue",
    verifying: "Verifying…",
    resendButton: "Resend code",
    resendWaitPrefix: "Resend in",
    resending: "Sending…",
    resendSuccess: "A new verification code was sent. Use the latest code.",
    deliveryUnavailable:
      "Verification email delivery is currently unavailable. You can resend when the cooldown ends.",
    verificationRejected:
      "Verification could not be completed. Use the latest code or request a new one if it expired.",
    registrationExpired:
      "This registration has expired or is no longer available. Start a new registration.",
    restartRegistration: "Start new registration",
    changeEmailLink: "Use another email",
  },
} as const;

export function getAccountMessages(locale: SupportedLocale) {
  return accountMessages[locale];
}
