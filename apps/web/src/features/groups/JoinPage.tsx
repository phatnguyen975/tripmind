import { useEffect, useRef, useState, type ReactNode } from "react";
import { Link, useLocation, useNavigate } from "react-router";
import { useLocale } from "@/shared/i18n";
import { Panel, Spinner } from "@/shared/ui";
import type { GroupsPageProps } from "./GroupsPage";
import { groupMessages } from "./messages";
import {
  captureInvitationFragment,
  clearPendingInvitation,
  readPendingInvitation,
} from "./pendingInvitation";

type Terminal = "unusable" | "full" | "ineligible";

const linkButton =
  "inline-flex min-h-[44px] min-w-[44px] items-center justify-center rounded-[var(--radius-control)] border px-3.5 py-2 font-semibold no-underline";
const primaryLink = `${linkButton} border-[var(--action)] bg-[var(--action)] text-[var(--on-action)] hover:brightness-90`;
const secondaryLink = `${linkButton} border-[var(--line)] bg-[var(--surface)] text-[var(--text)] hover:bg-[var(--soft)]`;

function readFragment(hash: string) {
  const outcome = hash.length > 1 ? captureInvitationFragment(hash) : "none";
  return {
    token: readPendingInvitation(),
    terminal: outcome === "invalid" ? ("unusable" as const) : null,
  };
}

export function JoinPage({ status, account, denied }: GroupsPageProps) {
  const { locale } = useLocale();
  const copy = groupMessages[locale];
  const location = useLocation();
  const navigate = useNavigate();
  const heading = useRef<HTMLHeadingElement>(null);
  // The fragment is read in the first render, so the outcome is known before
  // the session is restored; the address is cleaned up in the effect below.
  const [invitation, setInvitation] = useState<{
    token: string | null;
    terminal: Terminal | null;
  }>(() => readFragment(location.hash));
  const handledHash = useRef(location.hash);
  const { hash, pathname, search } = location;
  useEffect(() => {
    if (hash === "") {
      handledHash.current = "";
      return;
    }
    if (hash !== handledHash.current) {
      handledHash.current = hash;
      setInvitation(readFragment(hash));
    }
    navigate({ pathname, search }, { replace: true });
  }, [hash, pathname, search, navigate]);

  const { token, terminal } = invitation;
  const nonMember =
    status === "authenticated" && (account?.role !== "member" || denied);
  // An account that cannot use groups keeps seeing this state, because the
  // pending invitation is cleared from storage but not from this render.
  const showing: Terminal | null =
    terminal ?? (nonMember && token ? "ineligible" : null);
  useEffect(() => {
    if (nonMember && token) clearPendingInvitation();
  }, [nonMember, token]);

  let title: string = copy.joinTitle;
  let body: ReactNode;
  if (showing === "unusable") {
    title = copy.unusableTitle;
    body = (
      <StateBody copy={copy.unusableCopy}>
        <Link to="/groups" className={secondaryLink}>
          {copy.joinGoGroups}
        </Link>
      </StateBody>
    );
  } else if (showing === "ineligible") {
    title = copy.ineligibleTitle;
    body = <StateBody copy={copy.ineligibleCopy} />;
  } else if (token === null) {
    title = copy.noInvitation;
    body = (
      <StateBody copy={copy.noInvitationCopy}>
        <Link to="/groups" className={secondaryLink}>
          {copy.joinGoGroups}
        </Link>
      </StateBody>
    );
  } else if (status === "restoring") {
    body = <Spinner label={copy.joinLoading} />;
  } else if (status === "unauthenticated") {
    title = copy.joinSignedOut;
    body = (
      <StateBody copy={copy.joinSignedOutCopy}>
        <Link to="/signin" className={primaryLink}>
          {copy.signIn}
        </Link>
        <Link to="/register" className={secondaryLink}>
          {copy.createAccount}
        </Link>
      </StateBody>
    );
  } else {
    body = <Spinner label={copy.joinLoading} />;
  }

  useEffect(() => {
    heading.current?.focus();
  }, []);
  useEffect(() => {
    document.title = `${title} · TripMind`;
  }, [title]);

  return (
    <section className="mx-auto w-full max-w-xl space-y-6">
      <h1
        ref={heading}
        tabIndex={-1}
        className="break-words text-3xl font-bold"
      >
        {title}
      </h1>
      {body}
    </section>
  );
}

function StateBody({ copy, children }: { copy: string; children?: ReactNode }) {
  return (
    <Panel className="space-y-4">
      <p>{copy}</p>
      {children && <div className="flex flex-wrap gap-3">{children}</div>}
    </Panel>
  );
}
