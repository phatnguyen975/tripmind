import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Link, useLocation, useNavigate } from "react-router";
import { useLocale } from "@/shared/i18n";
import { Button, Panel, Spinner } from "@/shared/ui";
import { acceptInvitation, previewInvitation } from "./api";
import type { GroupsPageProps } from "./GroupsPage";
import { classifyJoinFailure, type JoinFailure } from "./joinFailure";
import { formatMemberCount, groupMessages } from "./messages";
import {
  captureInvitationFragment,
  clearPendingInvitation,
  readPendingInvitation,
} from "./pendingInvitation";

const linkButton =
  "inline-flex min-h-[44px] min-w-[44px] items-center justify-center rounded-[var(--radius-control)] border px-3.5 py-2 font-semibold no-underline";
const primaryLink = `${linkButton} border-[var(--action)] bg-[var(--action)] text-[var(--on-action)] hover:brightness-90`;
const secondaryLink = `${linkButton} border-[var(--line)] bg-[var(--surface)] text-[var(--text)] hover:bg-[var(--soft)]`;

function readFragment(hash: string) {
  const outcome = hash.length > 1 ? captureInvitationFragment(hash) : "none";
  return {
    token: readPendingInvitation(),
    invalid: outcome === "invalid",
  };
}

// These outcomes end the invitation: the token is cleared and the page shows
// a state with no group details.
const endsInvitation = (failure: JoinFailure | null) =>
  failure?.kind === "unusable" ||
  failure?.kind === "full" ||
  failure?.kind === "ineligible";

