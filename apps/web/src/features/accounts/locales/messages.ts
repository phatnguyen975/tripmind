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
      "Dùng ít nhất 8 ký tự gồm chữ hoa, chữ thường, chữ số và ký tự đặc biệt.",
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
    orDivider: "hoặc",
    continueWithGoogle: "Tiếp tục với Google",
    continuingWithGoogle: "Đang kết nối Google…",
    googleUnconfigured:
      "Đăng nhập Google chưa được cấu hình trên môi trường này.",
    googleUnavailable:
      "Không thể tải dịch vụ đăng nhập Google. Vui lòng thử lại.",
    googleDismissed: "Bạn đã hủy đăng nhập Google.",
    googleProofRejected:
      "Không thể xác thực Google. Vui lòng mở lại cửa sổ Google và thử lại.",
    googleAccessDenied:
      "Tài khoản này không đủ điều kiện đăng nhập bằng Google.",
    googleContactTitle: "Thêm email liên hệ",
    googleContactSubtitle:
      "Google chưa cung cấp email. Nhập email liên hệ để xác minh tài khoản TripMind của bạn.",
    googleContactSubmit: "Tiếp tục",
    googleContactSubmitting: "Đang gửi…",
    googleLinkTitle: "Liên kết với tài khoản hiện có",
    googleLinkCopy:
      "Email này đã được sử dụng. Đăng nhập vào tài khoản TripMind của bạn để liên kết Google an toàn.",
    googleLinkAction: "Đăng nhập để liên kết",
    googleLinkCancel: "Quay lại đăng nhập",
    googleLinkingNotice:
      "Đăng nhập bằng mật khẩu để hoàn tất liên kết tài khoản Google.",
    googleLinkComplete: "Google đã được liên kết với tài khoản của bạn.",
    googleLinkConflict:
      "Tài khoản Google này đã được liên kết với một thành viên khác.",
    googleLinkFailed:
      "Không thể hoàn tất liên kết Google. Bạn vẫn đang đăng nhập bằng tài khoản TripMind.",
    googleRenewHint:
      "Phiên xác thực Google đã hết hạn hoặc bị xóa sau khi tải lại trang. Hãy xác thực lại với Google trước khi nhập mã.",
    googleRenewAction: "Xác thực lại với Google",
    forgotPasswordLink: "Quên mật khẩu?",
    recoveryRequestTitle: "Đặt lại mật khẩu",
    recoveryRequestSubtitle:
      "Nhập email tài khoản của bạn. Chúng tôi sẽ gửi hướng dẫn nếu tài khoản đủ điều kiện.",
    recoveryRequestSubmit: "Gửi liên kết",
    recoveryRequestSubmitting: "Đang gửi…",
    recoveryBackToSignIn: "Quay lại đăng nhập",
    recoveryAckTitle: "Kiểm tra hộp thư",
    recoveryAckMessage:
      "Nếu email này thuộc tài khoản đủ điều kiện, bạn sẽ nhận được liên kết đặt lại mật khẩu.",
    recoveryAckNext: "Kiểm tra cả thư rác. Liên kết có hiệu lực trong 30 phút.",
    recoveryAckSubtitle: "Mở liên kết trong email để chọn mật khẩu mới.",
    recoverySendAnother: "Gửi lại yêu cầu",
    recoveryResetTitle: "Tạo mật khẩu mới",
    recoveryResetSubtitle: "Chọn mật khẩu mới cho tài khoản của bạn.",
    newPasswordLabel: "Mật khẩu mới",
    recoveryResetSubmit: "Cập nhật mật khẩu",
    recoveryResetting: "Đang cập nhật…",
    passwordResetNotice:
      "Mật khẩu đã được cập nhật. Bạn có thể đăng nhập bằng mật khẩu mới.",
    recoveryLinkInvalidTitle: "Liên kết không còn hiệu lực",
    recoveryLinkInvalidMessage:
      "Liên kết đã hết hạn hoặc đã được sử dụng. Hãy yêu cầu một liên kết mới.",
    recoveryRequestNewLink: "Yêu cầu liên kết mới",
    recoveryRateLimited: "Bạn đã yêu cầu quá nhiều lần.",
    retryAfterSeconds: "Thử lại sau {seconds} giây.",
    recoveryServiceError: "Không thể hoàn tất yêu cầu. Vui lòng thử lại sau.",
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
      "Use eight or more characters with uppercase, lowercase, a digit and a special character.",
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
    orDivider: "or",
    continueWithGoogle: "Continue with Google",
    continuingWithGoogle: "Connecting to Google…",
    googleUnconfigured: "Google sign-in is not configured in this environment.",
    googleUnavailable: "Unable to load Google sign-in. Please try again.",
    googleDismissed: "Google sign-in was cancelled.",
    googleProofRejected:
      "Google sign-in could not be verified. Open the Google popup again and retry.",
    googleAccessDenied: "This account is not eligible for Google sign-in.",
    googleContactTitle: "Add a contact email",
    googleContactSubtitle:
      "Google did not provide an email address. Enter a contact email to verify your TripMind account.",
    googleContactSubmit: "Continue",
    googleContactSubmitting: "Submitting…",
    googleLinkTitle: "Link to existing account",
    googleLinkCopy:
      "This email is already in use. Sign in to your TripMind account to link Google securely.",
    googleLinkAction: "Sign in to link",
    googleLinkCancel: "Back to sign in",
    googleLinkingNotice:
      "Sign in with your password to finish linking your Google account.",
    googleLinkComplete: "Google has been linked to your account.",
    googleLinkConflict:
      "This Google identity is already linked to another member.",
    googleLinkFailed:
      "Google linking could not be completed. You remain signed in to your TripMind account.",
    googleRenewHint:
      "Your Google proof expired or cleared on reload. Verify with Google again before submitting the code.",
    googleRenewAction: "Verify with Google again",
    forgotPasswordLink: "Forgot password?",
    recoveryRequestTitle: "Reset your password",
    recoveryRequestSubtitle:
      "Enter your account email. We’ll send instructions if your account is eligible.",
    recoveryRequestSubmit: "Send link",
    recoveryRequestSubmitting: "Sending…",
    recoveryBackToSignIn: "Back to sign in",
    recoveryAckTitle: "Check your inbox",
    recoveryAckMessage:
      "If this email belongs to an eligible account, you’ll receive a password reset link.",
    recoveryAckNext:
      "Check your spam folder too. The link is valid for 30 minutes.",
    recoveryAckSubtitle:
      "Open the link in your email to choose a new password.",
    recoverySendAnother: "Send another request",
    recoveryResetTitle: "Create a new password",
    recoveryResetSubtitle: "Choose a new password for your account.",
    newPasswordLabel: "New password",
    recoveryResetSubmit: "Update password",
    recoveryResetting: "Updating…",
    passwordResetNotice:
      "Password updated. You can now sign in with your new password.",
    recoveryLinkInvalidTitle: "This link is no longer valid",
    recoveryLinkInvalidMessage:
      "The link has expired or has already been used. Request a new one.",
    recoveryRequestNewLink: "Request a new link",
    recoveryRateLimited: "Too many requests.",
    retryAfterSeconds: "Try again in {seconds} seconds.",
    recoveryServiceError: "We couldn’t complete that. Please try again.",
  },
} as const;

export function getAccountMessages(locale: SupportedLocale) {
  return accountMessages[locale];
}
