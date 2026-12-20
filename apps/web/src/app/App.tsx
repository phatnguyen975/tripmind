import { useCallback } from "react";
import { BrowserRouter, Route, Routes, useNavigate } from "react-router";
import {
  AdminPromotionDetailPage,
  AdminPromotionsPage,
} from "@/features/publishing";
import { AppShell } from "@/app/layouts/AppShell";
import { AppProviders } from "@/app/providers/AppProviders";
import { useSession } from "@/app/providers/SessionContext";
import {
  AccountRoute,
  AdminAccountDetailRoute,
  AdminAccountsRoute,
  AdminBusinessInvitationsRoute,
  BusinessInvitationActivateRoute,
  GoogleContactEmailRoute,
  GoogleLinkRoute,
  HomeRedirect,
  PasswordRecoveryRequestRoute,
  PasswordRecoverySentRoute,
  PasswordResetRoute,
  RegisterRoute,
  SignInRoute,
  VerifyRegistrationRoute,
} from "@/app/routes/accountRoutes";
import {
  DiscoverRoute,
  MyPlacesRoute,
  PlaceDetailsRoute,
} from "@/app/routes/placesRoutes";
import {
  AgentLimitsRoute,
  AgentRunRoute,
  NewPlanRoute,
  PlannerRoute,
  PlansRoute,
  ScheduleRoute,
  SharedScheduleEditRoute,
} from "@/app/routes/plansRoutes";
import {
  MomentsRoute,
  PostRoute,
  PromotionDetailRoute,
  PromotionsRoute,
} from "@/app/routes/publishingRoutes";
import {
  AdminStopReportDetailRoute,
  AdminStopReportsRoute,
  MyStopReportsRoute,
} from "@/app/routes/stopFeedbackRoutes";
import { RedirectIfAuthenticated, RequireAuth } from "@/app/routes/RouteGuards";
import { signOutSession } from "@/features/accounts";
import { CreditsPage } from "@/features/places";
import {
  GroupsRoute,
  GroupDetailsRoute,
  JoinRoute,
} from "@/app/routes/groupsRoutes";
import {
  AdminMemberReportsRoute,
  CompanionsRoute,
} from "@/app/routes/matchingRoutes";

function AdminPromotionsRoute() {
  const { status, account, httpClient } = useSession();
  return (
    <AdminPromotionsPage
      client={httpClient}
      viewerId={account?.id ?? null}
      isSignedIn={status === "authenticated"}
      isAdmin={status === "authenticated" && account?.role === "admin"}
    />
  );
}

function AdminPromotionDetailRoute() {
  const { status, account, httpClient } = useSession();
  return (
    <AdminPromotionDetailPage
      client={httpClient}
      viewerId={account?.id ?? null}
      isSignedIn={status === "authenticated"}
      isAdmin={status === "authenticated" && account?.role === "admin"}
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

        <Route path="/places" element={<DiscoverRoute />} />
        <Route path="/places/:placeId" element={<PlaceDetailsRoute />} />
        <Route path="/my-places" element={<MyPlacesRoute />} />
        <Route path="/moments" element={<MomentsRoute />} />
        <Route path="/moments/:postId" element={<PostRoute />} />
        <Route path="/promotions" element={<PromotionsRoute />} />
        <Route path="/promotions/:postId" element={<PromotionDetailRoute />} />
        <Route path="/credits" element={<CreditsPage />} />
        <Route path="/groups" element={<GroupsRoute />} />
        <Route path="/groups/:groupId" element={<GroupDetailsRoute />} />
        <Route path="/join" element={<JoinRoute />} />
        <Route path="/companions" element={<CompanionsRoute />} />
        <Route path="/plans" element={<PlansRoute />} />
        <Route path="/plans/new" element={<NewPlanRoute />} />
        <Route path="/plans/:sessionId" element={<PlannerRoute />} />
        <Route path="/plans/:sessionId/agent" element={<AgentRunRoute />} />
        <Route path="/schedules/:scheduleId" element={<ScheduleRoute />} />
        <Route
          path="/schedules/:scheduleId/edit"
          element={<SharedScheduleEditRoute />}
        />
        <Route path="/admin/accounts" element={<AdminAccountsRoute />} />
        <Route
          path="/admin/accounts/:accountId"
          element={<AdminAccountDetailRoute />}
        />
        <Route
          path="/admin/business-invitations"
          element={<AdminBusinessInvitationsRoute />}
        />
        <Route path="/admin/agent-limits" element={<AgentLimitsRoute />} />
        <Route path="/admin/stop-reports" element={<AdminStopReportsRoute />} />
        <Route
          path="/admin/member-reports"
          element={<AdminMemberReportsRoute />}
        />
        <Route
          path="/admin/stop-reports/:reportId"
          element={<AdminStopReportDetailRoute />}
        />
        <Route path="/admin/promotions" element={<AdminPromotionsRoute />} />
        <Route
          path="/admin/promotions/:postId"
          element={<AdminPromotionDetailRoute />}
        />
        <Route
          path="/business-invitations/activate"
          element={<BusinessInvitationActivateRoute />}
        />

        <Route
          path="/forgot-password"
          element={<PasswordRecoveryRequestRoute />}
        />
        <Route
          path="/forgot-password/sent"
          element={<PasswordRecoverySentRoute />}
        />
        <Route path="/reset-password" element={<PasswordResetRoute />} />

        <Route element={<RedirectIfAuthenticated />}>
          <Route path="/signin" element={<SignInRoute />} />
          <Route path="/register" element={<RegisterRoute />} />
          <Route
            path="/register/verify"
            element={<VerifyRegistrationRoute />}
          />
          <Route
            path="/google/contact-email"
            element={<GoogleContactEmailRoute />}
          />
          <Route path="/google/link" element={<GoogleLinkRoute />} />
        </Route>

        <Route element={<RequireAuth />}>
          <Route path="/account" element={<AccountRoute />} />
          <Route path="/stop-reports" element={<MyStopReportsRoute />} />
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
