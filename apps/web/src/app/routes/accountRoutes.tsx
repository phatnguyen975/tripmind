import { Navigate, useNavigate } from "react-router";
import { AuthPageLayout } from "@/app/layouts/AuthPageLayout";
import { useSession } from "@/app/providers/SessionContext";
import {
  AccountPage,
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
        onSignedIn={(payload) => {
          applySignedIn(payload);
          navigate("/account", { replace: true });
        }}
      />
    </AuthPageLayout>
  );
}

export function RegisterRoute() {
  const { locale } = useLocale();
  const { httpClient } = useSession();

  const title = locale === "vi" ? "Tạo tài khoản" : "Create account";
  const subtitle =
    locale === "vi"
      ? "Đăng ký tài khoản TripMind bằng email của bạn."
      : "Register a TripMind account with your email.";

  return (
    <AuthPageLayout title={title} subtitle={subtitle}>
      <RegisterPage httpClient={httpClient} />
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
        onSignedIn={(payload) => {
          applySignedIn(payload);
          navigate("/account", { replace: true });
        }}
      />
    </AuthPageLayout>
  );
}

export function AccountRoute() {
  const { account, httpClient, signOutLocal } = useSession();
  const navigate = useNavigate();

  if (!account) return null;

  return (
    <AccountPage
      account={account}
      httpClient={httpClient}
      onSignedOut={() => {
        signOutLocal("signedOut");
        navigate("/signin", { replace: true });
      }}
    />
  );
}