export function JoinPage({
  status,
  account,
  client,
  denied,
  denyGroups,
  signOutLocal,
  isCurrent,
}: GroupsPageProps) {
  const { locale } = useLocale();
  const copy = groupMessages[locale];
  const location = useLocation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const heading = useRef<HTMLHeadingElement>(null);
  const joining = useRef(false);
  const [joinPending, setJoinPending] = useState(false);
  // A join failure belongs to the account that attempted it; /join is not
  // keyed by the session, so a failure is ignored once another account is
  // current.
  const [attempt, setAttempt] = useState<{
    accountId: string;
    failure: JoinFailure;
  } | null>(null);
  // The fragment is read in the first render, so the outcome is known before
  // the session is restored; the address is cleaned up in the effect below.
  const [invitation, setInvitation] = useState(() => ({
    ...readFragment(location.hash),
    capture: 0,
  }));
  const handledHash = useRef(location.hash);
  // The number of the invitation capture on screen, readable from a join that
  // is still waiting for its answer.
  const captureNumber = useRef(0);
  const { hash, pathname, search } = location;
  useEffect(() => {
    if (hash === "") {
      handledHash.current = "";
      return;
    }
    if (hash !== handledHash.current) {
      handledHash.current = hash;
      // A fragment that arrives on an open page starts a new capture, so the
      // preview and any failure of the earlier invitation are dropped.
      const captured = readFragment(hash);
      captureNumber.current += 1;
      setInvitation({ ...captured, capture: captureNumber.current });
      setAttempt(null);
    }
    navigate({ pathname, search }, { replace: true });
  }, [hash, pathname, search, navigate]);

  const { token, invalid, capture } = invitation;
  const id = account?.id ?? "";
  const nonMember =
    status === "authenticated" && (account?.role !== "member" || denied);
  const eligible = status === "authenticated" && !nonMember;
  // An account that cannot use groups keeps seeing this state, because the
  // pending invitation is cleared from storage but not from this render.
  const blocked = invalid || (nonMember && token !== null);
  // The query key carries no token, only the number of the capture it belongs
  // to, so each captured fragment is previewed once. The token is read from
  // this tab's storage when the request is made, and the result is neither
  // cached nor retried.
  const preview = useQuery({
    queryKey: ["groups", id, "join-preview", capture],
    queryFn: ({ signal }) => {
      const pending = readPendingInvitation();
      if (pending === null) throw new Error("No pending invitation");
      return previewInvitation(client, pending, signal);
    },
    enabled: eligible && token !== null && !blocked,
    retry: false,
    gcTime: 0,
    staleTime: Infinity,
    refetchOnReconnect: false,
  });
  const previewError = preview.error;
  const previewFailure = useMemo(
    () => (previewError ? classifyJoinFailure(previewError) : null),
    [previewError],
  );
  const joinFailure = attempt?.accountId === id ? attempt.failure : null;
  const failure = joinFailure ?? previewFailure;

  // The effects of a failed preview run once per failure. A failed join runs
  // its own effects once, where the failure is caught.
  const handledPreviewFailure = useRef<JoinFailure | null>(null);
  useEffect(() => {
    if (!previewFailure || handledPreviewFailure.current === previewFailure)
      return;
    handledPreviewFailure.current = previewFailure;
    if (!isCurrent()) return;
    if (endsInvitation(previewFailure)) clearPendingInvitation();
    if (previewFailure.kind === "ineligible" && id) denyGroups(id);
    if (previewFailure.kind === "expired") signOutLocal("sessionExpired");
  }, [previewFailure, id, isCurrent, denyGroups, signOutLocal]);
  useEffect(() => {
    if (nonMember && token) clearPendingInvitation();
  }, [nonMember, token]);

  const join = async () => {
    const pending = readPendingInvitation();
    if (pending === null || joining.current) return;
    joining.current = true;
    setJoinPending(true);
    setAttempt(null);
    const attemptedBy = id;
    const startedWith = captureNumber.current;
    // A newer link may arrive while this join waits. Its answer belongs to the
    // link that was sent, so it must not touch the one now on screen.
    const superseded = () => captureNumber.current !== startedWith;
    try {
      const { alreadyMember, group } = await acceptInvitation(client, pending);
      if (!isCurrent()) return;
      if (!superseded() || readPendingInvitation() === pending)
        clearPendingInvitation();
      queryClient.setQueryData(["groups", id, "detail", group.groupId], group);
      void queryClient.invalidateQueries({ queryKey: ["groups", id, "list"] });
      navigate(`/groups/${encodeURIComponent(group.groupId)}`, {
        state: {
          joined: {
            kind: alreadyMember ? "already" : "joined",
            name: group.name,
          },
        },
      });
    } catch (error) {
      if (!isCurrent()) return;
      const failed = classifyJoinFailure(error);
      // Who the account is does not depend on the link: these two still apply.
      if (failed.kind === "ineligible") denyGroups(attemptedBy);
      if (failed.kind === "expired") signOutLocal("sessionExpired");
      if (superseded()) return;
      if (endsInvitation(failed)) clearPendingInvitation();
      if (failed.kind !== "expired")
        setAttempt({ accountId: attemptedBy, failure: failed });
    } finally {
      joining.current = false;
      setJoinPending(false);
    }
  };
  const decline = () => {
    clearPendingInvitation();
    navigate("/groups");
  };
  const tryAgain = () => {
    if (joinFailure) void join();
    else void preview.refetch();
  };

  const groupsLink = (
    <Link to="/groups" className={secondaryLink}>
      {copy.joinGoGroups}
    </Link>
  );
  const loading = (
    <p role="status">
      <Spinner label={copy.joinLoading} />
    </p>
  );
  let view: string;
  let title: string = copy.joinTitle;
  let body: ReactNode;
  if (invalid || failure?.kind === "unusable") {
    view = "unusable";
    title = copy.unusableTitle;
    body = <StateBody copy={copy.unusableCopy}>{groupsLink}</StateBody>;
  } else if (blocked || failure?.kind === "ineligible") {
    view = "ineligible";
    title = copy.ineligibleTitle;
    body = <StateBody copy={copy.ineligibleCopy} />;
  } else if (failure?.kind === "full") {
    view = "full";
    title = copy.fullTitle;
    body = <StateBody copy={copy.fullCopy}>{groupsLink}</StateBody>;
  } else if (token === null) {
    view = "none";
    title = copy.noInvitation;
    body = <StateBody copy={copy.noInvitationCopy}>{groupsLink}</StateBody>;
  } else if (status === "restoring") {
    view = "restoring";
    body = loading;
  } else if (status === "unauthenticated" || failure?.kind === "expired") {
    view = "signedOut";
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
  } else if (preview.isFetching && !preview.data) {
    view = "loading";
    body = loading;
  } else if (failure?.kind === "rateLimited") {
    view = "rateLimited";
    title = copy.rateLimitedTitle;
    body = (
      <StateBody
        copy={
          failure.seconds === undefined
            ? copy.rateLimitedGeneric
            : copy.rateLimitedCopy.replace("{seconds}", String(failure.seconds))
        }
      >
        <Button variant="primary" onClick={tryAgain}>
          {copy.retry}
        </Button>
      </StateBody>
    );
  } else if (previewFailure && !preview.data) {
    view = "error";
    title = copy.joinErrorTitle;
    body = (
      <StateBody copy={copy.joinErrorCopy}>
        <Button variant="primary" onClick={tryAgain}>
          {copy.retry}
        </Button>
      </StateBody>
    );
  } else if (preview.data) {
    const { groupName, memberCount } = preview.data;
    view = "preview";
    title = copy.joinPrompt.replace("{name}", () => groupName);
    body = (
      <Panel className="space-y-4">
        <p>
          {copy.joinMembers.replace("{members}", () =>
            formatMemberCount(memberCount, locale),
          )}
        </p>
        <p>{copy.joinNote}</p>
        {joinFailure?.kind === "service" && (
          <p role="alert">{copy.joinErrorCopy}</p>
        )}
        <div className="flex flex-wrap gap-3">
          <Button variant="primary" disabled={joinPending} onClick={join}>
            {copy.joinSubmit}
          </Button>
          <Button onClick={decline}>{copy.notNow}</Button>
        </div>
      </Panel>
    );
  } else {
    view = "loading";
    body = loading;
  }

  useEffect(() => {
    heading.current?.focus();
  }, [view]);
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
