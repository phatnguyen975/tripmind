import type { Ref } from "react";
import { Link } from "react-router";
import { useLocale } from "@/shared/i18n";
import { Panel } from "@/shared/ui";
import { stopFeedbackMessages } from "../locales/messages";

/** What a viewer without access sees in place of an administrator screen. */
export function AdminAccessState({
  access,
  heading,
}: {
  access: "signedOut" | "denied";
  heading: Ref<HTMLHeadingElement>;
}) {
  const { locale } = useLocale();
  const copy = stopFeedbackMessages[locale];
  const signedOut = access === "signedOut";

  return (
    <Panel className="mx-auto w-full max-w-xl space-y-3">
      <h1
        ref={heading}
        tabIndex={-1}
        className="text-3xl font-bold break-words"
      >
        {signedOut ? copy.admin.signInTitle : copy.accessDeniedTitle}
      </h1>
      <p>{signedOut ? copy.admin.signInBody : copy.accessDeniedBody}</p>
      {signedOut && (
        <div>
          <Link
            to="/signin"
            className="inline-flex min-h-11 items-center font-semibold text-[var(--route)] underline underline-offset-4"
          >
            {copy.admin.signInAction}
          </Link>
        </div>
      )}
    </Panel>
  );
}
