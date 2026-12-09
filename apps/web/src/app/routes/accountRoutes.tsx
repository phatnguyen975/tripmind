import { useQueryClient } from "@tanstack/react-query";
import { Navigate, useLocation, useNavigate } from "react-router";
import { getAppEnv } from "@/app/config/env";
import { AuthPageLayout } from "@/app/layouts/AuthPageLayout";
import { useSession } from "@/app/providers/SessionContext";
import { postSignInPath } from "@/app/routes/postSignIn";
import {
  AccountPage,
  AdminAccountDetailPage,
  AdminAccountsPage,
  AdminBusinessInvitationsPage,
  businessActivationMessages,
  BusinessInvitationActivatePage,
  GoogleContactEmailPage,
  GoogleLinkPage,
  PasswordRecoveryRequestPage,
  PasswordRecoverySentPage,
  PasswordResetPage,
  RegisterPage,
  SignInPage,
  VerifyRegistrationPage,
} from "@/features/accounts";
import { useLocale } from "@/shared/i18n";

export function HomeRedirect() {
  const { status } = useSession();
  if (status === "authenticated") {
    return <Navigate to="/account" replace />;
  }
  return <Navigate to="/signin" replace />;
}

export function SignInRoute() {
  const { locale } = useLocale();
  const { httpClient, notice, applySignedIn } = useSession();
  const navigate = useNavigate();

  const title = locale === "vi" ? "Đăng nhập" : "Sign in";
  const subtitle =
    locale === "vi"
      ? "Chào mừng bạn quay lại. Hãy tiếp tục hành trình của mình."
      : "Welcome back. Continue your journey.";

  return (
    <AuthPageLayout title={title} subtitle={subtitle}>
      <SignInPage
        httpClient={httpClient}
        notice={notice}
        googleClientId={getAppEnv().googleClientId}
        onSignedIn={(payload) => {
          applySignedIn(payload);
          navigate(postSignInPath(), { replace: true });
        }}
      />
    </AuthPageLayout>
  );
}

export function RegisterRoute() {
  const { locale } = useLocale();
  const { httpClient, applySignedIn } = useSession();
  const navigate = useNavigate();

  const title = locale === "vi" ? "Tạo tài khoản" : "Create account";
  const subtitle =
    locale === "vi"
      ? "Đăng ký tài khoản TripMind bằng email của bạn."
      : "Register a TripMind account with your email.";

  return (
    <AuthPageLayout title={title} subtitle={subtitle}>
      <RegisterPage
        httpClient={httpClient}
        googleClientId={getAppEnv().googleClientId}
        onSignedIn={(payload) => {
          applySignedIn(payload);
          navigate(postSignInPath(), { replace: true });
        }}
      />
    </AuthPageLayout>
  );
}

export function VerifyRegistrationRoute() {
  const { locale } = useLocale();
  const { httpClient, applySignedIn } = useSession();
  const navigate = useNavigate();

  const title = locale === "vi" ? "Xác thực email" : "Verify your email";
  const subtitle =
    locale === "vi"
      ? "Hoàn tất kích hoạt tài khoản TripMind của bạn."
      : "Complete your TripMind account activation.";

  return (
    <AuthPageLayout title={title} subtitle={subtitle}>
      <VerifyRegistrationPage
        httpClient={httpClient}
        googleClientId={getAppEnv().googleClientId}
        onSignedIn={(payload) => {
          applySignedIn(payload);
          navigate(postSignInPath(), { replace: true });
        }}
      />
    </AuthPageLayout>
  );
}

export function GoogleContactEmailRoute() {
  const { locale } = useLocale();
  const { httpClient } = useSession();

  const title = locale === "vi" ? "Thêm email liên hệ" : "Add a contact email";
  const subtitle =
    locale === "vi"
      ? "Hoàn tất thông tin liên hệ để tiếp tục với Google."
      : "Complete your contact details to continue with Google.";

  return (
    <AuthPageLayout title={title} subtitle={subtitle}>
      <GoogleContactEmailPage httpClient={httpClient} />
    </AuthPageLayout>
  );
}

