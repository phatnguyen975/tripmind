import { ChevronDown, Contrast, Globe, LogOut, User } from "lucide-react";
import { DropdownMenu } from "radix-ui";
import { useMemo } from "react";
import { Link, Outlet, useNavigate } from "react-router";
import { useSession } from "@/app/providers/SessionContext";
import { useLocale, type SupportedLocale } from "@/shared/i18n";
import { Select, SkipLink, useTheme, type ThemePreference } from "@/shared/ui";

function BrandWordmark() {
  return (
    <svg
      viewBox="0 0 155 32"
      role="img"
      aria-hidden="true"
      className="block h-8 w-auto max-w-[40vw]"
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
  const { status, account, signOutLocal } = useSession();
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

  return (
    <>
      <SkipLink href="#main" label={t("common.skipToContent")} />

      <header className="border-b border-[var(--line)]/50 bg-[var(--surface)]">
        <div className="mx-auto flex w-full max-w-[94rem] flex-wrap items-center justify-between gap-2 px-[var(--gutter)] py-2.5">
          <Link
            to={status === "authenticated" ? "/account" : "/signin"}
            aria-label={t("common.brand")}
            className="inline-flex min-h-[44px] items-center rounded-[var(--radius-control)] text-[var(--text)] no-underline"
          >
            <BrandWordmark />
          </Link>

          <nav
            aria-label={t("common.preferences")}
            className="flex flex-wrap items-center gap-1.5 sm:gap-2"
          >
            <Select<SupportedLocale>
              ariaLabel={t("common.language")}
              value={locale}
              options={localeOptions}
              onValueChange={setLocale}
              icon={<Globe size={20} />}
              hideValueOnMobile
            />

            <Select<ThemePreference>
              ariaLabel={t("common.theme")}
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
                    className="inline-flex min-h-[44px] min-w-[44px] cursor-pointer items-center gap-1.5 rounded-[var(--radius-control)] border border-[var(--line)]/60 bg-[var(--surface)] px-3 py-2 text-sm font-semibold text-[var(--text)] hover:bg-[var(--soft)]"
                  >
                    <User size={18} aria-hidden="true" />
                    <span className="max-w-[9rem] truncate">
                      {account.displayName}
                    </span>
                    <ChevronDown size={16} aria-hidden="true" />
                  </button>
                </DropdownMenu.Trigger>

                <DropdownMenu.Portal>
                  <DropdownMenu.Content
                    align="end"
                    sideOffset={6}
                    className="z-50 min-w-[11rem] rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] p-1 text-[var(--text)] shadow-[var(--overlay-shadow)]"
                  >
                    <DropdownMenu.Item asChild>
                      <Link
                        to="/account"
                        className="flex min-h-[44px] items-center gap-2 rounded-[0.35rem] px-3 py-2 text-sm font-medium text-[var(--text)] no-underline outline-none data-[highlighted]:bg-[var(--soft)]"
                      >
                        <User size={16} aria-hidden="true" />
                        <span>{t("common.account")}</span>
                      </Link>
                    </DropdownMenu.Item>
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
        className="mx-auto flex w-full max-w-[94rem] flex-1 flex-col justify-center px-[var(--gutter)] py-7 sm:py-12"
      >
        <Outlet />
      </main>

      <footer className="border-t border-[var(--line)]/50 bg-[var(--surface)] text-sm text-[var(--muted)]">
        <div className="mx-auto flex w-full max-w-[94rem] flex-wrap items-center justify-between gap-2 px-[var(--gutter)] py-5">
          <span>{t("common.footer")}</span>
          <span>© {new Date().getFullYear()} TripMind</span>
        </div>
      </footer>
    </>
  );
}
