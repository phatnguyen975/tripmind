import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { Link, useLocation, useNavigate } from "react-router";
import { ApiError } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, Panel, StatusChip } from "@/shared/ui";
import { getGroup, getTripParticipants, renameGroup } from "./api";
import { GroupLayout } from "./GroupLayout";
import { GroupTripCard, type TripCardState } from "./GroupTripCard";
import { GroupNameDialog } from "./GroupNameDialog";
import type { GroupsPageProps } from "./GroupsPage";
import { LiveAnnouncer, type Announcement } from "./LiveAnnouncer";
import { formatMemberCount, groupMessages } from "./messages";
import { SpendingLimits } from "./SpendingLimits";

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
  const [notice, setNotice] = useState<
    "renamed" | "organizerRequired" | "renameError" | null
  >(null);
  const [announcement, setAnnouncement] = useState<Announcement | null>(() =>
    created ? { id: 1, message: groupMessages[locale].created } : null,
  );
  const [forcedNotFound, setForcedNotFound] = useState(false);
  const queryClient = useQueryClient();
  const copy = groupMessages[locale];
  const showNotice = (
    next: "renamed" | "organizerRequired" | "renameError",
  ) => {
    setNotice(next);
    setAnnouncement((previous) => ({
      id: (previous?.id ?? 0) + 1,
      message:
        next === "renamed"
          ? copy.renamed
          : next === "renameError"
            ? copy.renameError
            : copy.organizerRequired,
    }));
  };
  const heading = useRef<HTMLHeadingElement>(null);
  const id = account?.id ?? "";
  const eligible =
    status === "authenticated" && account?.role === "member" && !denied;
  const query = useQuery({
    queryKey: ["groups", id, "detail", groupId],
    queryFn: ({ signal }) => getGroup(client, groupId, signal),
    enabled: !!eligible,
    retry: false,
    gcTime: 0,
  });
  const tripQuery = useQuery({
    queryKey: ["groups", id, "trip-participants", groupId],
    queryFn: ({ signal }) => getTripParticipants(client, groupId, signal),
    enabled: !!eligible,
    retry: false,
    gcTime: 0,
  });
  const errors = [query.error, tripQuery.error];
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
  const title = details?.name ?? (notFound ? copy.notFound : copy.details);
  useEffect(() => {
    if (accessDenied && id && isCurrent()) denyGroups(id);
  }, [accessDenied, denyGroups, id, isCurrent]);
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
    if (notice === "organizerRequired" && details && !details.isOrganizer)
      heading.current?.focus();
  }, [notice, details]);
  useEffect(() => {
    if ((location.state as { created?: boolean } | null)?.created)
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
      {notice && (
        <p>
          {notice === "renamed"
            ? copy.renamed
            : notice === "renameError"
              ? copy.renameError
              : copy.organizerRequired}
        </p>
      )}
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
                  ? setNotice("renameError")
                  : showNotice("renameError")
              }
              onSave={(name) => renameGroup(client, groupId, name)}
              onSuccess={(updated) => {
                queryClient.setQueryData(
                  ["groups", id, "detail", groupId],
                  updated,
                );
                void queryClient.invalidateQueries({
                  queryKey: ["groups", id, "list"],
                });
                showNotice("renamed");
              }}
              onDenied={() => denyGroups(id)}
              onExpired={() => signOutLocal("sessionExpired")}
              onCheck={() => {}}
              onOrganizerRequired={() => {
                showNotice("organizerRequired");
                void query.refetch();
              }}
              onNotFound={() => setForcedNotFound(true)}
            />
          )}
          <GroupLayout
            secondary={<SpendingLimits limits={details.limits} />}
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
