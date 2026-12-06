import { Navigate, Outlet } from "react-router";
import { useSession } from "@/app/providers/SessionContext";
import { postSignInPath } from "@/app/routes/postSignIn";
import { useLocale } from "@/shared/i18n";
import { Spinner } from "@/shared/ui";

function RestoringFallback() {
  const { t } = useLocale();
  return (
    <div className="grid min-h-[40dvh] place-items-center">
      <Spinner label={t("common.restoringSession")} />
    </div>
  );
}

export function RequireAuth() {
  const { status } = useSession();

  if (status === "restoring") {
    return <RestoringFallback />;
  }
  if (status === "unauthenticated") {
    return <Navigate to="/signin" replace />;
  }
  return <Outlet />;
}

export function RedirectIfAuthenticated() {
  const { status } = useSession();

  if (status === "restoring") {
    return <RestoringFallback />;
  }
  if (status === "authenticated") {
    return <Navigate to={postSignInPath()} replace />;
  }
  return <Outlet />;
}
