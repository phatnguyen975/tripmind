import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { Link, useLocation, useNavigate } from "react-router";
import { ApiError } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, Panel, StatusChip } from "@/shared/ui";
import {
  getGroup,
  getInvitationStatus,
  getTripParticipants,
  issueInvitation,
  renameGroup,
  replaceMyCap,
  revokeInvitation,
  setGroupBudget,
} from "./api";
import { AmountDialog } from "./AmountDialog";
import { formatVnd } from "./formatVnd";
import { GroupLayout } from "./GroupLayout";
import { GroupTripCard, type TripCardState } from "./GroupTripCard";
import { GroupNameDialog } from "./GroupNameDialog";
import {
  InvitationLinkCard,
  type InvitationCardState,
} from "./InvitationLinkCard";
import type { GroupsPageProps } from "./GroupsPage";
import { IssueInvitationDialog } from "./IssueInvitationDialog";
import { LiveAnnouncer, type Announcement } from "./LiveAnnouncer";
import { formatMemberCount, groupMessages } from "./messages";
import { RevokeInvitationDialog } from "./RevokeInvitationDialog";
import { SpendingLimits } from "./SpendingLimits";

type Notice =
  | { kind: "renamed" }
  | { kind: "renameError" }
  | { kind: "organizerRequired" }
  | { kind: "budgetSaved"; amount: number }
  | { kind: "budgetOrganizerRequired" }
  | { kind: "capSaved"; amount: number }
  | { kind: "capRemoved" }
  | { kind: "amountError" }
  | { kind: "linkIssued" }
  | { kind: "linkRevoked" }
  | { kind: "linkRevokeError" }
  | { kind: "linkOrganizerRequired" };

interface ArrivalState {
  created?: boolean;
  joined?: { kind: "joined" | "already"; name: string };
}

