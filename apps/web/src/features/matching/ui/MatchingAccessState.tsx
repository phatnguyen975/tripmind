import { Link } from "react-router";
import { useLocale } from "@/shared/i18n";
import { Panel } from "@/shared/ui";
import { matchingMessages } from "../locales/messages";

export interface MatchingAccessStateProps {
  kind: "signedOut" | "forbidden";
  signInBody?: string;
  forbiddenBody?: string;
}

export function MatchingAccessState({
  kind,
  signInBody,
  forbiddenBody,
}: MatchingAccessStateProps) {
  const { locale } = useLocale();
  const msg = matchingMessages[locale].access;

  return (
    <Panel className="mx-auto w-full max-w-[48rem] space-y-4">
      <div className="space-y-1.5">
        <h1 className="text-2xl font-bold text-[var(--text)]">
          {kind === "signedOut" ? msg.signInTitle : msg.forbiddenTitle}
        </h1>
        <p className="text-sm text-[var(--muted)]">
          {kind === "signedOut"
            ? (signInBody ?? msg.signInBody)
            : (forbiddenBody ?? msg.forbiddenBody)}
        </p>
      </div>
      {kind === "signedOut" ? (
        <Link
          to="/signin"
          className="inline-flex min-h-[44px] min-w-[44px] items-center justify-center rounded-[var(--radius-control)] border border-[var(--action)] bg-[var(--action)] px-3.5 py-2 font-semibold text-[var(--on-action)] no-underline hover:brightness-90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--focus)]"
        >
          {msg.signInAction}
        </Link>
      ) : null}
    </Panel>
  );
}
