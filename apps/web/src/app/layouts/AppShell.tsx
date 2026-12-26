import { Contrast, Globe, LogOut, User } from "lucide-react";
import { DropdownMenu } from "radix-ui";
import { useMemo } from "react";
import { Link, NavLink, Outlet, useNavigate } from "react-router";
import { ReleaseRevisionIndicator } from "@/app/layouts/ReleaseRevisionIndicator";
import { useSession } from "@/app/providers/SessionContext";
import {
  adminAccountsMessages,
  businessInvitationMessages,
} from "@/features/accounts";
import { groupMessages } from "@/features/groups";
import { matchingMessages } from "@/features/matching";
import { getPlaceMessages } from "@/features/places";
import { agentLimitsMessages, plansMessages } from "@/features/plans";
import { publishingMessages } from "@/features/publishing";
import { stopFeedbackMessages } from "@/features/stop-feedback";
import { useLocale, type SupportedLocale } from "@/shared/i18n";
import { Select, SkipLink, useTheme, type ThemePreference } from "@/shared/ui";

function BrandWordmark() {
  return (
    <svg
      viewBox="0 0 155 32"
      role="img"
      aria-hidden="true"
      className="block h-8 w-[155px] max-w-none"
    >
      <rect width="32" height="32" rx="8" fill="#075c53" />
      <path
        d="M7 9h18M16 9v17"
        fill="none"
        stroke="#fff"
        strokeWidth="3"
        strokeLinecap="round"
      />
      <circle cx="7" cy="9" r="3" fill="#fff" />
      <circle cx="16" cy="26" r="3" fill="#fff" />
      <text
        x="40"
        y="24"
        fill="currentColor"
        fontFamily="system-ui, sans-serif"
        fontSize="23"
        fontWeight="750"
      >
        TripMind
      </text>
    </svg>
  );
}

export interface AppShellProps {
  onSignOut?: () => Promise<void> | void;
}

