import { useCallback } from "react";
import {
  BrowserRouter,
  Navigate,
  Route,
  Routes,
  useNavigate,
} from "react-router";
import { AppShell } from "@/app/layouts/AppShell";
import { AuthPageLayout } from "@/app/layouts/AuthPageLayout";
import { AppProviders } from "@/app/providers/AppProviders";
import { useSession } from "@/app/providers/SessionContext";
import { RedirectIfAuthenticated, RequireAuth } from "@/app/routes/RouteGuards";
import {
  AccountPage,
  RegisterPage,
  SignInPage,
  signOutSession,
  VerifyRegistrationPage,
} from "@/features/accounts";
import { useLocale } from "@/shared/i18n";

function HomeRedirect() {
  const { status } = useSession();
  if (status === "authenticated") {
    return <Navigate to="/account" replace />;
  }
  return <Navigate to="/signin" replace />;
}

function SignInRoute() {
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

function RegisterRoute() {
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

function VerifyRegistrationRoute() {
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

function AccountRoute() {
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

export function AppRoutes() {
  const { httpClient, signOutLocal } = useSession();
  const navigate = useNavigate();

  const handleShellSignOut = useCallback(async () => {
    try {
      await signOutSession(httpClient);
    } finally {
      signOutLocal("signedOut");
      navigate("/signin", { replace: true });
    }
  }, [httpClient, navigate, signOutLocal]);

  return (
    <Routes>
      <Route element={<AppShell onSignOut={handleShellSignOut} />}>
        <Route path="/" element={<HomeRedirect />} />

        <Route element={<RedirectIfAuthenticated />}>
          <Route path="/signin" element={<SignInRoute />} />
          <Route path="/register" element={<RegisterRoute />} />
          <Route
            path="/register/verify"
            element={<VerifyRegistrationRoute />}
          />
        </Route>

        <Route element={<RequireAuth />}>
          <Route path="/account" element={<AccountRoute />} />
        </Route>

        <Route path="*" element={<HomeRedirect />} />
      </Route>
    </Routes>
  );
}

export default function App() {
  return (
    <BrowserRouter>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </BrowserRouter>
  );
}
