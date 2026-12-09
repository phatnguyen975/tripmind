import { useEffect, useRef } from "react";
import { Link } from "react-router";
import type { HttpClient, SessionAccount } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Panel, Spinner } from "@/shared/ui";
import { adminAccountsMessages } from "../locales/adminAccountsMessages";

export interface AdminAccountsPageProps {
  httpClient: HttpClient;
  sessionStatus: "restoring" | "authenticated" | "unauthenticated";
  account: SessionAccount | null;
}

export function AdminAccountsPage({
  sessionStatus,
  account,
}: AdminAccountsPageProps) {
  const { locale, t } = useLocale();
  const copy = adminAccountsMessages[locale];
  const headingRef = useRef<HTMLHeadingElement>(null);

  const isAdmin =
    sessionStatus === "authenticated" && account?.role === "admin";

  useEffect(() => {
    document.title = copy.documentTitle;
    headingRef.current?.focus();
  }, [copy.documentTitle, sessionStatus, account?.role]);

  if (sessionStatus === "restoring") {
    return (
      <div className="grid min-h-[40dvh] place-items-center">
        <Spinner label={t("common.restoringSession")} />
      </div>
    );
  }

  if (sessionStatus === "unauthenticated") {
    return (
      <div className="mx-auto w-full max-w-xl">
        <Panel>
          <h1
            id="page-heading"
            ref={headingRef}
            tabIndex={-1}
            className="text-xl font-bold text-[var(--text)] outline-none"
          >
            {copy.unauthenticatedTitle}
          </h1>
          <p className="mt-2 text-sm text-[var(--muted)]">
            {copy.unauthenticatedBody}
          </p>
          <div className="mt-4">
            <Link
              to="/signin"
              className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] bg-[var(--route)] px-4 py-2 text-sm font-semibold text-[var(--on-route)] no-underline hover:opacity-90"
            >
              {copy.signInLink}
            </Link>
          </div>
        </Panel>
      </div>
    );
  }

  if (!isAdmin) {
    return (
      <div className="mx-auto w-full max-w-xl">
        <Panel>
          <h1
            id="page-heading"
            ref={headingRef}
            tabIndex={-1}
            className="text-xl font-bold text-[var(--text)] outline-none"
          >
            {copy.forbiddenTitle}
          </h1>
          <p className="mt-2 text-sm text-[var(--muted)]">
            {copy.forbiddenBody}
          </p>
          <div className="mt-4">
            <Link
              to="/account"
              className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] bg-[var(--route)] px-4 py-2 text-sm font-semibold text-[var(--on-route)] no-underline hover:opacity-90"
            >
              {copy.backHomeLink}
            </Link>
          </div>
        </Panel>
      </div>
    );
  }

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-6">
      <header>
        <h1
          id="page-heading"
          ref={headingRef}
          tabIndex={-1}
          className="text-2xl font-bold text-[var(--text)] outline-none"
        >
          {copy.pageTitle}
        </h1>
        <p className="mt-1 text-sm text-[var(--muted)]">{copy.pageSubtitle}</p>
      </header>
    </div>
  );
}
