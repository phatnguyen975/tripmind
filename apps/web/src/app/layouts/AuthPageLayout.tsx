import { useEffect, useRef, type ReactNode } from "react";
import { useLocation } from "react-router";
import { useLocale } from "@/shared/i18n";
import { Panel } from "@/shared/ui";

export interface AuthPageLayoutProps {
  title: string;
  subtitle: string;
  children: ReactNode;
}

/**
 * Reusable two-column authentication layout (intro + form card) for FEAT-001 screens.
 */
export function AuthPageLayout({
  title,
  subtitle,
  children,
}: AuthPageLayoutProps) {
  const { t } = useLocale();
  const headingRef = useRef<HTMLHeadingElement>(null);
  const location = useLocation();

  useEffect(() => {
    headingRef.current?.focus();
  }, [location.pathname]);

  return (
    <div className="mx-auto grid w-full max-w-[76rem] items-center gap-10 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)] lg:gap-12">
      <section className="max-w-[34rem] space-y-4">
        <span className="inline-block text-xs font-bold tracking-widest text-[var(--route)] uppercase">
          {t("auth.eyebrow")}
        </span>
        <h2 className="text-2xl leading-tight font-bold tracking-tight text-[var(--text)] sm:text-4xl">
          {t("auth.welcomeTitle")}
        </h2>
        <p className="max-w-[55ch] text-[var(--muted)]">
          {t("auth.welcomeBody")}
        </p>
        <div className="flex items-center gap-2.5 pt-2 text-sm font-semibold text-[var(--route)]">
          <span
            aria-hidden="true"
            className="block h-[2px] w-8 bg-[var(--route)]"
          />
          <span>{t("auth.routeLine")}</span>
        </div>
      </section>

      <Panel
        aria-labelledby="screen-title"
        className="w-full max-w-[34rem] border-[var(--line)] p-5 sm:p-8"
      >
        <h1
          ref={headingRef}
          id="screen-title"
          tabIndex={-1}
          className="text-2xl leading-snug font-bold tracking-tight text-[var(--text)]"
        >
          {title}
        </h1>
        <p className="mt-1.5 text-[var(--muted)]">{subtitle}</p>
        <div className="mt-6">{children}</div>
      </Panel>
    </div>
  );
}