export function GoogleLinkRoute() {
  const { locale } = useLocale();

  const title =
    locale === "vi"
      ? "Liên kết với tài khoản hiện có"
      : "Link to existing account";
  const subtitle =
    locale === "vi"
      ? "Xác nhận quyền sở hữu tài khoản TripMind trước khi liên kết Google."
      : "Verify your TripMind account before linking Google.";

  return (
    <AuthPageLayout title={title} subtitle={subtitle}>
      <GoogleLinkPage />
    </AuthPageLayout>
  );
}

export function PasswordRecoveryRequestRoute() {
  const { locale } = useLocale();
  const { httpClient } = useSession();

  const title = locale === "vi" ? "Đặt lại mật khẩu" : "Reset your password";
  const subtitle =
    locale === "vi"
      ? "Nhập email tài khoản của bạn. Chúng tôi sẽ gửi hướng dẫn nếu tài khoản đủ điều kiện."
      : "Enter your account email. We’ll send instructions if your account is eligible.";

  return (
    <AuthPageLayout title={title} subtitle={subtitle}>
      <PasswordRecoveryRequestPage httpClient={httpClient} />
    </AuthPageLayout>
  );
}

export function PasswordRecoverySentRoute() {
  const { locale } = useLocale();

  const title = locale === "vi" ? "Kiểm tra hộp thư" : "Check your inbox";
  const subtitle =
    locale === "vi"
      ? "Mở liên kết trong email để chọn mật khẩu mới."
      : "Open the link in your email to choose a new password.";

  return (
    <AuthPageLayout title={title} subtitle={subtitle}>
      <PasswordRecoverySentPage />
    </AuthPageLayout>
  );
}

export function PasswordResetRoute() {
  const { locale } = useLocale();
  const { httpClient, signOutLocal } = useSession();
  const navigate = useNavigate();

  const title = locale === "vi" ? "Tạo mật khẩu mới" : "Create a new password";
  const subtitle =
    locale === "vi"
      ? "Chọn mật khẩu mới cho tài khoản của bạn."
      : "Choose a new password for your account.";

  return (
    <AuthPageLayout title={title} subtitle={subtitle}>
      <PasswordResetPage
        httpClient={httpClient}
        onResetComplete={() => {
          signOutLocal("passwordReset");
          navigate("/signin", { replace: true });
        }}
      />
    </AuthPageLayout>
  );
}

export function AccountRoute() {
  const { account, httpClient, signOutLocal } = useSession();
  const { locale } = useLocale();
  const location = useLocation();
  const navigate = useNavigate();

  if (!account) return null;

  const businessActivated =
    (location.state as { businessActivated?: boolean } | null)
      ?.businessActivated === true;

  return (
    <AccountPage
      account={account}
      httpClient={httpClient}
      welcomeBanner={
        businessActivated
          ? businessActivationMessages[locale].welcomeBanner
          : undefined
      }
      onSignedOut={() => {
        signOutLocal("signedOut");
        navigate("/signin", { replace: true });
      }}
    />
  );
}

export function BusinessInvitationActivateRoute() {
  const { status, httpClient, applySignedIn } = useSession();
  const queryClient = useQueryClient();
  const navigate = useNavigate();

  return (
    <BusinessInvitationActivatePage
      httpClient={httpClient}
      isAuthenticated={status === "authenticated"}
      onActivated={(payload) => {
        queryClient.clear();
        applySignedIn(payload);
        navigate("/account", {
          replace: true,
          state: { businessActivated: true },
        });
      }}
    />
  );
}

export function AdminAccountsRoute() {
  const { status, account, httpClient } = useSession();
  return (
    <AdminAccountsPage
      httpClient={httpClient}
      sessionStatus={status}
      account={account}
    />
  );
}

export function AdminAccountDetailRoute() {
  const { status, account, httpClient } = useSession();
  return (
    <AdminAccountDetailPage
      httpClient={httpClient}
      sessionStatus={status}
      account={account}
    />
  );
}

export function AdminBusinessInvitationsRoute() {
  const { status, account, httpClient } = useSession();
  return (
    <AdminBusinessInvitationsPage
      httpClient={httpClient}
      sessionStatus={status}
      account={account}
    />
  );
}
