import { useEffect, useRef } from "react";
import { Link } from "react-router";
import { useLocale } from "@/shared/i18n";
import { Panel } from "@/shared/ui";
import { creditSources, creditsMessages } from "../locales/credits";

export function CreditsPage() {
  const { locale, t } = useLocale();
  const messages = creditsMessages[locale];
  const title = t("common.credits");
  const headingRef = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    headingRef.current?.focus();
  }, []);

  useEffect(() => {
    const previousTitle = document.title;
    document.title = `${title} · TripMind`;
    return () => {
      document.title = previousTitle;
    };
  }, [title]);

  return (
    <div className="mx-auto w-full max-w-[44rem] space-y-5">
      <div className="space-y-2">
        <h1
          ref={headingRef}
          tabIndex={-1}
          className="text-[length:var(--font-title)] leading-tight font-bold text-[var(--text)]"
        >
          {title}
        </h1>
        <p className="text-[var(--muted)]">{messages.intro}</p>
      </div>

      <ul className="space-y-3">
        {creditSources.map(({ name, href, description }) => (
          <li key={name}>
            <Panel>
              <h2 className="text-lg leading-snug font-semibold">
                <a
                  href={href}
                  className="inline-flex min-h-11 max-w-full items-center rounded-[var(--radius-control)] wrap-anywhere text-[var(--route)] underline underline-offset-4"
                >
                  {name}
                </a>
              </h2>
              <p className="wrap-anywhere text-[var(--muted)]">
                {description[locale]}
              </p>
            </Panel>
          </li>
        ))}
      </ul>

      <Link
        to="/places"
        className="inline-flex min-h-11 items-center rounded-[var(--radius-control)] font-semibold text-[var(--route)] underline underline-offset-4"
      >
        {messages.backToDiscover}
      </Link>
    </div>
  );
}
