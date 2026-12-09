import type { ReactNode } from "react";
import { Link } from "react-router";
import { useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import { plansMessages } from "../locales/messages";
import { PlanStatePanel } from "./PlanStatePanel";
import type { PlanAccess } from "../model/planAccess";

const linkClass =
  "inline-flex min-h-11 items-center font-semibold text-[var(--route)] underline underline-offset-4";

/**
 * Shows the state page for the session and the page's first load, or the
 * page content once it can be shown.
 */
export function PlanAccessGate({
  access,
  load,
  onRetry,
  notFound,
  children,
}: {
  access: PlanAccess;
  load: "pending" | "error" | "denied" | "notFound" | "ready";
  onRetry: () => void;
  /** The page's own not-found page, for a resource that is missing or unreadable. */
  notFound?: { title: string; body: string; to: string; label: string };
  children: ReactNode;
}) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  if (access === "restoring" || (access === "eligible" && load === "pending")) {
    return <p role="status">{copy.loading}</p>;
  }
  if (access === "signedOut") {
    return (
      <PlanStatePanelLink
        title={copy.signInNeededTitle}
        body={copy.signInNeededBody}
        to="/signin"
        label={copy.signIn}
      />
    );
  }
  if (access === "ineligible" || load === "denied") {
    return (
      <PlanStatePanelLink
        title={copy.ineligibleTitle}
        body={copy.ineligibleBody}
        to="/places"
        label={copy.discover}
      />
    );
  }
  if (load === "notFound" && notFound) {
    return <PlanStatePanelLink {...notFound} />;
  }
  if (load === "error") {
    return (
      <PlanStatePanel
        role="alert"
        title={copy.serverErrorTitle}
        body={copy.serverErrorBody}
        action={<Button onClick={onRetry}>{copy.tryAgain}</Button>}
      />
    );
  }
  return <>{children}</>;
}

function PlanStatePanelLink({
  title,
  body,
  to,
  label,
}: {
  title: string;
  body: string;
  to: string;
  label: string;
}) {
  return (
    <PlanStatePanel
      title={title}
      body={body}
      action={
        <Link to={to} className={linkClass}>
          {label}
        </Link>
      }
    />
  );
}