export function AppShell({ onSignOut }: AppShellProps) {
  const { t, locale, setLocale } = useLocale();
  const { theme, setTheme } = useTheme();
  const { status, account, signOutLocal, groupsDenied, plansDenied } =
    useSession();
  const navigate = useNavigate();

  const localeOptions = useMemo(
    () =>
      [
        { value: "vi", label: t("common.language.vi") },
        { value: "en", label: t("common.language.en") },
      ] as const,
    [t],
  );

  const themeOptions = useMemo(
    () =>
      [
        { value: "system", label: t("common.theme.system") },
        { value: "light", label: t("common.theme.light") },
        { value: "dark", label: t("common.theme.dark") },
      ] as const,
    [t],
  );

  const handleSignOut = async () => {
    if (onSignOut) {
      await onSignOut();
    } else {
      signOutLocal("signedOut");
      navigate("/signin", { replace: true });
    }
  };

  const accountInitial =
    account?.displayName.trim().charAt(0).toUpperCase() || "T";

  return (
    <>
      <SkipLink href="#main" label={t("common.skipToContent")} />

      <header className="border-b border-[var(--line)]/50 bg-[var(--surface)]">
        <div className="mx-auto flex w-full max-w-[94rem] flex-wrap items-center justify-between gap-x-1 gap-y-2 px-[var(--gutter)] py-2.5 sm:gap-x-2">
          <div className="flex flex-wrap items-center gap-1 sm:gap-2 md:gap-4">
            <Link
              to={status === "authenticated" ? "/account" : "/signin"}
              aria-label={t("common.brand")}
              className="inline-flex min-h-[44px] min-w-11 items-center rounded-[var(--radius-control)] text-[var(--text)] no-underline"
            >
              <span className="block w-8 overflow-hidden min-[30rem]:w-[155px]">
                <BrandWordmark />
              </span>
            </Link>

            <nav aria-label={t("common.mainNav")}>
              <NavLink
                to="/places"
                className={({ isActive }) =>
                  `inline-flex min-h-[44px] min-w-11 items-center justify-center rounded-[var(--radius-control)] px-1 text-sm font-semibold whitespace-nowrap no-underline hover:bg-[var(--soft)] sm:px-2 md:px-3 ${
                    isActive
                      ? "text-[var(--route)] underline decoration-2 underline-offset-8"
                      : "text-[var(--text)]"
                  }`
                }
              >
                {t("common.discover")}
              </NavLink>
              <NavLink
                to="/moments"
                className={({ isActive }) =>
                  `inline-flex min-h-[44px] min-w-11 items-center justify-center rounded-[var(--radius-control)] px-1 text-sm font-semibold whitespace-nowrap no-underline hover:bg-[var(--soft)] sm:px-2 md:px-3 ${isActive ? "text-[var(--route)] underline decoration-2 underline-offset-8" : "text-[var(--text)]"}`
                }
              >
                {publishingMessages[locale].nav}
              </NavLink>
              {status === "authenticated" && account?.role === "business" && (
                <NavLink
                  to="/promotions"
                  className={({ isActive }) =>
                    `inline-flex min-h-[44px] min-w-11 items-center justify-center rounded-[var(--radius-control)] px-1 text-sm font-semibold whitespace-nowrap no-underline hover:bg-[var(--soft)] sm:px-2 md:px-3 ${isActive ? "text-[var(--route)] underline decoration-2 underline-offset-8" : "text-[var(--text)]"}`
                  }
                >
                  {publishingMessages[locale].promotionsNav}
                </NavLink>
              )}
              {status === "authenticated" &&
                account?.role === "member" &&
                !groupsDenied && (
                  <NavLink
                    to="/groups"
                    className={({ isActive }) =>
                      `inline-flex min-h-[44px] min-w-11 items-center justify-center rounded-[var(--radius-control)] px-1 text-sm font-semibold whitespace-nowrap no-underline hover:bg-[var(--soft)] sm:px-2 md:px-3 ${isActive ? "text-[var(--route)] underline decoration-2 underline-offset-8" : "text-[var(--text)]"}`
                    }
                  >
                    {groupMessages[locale].nav}
                  </NavLink>
                )}
              {status === "authenticated" && account?.role === "member" && (
                <NavLink
                  to="/companions"
                  className={({ isActive }) =>
                    `inline-flex min-h-[44px] min-w-11 items-center justify-center rounded-[var(--radius-control)] px-1 text-sm font-semibold whitespace-nowrap no-underline hover:bg-[var(--soft)] sm:px-2 md:px-3 ${isActive ? "text-[var(--route)] underline decoration-2 underline-offset-8" : "text-[var(--text)]"}`
                  }
                >
                  {matchingMessages[locale].nav}
                </NavLink>
              )}
              {status === "authenticated" && account?.role === "member" && (
                <NavLink
                  to="/my-places"
                  className={({ isActive }) =>
                    `inline-flex min-h-[44px] min-w-11 items-center justify-center rounded-[var(--radius-control)] px-1 text-sm font-semibold whitespace-nowrap no-underline hover:bg-[var(--soft)] sm:px-2 md:px-3 ${isActive ? "text-[var(--route)] underline decoration-2 underline-offset-8" : "text-[var(--text)]"}`
                  }
                >
                  {getPlaceMessages(locale).myPlacesNav}
                </NavLink>
              )}
              {status === "authenticated" &&
                account?.role === "member" &&
                !plansDenied && (
                  <NavLink
                    to="/plans"
                    className={({ isActive }) =>
                      `inline-flex min-h-[44px] min-w-11 items-center justify-center rounded-[var(--radius-control)] px-1 text-sm font-semibold whitespace-nowrap no-underline hover:bg-[var(--soft)] sm:px-2 md:px-3 ${isActive ? "text-[var(--route)] underline decoration-2 underline-offset-8" : "text-[var(--text)]"}`
                    }
                  >
                    {plansMessages[locale].nav}
                  </NavLink>
                )}
              {status === "authenticated" && account?.role === "admin" && (
                <>
                  <NavLink
                    to="/admin/accounts"
                    className={({ isActive }) =>
                      `inline-flex min-h-[44px] min-w-11 items-center justify-center rounded-[var(--radius-control)] px-1 text-sm font-semibold no-underline hover:bg-[var(--soft)] sm:px-2 md:px-3 ${isActive ? "text-[var(--route)] underline decoration-2 underline-offset-8" : "text-[var(--text)]"}`
                    }
                  >
                    {adminAccountsMessages[locale].navLabel}
                  </NavLink>
                  <NavLink
                    to="/admin/business-invitations"
                    className={({ isActive }) =>
                      `inline-flex min-h-[44px] min-w-11 items-center justify-center rounded-[var(--radius-control)] px-1 text-sm font-semibold no-underline hover:bg-[var(--soft)] sm:px-2 md:px-3 ${isActive ? "text-[var(--route)] underline decoration-2 underline-offset-8" : "text-[var(--text)]"}`
                    }
                  >
                    {businessInvitationMessages[locale].navLabel}
                  </NavLink>
                  <NavLink
                    to="/admin/promotions"
                    className={({ isActive }) =>
                      `inline-flex min-h-[44px] min-w-11 items-center justify-center rounded-[var(--radius-control)] px-1 text-sm font-semibold no-underline hover:bg-[var(--soft)] sm:px-2 md:px-3 ${isActive ? "text-[var(--route)] underline decoration-2 underline-offset-8" : "text-[var(--text)]"}`
                    }
                  >
                    {publishingMessages[locale].moderationNav}
                  </NavLink>
                  <NavLink
                    to="/admin/agent-limits"
                    className={({ isActive }) =>
                      `inline-flex min-h-[44px] min-w-11 items-center justify-center rounded-[var(--radius-control)] px-1 text-sm font-semibold no-underline hover:bg-[var(--soft)] sm:px-2 md:px-3 ${isActive ? "text-[var(--route)] underline decoration-2 underline-offset-8" : "text-[var(--text)]"}`
                    }
                  >
                    {agentLimitsMessages[locale].navLink}
                  </NavLink>
                  <NavLink
                    to="/admin/stop-reports"
                    className={({ isActive }) =>
                      `inline-flex min-h-[44px] min-w-11 items-center justify-center rounded-[var(--radius-control)] px-1 text-sm font-semibold no-underline hover:bg-[var(--soft)] sm:px-2 md:px-3 ${isActive ? "text-[var(--route)] underline decoration-2 underline-offset-8" : "text-[var(--text)]"}`
                    }
                  >
                    {stopFeedbackMessages[locale].admin.navLink}
                  </NavLink>
                  <NavLink
                    to="/admin/member-reports"
                    className={({ isActive }) =>
                      `inline-flex min-h-[44px] min-w-11 items-center justify-center rounded-[var(--radius-control)] px-1 text-sm font-semibold no-underline hover:bg-[var(--soft)] sm:px-2 md:px-3 ${isActive ? "text-[var(--route)] underline decoration-2 underline-offset-8" : "text-[var(--text)]"}`
                    }
                  >
                    {matchingMessages[locale].adminReports.navLabel}
                  </NavLink>
                </>
              )}
            </nav>
          </div>

          <nav
            aria-label={t("common.preferences")}
            className="flex flex-wrap items-center gap-0 sm:gap-2"
          >
            <Select<SupportedLocale>
              ariaLabel={`${t("common.language")} · ${localeOptions.find((option) => option.value === locale)?.label}`}
              value={locale}
              options={localeOptions}
              onValueChange={setLocale}
              icon={<Globe size={20} />}
              hideValueOnMobile
            />

            <Select<ThemePreference>
              ariaLabel={`${t("common.theme")} · ${themeOptions.find((option) => option.value === theme)?.label}`}
              value={theme}
              options={themeOptions}
              onValueChange={setTheme}
              icon={<Contrast size={20} />}
              hideValueOnMobile
            />

            {status === "authenticated" && account ? (
              <DropdownMenu.Root>
                <DropdownMenu.Trigger asChild>
                  <button
                    type="button"
                    aria-label={`${t("common.accountMenu")} · ${account.displayName}`}
                    className="inline-flex h-11 w-11 cursor-pointer items-center justify-center rounded-full text-[var(--text)] hover:bg-[var(--soft)]"
                  >
                    {account.avatarUrl ? (
                      <img
                        src={account.avatarUrl}
                        alt=""
                        aria-hidden="true"
                        className="h-9 w-9 rounded-full border border-[var(--line)] object-cover"
                      />
                    ) : (
                      <span
                        aria-hidden="true"
                        className="grid h-9 w-9 place-items-center rounded-full border border-[var(--line)] bg-[var(--route)] text-xs font-bold text-[var(--on-route)]"
                      >
                        {accountInitial}
                      </span>
                    )}
                  </button>
                </DropdownMenu.Trigger>

                <DropdownMenu.Portal>
                  <DropdownMenu.Content
                    align="end"
                    sideOffset={6}
                    className="z-50 w-60 rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] p-1 text-[var(--text)] shadow-[var(--overlay-shadow)]"
                  >
                    <div className="px-3 py-2">
                      <p className="truncate text-sm font-semibold text-[var(--text)]">
                        {account.displayName}
                      </p>
                      {account.email ? (
                        <p
                          className="mt-0.5 overflow-hidden text-xs whitespace-nowrap text-[var(--muted)]"
                          style={{ textOverflow: '"..."' }}
                        >
                          {account.email}
                        </p>
                      ) : null}
                    </div>

                    <DropdownMenu.Separator className="my-1 h-px bg-[var(--line)]/60" />

                    <DropdownMenu.Group>
                      <DropdownMenu.Label className="px-3 py-1 text-xs font-medium text-[var(--muted)]">
                        {t("common.navigation")}
                      </DropdownMenu.Label>
                      <DropdownMenu.Item asChild>
                        <Link
                          to="/account"
                          className="flex min-h-[44px] items-center gap-2 rounded-[0.35rem] px-3 py-2 text-sm font-medium text-[var(--text)] no-underline outline-none data-[highlighted]:bg-[var(--soft)]"
                        >
                          <User size={16} aria-hidden="true" />
                          <span>{t("common.account")}</span>
                        </Link>
                      </DropdownMenu.Item>
                    </DropdownMenu.Group>

                    <DropdownMenu.Separator className="my-1 h-px bg-[var(--line)]/60" />

                    <DropdownMenu.Item
                      onSelect={() => {
                        void handleSignOut();
                      }}
                      className="flex min-h-[44px] cursor-pointer items-center gap-2 rounded-[0.35rem] px-3 py-2 text-sm font-medium text-[var(--error)] outline-none data-[highlighted]:bg-[var(--error-surface)]"
                    >
                      <LogOut size={16} aria-hidden="true" />
                      <span>{t("common.signOut")}</span>
                    </DropdownMenu.Item>
                  </DropdownMenu.Content>
                </DropdownMenu.Portal>
              </DropdownMenu.Root>
            ) : null}
          </nav>
        </div>
      </header>

      <main
        id="main"
        tabIndex={-1}
        className="mx-auto flex w-full max-w-[94rem] flex-1 flex-col justify-center px-[var(--gutter)] py-7 focus:outline-none sm:py-12"
      >
        <Outlet />
      </main>

      <footer className="border-t border-[var(--line)]/50 bg-[var(--surface)] text-sm text-[var(--muted)]">
        <div className="mx-auto flex w-full max-w-[94rem] flex-wrap items-center justify-between gap-2 px-[var(--gutter)] py-3">
          <span>{t("common.footer")}</span>
          <div className="flex flex-wrap items-center gap-x-4">
            <Link
              to="/credits"
              className="inline-flex min-h-11 items-center rounded-[var(--radius-control)] font-semibold text-[var(--route)] underline underline-offset-4"
            >
              {t("common.credits")}
            </Link>
            <ReleaseRevisionIndicator />
            <span>© {new Date().getFullYear()} TripMind</span>
          </div>
        </div>
      </footer>
    </>
  );
}
