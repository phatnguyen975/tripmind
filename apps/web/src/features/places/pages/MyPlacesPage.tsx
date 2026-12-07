import { useEffect, useRef } from "react";
import { Link, useNavigate, useSearchParams } from "react-router";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { getPlaceMessages } from "../locales/messages";
import { VisitedTab } from "../ui/VisitedTab";
import { WantToGoTab } from "../ui/WantToGoTab";

export interface MyPlacesSessionUser {
  id: string;
  role: string;
}

export interface MyPlacesPageProps {
  httpClient: HttpClient;
  mapTileUrl: string;
  sessionStatus: "restoring" | "authenticated" | "unauthenticated";
  sessionUser: MyPlacesSessionUser | null;
}

type MyPlacesTab = "saved" | "visited";

function resolveTab(rawTab: string | null): MyPlacesTab {
  return rawTab === "visited" ? "visited" : "saved";
}

export function MyPlacesPage({
  httpClient,
  mapTileUrl,
  sessionStatus,
  sessionUser,
}: MyPlacesPageProps) {
  const { locale } = useLocale();
  const messages = getPlaceMessages(locale);
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const activeTab = resolveTab(searchParams.get("tab"));
  const headingRef = useRef<HTMLHeadingElement>(null);
  const hasMountedRef = useRef(false);

  useEffect(() => {
    if (sessionStatus === "unauthenticated") {
      document.title = `${messages.myPlacesSignedOutTitle} · TripMind`;
    } else if (
      sessionStatus === "authenticated" &&
      sessionUser?.role !== "member"
    ) {
      document.title = `${messages.myPlacesIneligibleTitle} · TripMind`;
    } else {
      const tabLabel =
        activeTab === "visited"
          ? messages.myPlacesTabVisited
          : messages.myPlacesTabSaved;
      document.title = `${messages.myPlacesTitle} · ${tabLabel} · TripMind`;
    }
  }, [activeTab, messages, sessionStatus, sessionUser?.role]);

  useEffect(() => {
    if (!hasMountedRef.current) {
      hasMountedRef.current = true;
      return;
    }
    headingRef.current?.focus();
  }, [activeTab, sessionStatus]);

  if (sessionStatus === "restoring") {
    return (
      <div className="mx-auto w-full max-w-[94rem]">
        <p role="status" className="text-sm text-[var(--muted)]">
          {messages.loading}
        </p>
      </div>
    );
  }

  if (sessionStatus === "unauthenticated" || !sessionUser) {
    return (
      <section className="mx-auto max-w-xl rounded-[var(--radius-surface)] border border-[var(--line)]/50 bg-[var(--surface)] p-6 shadow-sm">
        <h1
          ref={headingRef}
          tabIndex={-1}
          className="text-2xl font-bold text-[var(--text)] outline-none"
        >
          {messages.myPlacesSignedOutTitle}
        </h1>
        <p className="mt-2 text-sm text-[var(--muted)]">
          {messages.myPlacesSignedOutBody}
        </p>
        <div className="mt-5">
          <Link
            to="/signin"
            className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] bg-[var(--route)] px-4 py-2 text-sm font-semibold text-white no-underline hover:opacity-90"
          >
            {messages.signInPromptConfirm}
          </Link>
        </div>
      </section>
    );
  }

  if (sessionUser.role !== "member") {
    return (
      <section className="mx-auto max-w-xl rounded-[var(--radius-surface)] border border-[var(--line)]/50 bg-[var(--surface)] p-6 shadow-sm">
        <h1
          ref={headingRef}
          tabIndex={-1}
          className="text-2xl font-bold text-[var(--text)] outline-none"
        >
          {messages.myPlacesIneligibleTitle}
        </h1>
        <p className="mt-2 text-sm text-[var(--muted)]">
          {messages.myPlacesIneligibleBody}
        </p>
      </section>
    );
  }

  return (
    <div className="mx-auto w-full max-w-[94rem]">
      <div className="mb-6">
        <h1
          ref={headingRef}
          tabIndex={-1}
          className="text-3xl font-bold text-[var(--text)] outline-none"
        >
          {messages.myPlacesTitle}
        </h1>
        <p className="mt-1 text-sm text-[var(--muted)]">
          {messages.myPlacesIntro}
        </p>
      </div>

      <nav
        aria-label={messages.myPlacesTitle}
        className="mb-6 flex gap-2 border-b border-[var(--line)]/50"
      >
        <Link
          to="/my-places?tab=saved"
          aria-current={activeTab === "saved" ? "page" : undefined}
          className={`inline-flex min-h-[44px] items-center border-b-2 px-4 py-2 text-sm font-semibold no-underline ${
            activeTab === "saved"
              ? "border-[var(--route)] text-[var(--route)]"
              : "border-transparent text-[var(--muted)] hover:text-[var(--text)]"
          }`}
        >
          {messages.myPlacesTabSaved}
        </Link>
        <Link
          to="/my-places?tab=visited"
          aria-current={activeTab === "visited" ? "page" : undefined}
          className={`inline-flex min-h-[44px] items-center border-b-2 px-4 py-2 text-sm font-semibold no-underline ${
            activeTab === "visited"
              ? "border-[var(--route)] text-[var(--route)]"
              : "border-transparent text-[var(--muted)] hover:text-[var(--text)]"
          }`}
        >
          {messages.myPlacesTabVisited}
        </Link>
      </nav>

      <div id="my-places-tab-panel">
        {activeTab === "saved" ? (
          <WantToGoTab
            httpClient={httpClient}
            accountKey={sessionUser.id}
            onUnauthenticated={() => navigate("/signin", { replace: true })}
          />
        ) : (
          <VisitedTab
            httpClient={httpClient}
            accountKey={sessionUser.id}
            mapTileUrl={mapTileUrl}
            onUnauthenticated={() => navigate("/signin", { replace: true })}
          />
        )}
      </div>
    </div>
  );
}