export function GroupDetailsPage({
  groupId,
  status,
  account,
  client,
  denied,
  denyGroups,
  signOutLocal,
  isCurrent,
}: GroupsPageProps & { groupId: string }) {
  const { locale } = useLocale();
  const location = useLocation();
  const navigate = useNavigate();
  const [created] = useState(
    () => (location.state as { created?: boolean } | null)?.created === true,
  );
  const [joinedText] = useState(() => {
    const joined = (location.state as ArrivalState | null)?.joined;
    if (!joined) return null;
    const template =
      joined.kind === "already"
        ? groupMessages[locale].alreadyMember
        : groupMessages[locale].joined;
    return template.replace("{name}", () => joined.name);
  });
  const [notice, setNotice] = useState<Notice | null>(null);
  const [announcement, setAnnouncement] = useState<Announcement | null>(() => {
    const message = created ? groupMessages[locale].created : joinedText;
    return message ? { id: 1, message } : null;
  });
  const [forcedNotFound, setForcedNotFound] = useState(false);
  const queryClient = useQueryClient();
  const copy = groupMessages[locale];
  const noticeText = (value: Notice) => {
    switch (value.kind) {
      case "renamed":
        return copy.renamed;
      case "renameError":
        return copy.renameError;
      case "organizerRequired":
        return copy.organizerRequired;
      case "budgetSaved":
        return copy.budgetSaved.replace(
          "{amount}",
          formatVnd(value.amount, locale),
        );
      case "budgetOrganizerRequired":
        return copy.budgetOrganizerRequired;
      case "capSaved":
        return copy.capSaved.replace(
          "{amount}",
          formatVnd(value.amount, locale),
        );
      case "capRemoved":
        return copy.capRemoved;
      case "amountError":
        return copy.amountError;
      case "linkIssued":
        return copy.linkIssued;
      case "linkRevoked":
        return copy.revoked;
      case "linkRevokeError":
        return copy.revokeError;
      case "linkOrganizerRequired":
        return copy.linkOrganizerRequired;
    }
  };
  const showNotice = (next: Notice) => {
    setNotice(next);
    setAnnouncement((previous) => ({
      id: (previous?.id ?? 0) + 1,
      message: noticeText(next),
    }));
  };
  const heading = useRef<HTMLHeadingElement>(null);
  const invitationHeading = useRef<HTMLHeadingElement>(null);
  const id = account?.id ?? "";
  const eligible =
    status === "authenticated" && account?.role === "member" && !denied;
  const detailKey = ["groups", id, "detail", groupId];
  const tripKey = ["groups", id, "trip-participants", groupId];
  const invitationKey = ["groups", id, "invitation", groupId];
  const query = useQuery({
    queryKey: detailKey,
    queryFn: ({ signal }) => getGroup(client, groupId, signal),
    enabled: !!eligible,
    retry: false,
    gcTime: 0,
  });
  const tripQuery = useQuery({
    queryKey: tripKey,
    queryFn: ({ signal }) => getTripParticipants(client, groupId, signal),
    enabled: !!eligible,
    retry: false,
    gcTime: 0,
  });
  const invitationQuery = useQuery({
    queryKey: invitationKey,
    queryFn: ({ signal }) => getInvitationStatus(client, groupId, signal),
    enabled: !!eligible && query.data?.isOrganizer === true,
    retry: false,
    gcTime: 0,
  });
  const errors = [query.error, tripQuery.error, invitationQuery.error];
  const accessDenied = errors.some(
    (error) =>
      error instanceof ApiError &&
      error.status === 403 &&
      error.problem.type === "urn:tripmind:problem:access-denied",
  );
  const unauthenticated = errors.some(
    (error) => error instanceof ApiError && error.status === 401,
  );
  const notFound =
    forcedNotFound ||
    errors.some((error) => error instanceof ApiError && error.status === 404);
  const details =
    eligible && !accessDenied && !unauthenticated && !notFound
      ? query.data
      : undefined;
  const tripState: TripCardState = tripQuery.data
    ? { status: "ready", data: tripQuery.data }
    : tripQuery.isError
      ? { status: "error", retry: () => void tripQuery.refetch() }
      : { status: "pending" };
  const invitationOrganizerRequired =
    invitationQuery.error instanceof ApiError &&
    invitationQuery.error.status === 403 &&
    invitationQuery.error.problem.type ===
      "urn:tripmind:problem:organizer-required";
  const invitationState: InvitationCardState = invitationQuery.data
    ? { status: "ready", data: invitationQuery.data }
    : invitationQuery.isError
      ? { status: "error", retry: () => void invitationQuery.refetch() }
      : { status: "pending" };
  const title = details?.name ?? (notFound ? copy.notFound : copy.details);
  useEffect(() => {
    if (accessDenied && id && isCurrent()) denyGroups(id);
  }, [accessDenied, denyGroups, id, isCurrent]);
  const refetchGroup = query.refetch;
  useEffect(() => {
    if (invitationOrganizerRequired) void refetchGroup();
  }, [invitationOrganizerRequired, refetchGroup]);
  useEffect(() => {
    if (unauthenticated && isCurrent()) signOutLocal("sessionExpired");
  }, [unauthenticated, signOutLocal, isCurrent]);
  useEffect(() => {
    heading.current?.focus();
  }, []);
  useEffect(() => {
    document.title = `${title} · TripMind`;
  }, [title]);
  useEffect(() => {
    if (
      (notice?.kind === "organizerRequired" ||
        notice?.kind === "budgetOrganizerRequired" ||
        notice?.kind === "linkOrganizerRequired") &&
      details &&
      !details.isOrganizer
    )
      heading.current?.focus();
  }, [notice, details]);
  useEffect(() => {
    const arrival = location.state as ArrivalState | null;
    if (arrival?.created || arrival?.joined)
      navigate(location.pathname, { replace: true, state: null });
  }, [location.pathname, location.state, navigate]);
  return (
    <section className="mx-auto w-full max-w-6xl space-y-6">
      <Link to="/groups" className="text-[var(--route)] underline">
        {copy.back}
      </Link>
      <h1
        ref={heading}
        tabIndex={-1}
        className="break-words text-3xl font-bold"
      >
        {title}
      </h1>
      <LiveAnnouncer announcement={announcement} />
      {created && <p>{copy.created}</p>}
      {joinedText && <p>{joinedText}</p>}
      {notice && <p>{noticeText(notice)}</p>}
      {status === "restoring" && <p role="status">{copy.loading}</p>}
      {status === "unauthenticated" && (
        <Panel>
          <p>{copy.signedOut}</p>
          <Link to="/signin">{copy.signIn}</Link>
        </Panel>
      )}
      {status === "authenticated" && (!eligible || accessDenied) && (
        <Panel>
          <p>{copy.denied}</p>
          <Link to="/places">{copy.discover}</Link>
        </Panel>
      )}
      {eligible && !accessDenied && !unauthenticated && query.isPending && (
        <p role="status">{copy.loading}</p>
      )}
      {eligible && !accessDenied && !unauthenticated && notFound && (
        <Panel>
          <p>{copy.notFoundHelp}</p>
          <Link to="/groups">{copy.goGroups}</Link>
        </Panel>
      )}
      {eligible &&
        !accessDenied &&
        !unauthenticated &&
        query.isError &&
        !notFound && (
          <Panel>
            <p>{copy.error}</p>
            <Button onClick={() => void query.refetch()}>{copy.retry}</Button>
          </Panel>
        )}
      {details && (
        <>
          <div className="flex flex-wrap items-center gap-2">
            <span>{formatMemberCount(details.memberCount, locale)}</span>
            {details.isOrganizer && <StatusChip label={copy.organizer} />}
          </div>
          {details.isOrganizer && (
            <GroupNameDialog
              mode="rename"
              initialName={details.name}
              isCurrent={isCurrent}
              onOpen={() => setNotice(null)}
              onAttempt={() => setNotice(null)}
              onBackgroundFailure={(shownInDialog) =>
                shownInDialog
                  ? setNotice({ kind: "renameError" })
                  : showNotice({ kind: "renameError" })
              }
              onSave={(name) => renameGroup(client, groupId, name)}
              onSuccess={(updated) => {
                queryClient.setQueryData(detailKey, updated);
                void queryClient.invalidateQueries({
                  queryKey: ["groups", id, "list"],
                });
                showNotice({ kind: "renamed" });
              }}
              onDenied={() => denyGroups(id)}
              onExpired={() => signOutLocal("sessionExpired")}
              onCheck={() => {}}
              onOrganizerRequired={() => {
                showNotice({ kind: "organizerRequired" });
                void query.refetch();
              }}
              onNotFound={() => setForcedNotFound(true)}
            />
          )}
          <GroupLayout
            secondary={
              <div className="space-y-6">
                <SpendingLimits
                  limits={details.limits}
                  capAction={
                    <AmountDialog
                      title={
                        details.limits.myCapVnd === null
                          ? copy.setCap
                          : copy.changeCap
                      }
                      hint={copy.capHint}
                      initialAmount={details.limits.myCapVnd}
                      remove={{
                        label: copy.removeCap,
                        onRemove: () => replaceMyCap(client, groupId, null),
                      }}
                      pointer="/personalCapVnd"
                      isCurrent={isCurrent}
                      onOpen={() => setNotice(null)}
                      onAttempt={() => setNotice(null)}
                      onSave={(amount) => replaceMyCap(client, groupId, amount)}
                      onSuccess={({ limits }, amount) => {
                        queryClient.setQueryData(
                          detailKey,
                          (current: typeof details | undefined) =>
                            current && { ...current, limits },
                        );
                        void queryClient.invalidateQueries({
                          queryKey: tripKey,
                        });
                        showNotice(
                          amount === null
                            ? { kind: "capRemoved" }
                            : { kind: "capSaved", amount },
                        );
                      }}
                      onDenied={() => denyGroups(id)}
                      onExpired={() => signOutLocal("sessionExpired")}
                      onNotFound={() => setForcedNotFound(true)}
                      onBackgroundFailure={() =>
                        showNotice({ kind: "amountError" })
                      }
                    />
                  }
                  budgetAction={
                    details.isOrganizer && (
                      <AmountDialog
                        title={
                          details.limits.groupBudgetVnd === null
                            ? copy.setBudget
                            : copy.changeBudget
                        }
                        hint={copy.budgetHint}
                        initialAmount={details.limits.groupBudgetVnd}
                        pointer="/groupBudgetVnd"
                        isCurrent={isCurrent}
                        onOpen={() => setNotice(null)}
                        onAttempt={() => setNotice(null)}
                        onSave={(amount) =>
                          setGroupBudget(client, groupId, amount)
                        }
                        onSuccess={(updated, amount) => {
                          queryClient.setQueryData(detailKey, updated);
                          void queryClient.invalidateQueries({
                            queryKey: tripKey,
                          });
                          if (amount !== null)
                            showNotice({ kind: "budgetSaved", amount });
                        }}
                        onDenied={() => denyGroups(id)}
                        onExpired={() => signOutLocal("sessionExpired")}
                        onNotFound={() => setForcedNotFound(true)}
                        onOrganizerRequired={() => {
                          showNotice({ kind: "budgetOrganizerRequired" });
                          void query.refetch();
                        }}
                        onBackgroundFailure={() =>
                          showNotice({ kind: "amountError" })
                        }
                      />
                    )
                  }
                />
                {details.isOrganizer && !invitationOrganizerRequired && (
                  <InvitationLinkCard
                    state={invitationState}
                    headingRef={invitationHeading}
                    actions={
                      <>
                        <IssueInvitationDialog
                          live={invitationQuery.data?.live === true}
                          isCurrent={isCurrent}
                          onOpen={() => setNotice(null)}
                          onAttempt={() => setNotice(null)}
                          onIssue={(days) =>
                            issueInvitation(client, groupId, days)
                          }
                          onIssuedClosed={() => {
                            void invitationQuery.refetch();
                            showNotice({ kind: "linkIssued" });
                          }}
                          onUncertain={() => void invitationQuery.refetch()}
                          onDenied={() => denyGroups(id)}
                          onExpired={() => signOutLocal("sessionExpired")}
                          onNotFound={() => setForcedNotFound(true)}
                          onOrganizerRequired={() => {
                            showNotice({ kind: "linkOrganizerRequired" });
                            void query.refetch();
                          }}
                        />
                        {invitationQuery.data?.live === true && (
                          <RevokeInvitationDialog
                            isCurrent={isCurrent}
                            focusAfterRevoke={invitationHeading}
                            onOpen={() => setNotice(null)}
                            onAttempt={() => setNotice(null)}
                            onRevoke={() => revokeInvitation(client, groupId)}
                            onRevoked={() => {
                              void invitationQuery.refetch();
                              showNotice({ kind: "linkRevoked" });
                            }}
                            onDenied={() => denyGroups(id)}
                            onExpired={() => signOutLocal("sessionExpired")}
                            onNotFound={() => setForcedNotFound(true)}
                            onOrganizerRequired={() => {
                              showNotice({ kind: "linkOrganizerRequired" });
                              void query.refetch();
                            }}
                            onBackgroundFailure={() =>
                              showNotice({ kind: "linkRevokeError" })
                            }
                          />
                        )}
                      </>
                    }
                  />
                )}
              </div>
            }
            main={
              <div className="space-y-6">
                <GroupTripCard state={tripState} />
                <Panel>
                  <h2 className="text-xl font-bold">{copy.membersHeading}</h2>
                  <ul className="mt-4 space-y-3">
                    {details.members.map((member) => (
                      <li
                        key={member.memberId}
                        className="flex flex-wrap items-center gap-2 break-words"
                      >
                        <span className="min-w-0 break-words">
                          {member.displayName}
                        </span>
                        {member.isOrganizer && (
                          <StatusChip label={copy.organizer} />
                        )}
                        {!member.availableForTrips && (
                          <StatusChip label={copy.unavailable} tone="pending" />
                        )}
                      </li>
                    ))}
                  </ul>
                </Panel>
              </div>
            }
          />
        </>
      )}
    </section>
  );
}
