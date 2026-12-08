import { useEffect, useRef } from "react";
import { Link } from "react-router";
import type { HttpClient, SessionAccount } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Panel, Spinner } from "@/shared/ui";
import { businessInvitationMessages } from "../locales/businessInvitationsMessages";

export interface AdminBusinessInvitationsPageProps {
  httpClient: HttpClient;
  sessionStatus: "restoring" | "authenticated" | "unauthenticated";
  account: SessionAccount | null;
}

export function AdminBusinessInvitationsPage({
  sessionStatus,
  account,
}: AdminBusinessInvitationsPageProps) {
  const { locale } = useLocale();
  const copy = businessInvitationMessages[locale];
  const headingRef = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    document.title = copy.documentTitle;
    headingRef.current?.focus();
  }, [copy.documentTitle, sessionStatus, account?.role]);

  if (sessionStatus === "restoring") {
    return (
      <div className="grid min-h-[40dvh] place-items-center">
        <Spinner label={copy.loadingList} />
      </div>
    );
  }

  if (sessionStatus === "unauthenticated" || !account) {
    return (
      <section className="mx-auto my-8 max-w-lg px-4">
        <Panel className="space-y-4 p-6 text-center">
          <h1
            id="page-heading"
            ref={headingRef}
            tabIndex={-1}
            className="text-xl font-bold text-[var(--text)] outline-none"
          >
            {copy.unauthenticatedTitle}
          </h1>
          <p className="text-sm text-[var(--muted)]">
            {copy.unauthenticatedBody}
          </p>
          <div>
            <Link
              to="/signin"
              className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] bg-[var(--route)] px-4 py-2 text-sm font-semibold text-white no-underline hover:opacity-90"
            >
              {copy.signInAction}
            </Link>
          </div>
        </Panel>
      </section>
    );
  }

  if (account.role !== "admin") {
    return (
      <section className="mx-auto my-8 max-w-lg px-4">
        <Panel className="space-y-4 p-6 text-center">
          <h1
            id="page-heading"
            ref={headingRef}
            tabIndex={-1}
            className="text-xl font-bold text-[var(--text)] outline-none"
          >
            {copy.forbiddenTitle}
          </h1>
          <p className="text-sm text-[var(--muted)]">{copy.forbiddenBody}</p>
          <div>
            <Link
              to="/account"
              className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] bg-[var(--route)] px-4 py-2 text-sm font-semibold text-white no-underline hover:opacity-90"
            >
              {copy.goToAccountAction}
            </Link>
          </div>
        </Panel>
      </section>
    );
  }

  return (
    <section className="mx-auto w-full max-w-[94rem] px-[var(--gutter)] py-6">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1
            id="page-heading"
            ref={headingRef}
            tabIndex={-1}
            className="text-2xl font-bold text-[var(--text)] outline-none"
          >
            {copy.pageTitle}
          </h1>
          <p className="mt-1 text-sm text-[var(--muted)]">
            {copy.pageSubtitle}
          </p>
        </div>
      </div>
    </section>
  );
}
