import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { Link, useLocation, useNavigate } from "react-router";
import { ApiError } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, Panel } from "@/shared/ui";
import { getGroup, renameGroup } from "./api";
import { GroupLayout } from "./GroupLayout";
import { GroupNameDialog } from "./GroupNameDialog";
import type { GroupsPageProps } from "./GroupsPage";
import { groupMessages } from "./messages";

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
  const [notice, setNotice] = useState<"renamed" | "organizerRequired" | null>(
    null,
  );
  const [forcedNotFound, setForcedNotFound] = useState(false);
  const queryClient = useQueryClient();
  const copy = groupMessages[locale];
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
  const error = query.error;
  const accessDenied =
    error instanceof ApiError &&
    error.status === 403 &&
    error.problem.type === "urn:tripmind:problem:access-denied";
  const unauthenticated = error instanceof ApiError && error.status === 401;
  const notFound =
    forcedNotFound || (error instanceof ApiError && error.status === 404);
  const details =
    eligible && !accessDenied && !unauthenticated && !notFound
      ? query.data
      : undefined;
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
      {created && <p role="status">{copy.created}</p>}
      {notice && (
        <p role="status">
          {notice === "renamed" ? copy.renamed : copy.organizerRequired}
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
          <p>{copy.notFound}</p>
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
          <p>
            {details.memberCount} {copy.members}
            {details.isOrganizer && ` · ${copy.organizer}`}
          </p>
          {details.isOrganizer && (
            <GroupNameDialog
              mode="rename"
              initialName={details.name}
              isCurrent={isCurrent}
              onSave={(name) => renameGroup(client, groupId, name)}
              onSuccess={(updated) => {
                queryClient.setQueryData(
                  ["groups", id, "detail", groupId],
                  updated,
                );
                void queryClient.invalidateQueries({
                  queryKey: ["groups", id, "list"],
                });
                setNotice("renamed");
              }}
              onDenied={() => denyGroups(id)}
              onExpired={() => signOutLocal("sessionExpired")}
              onCheck={() => {}}
              onOrganizerRequired={() => {
                setNotice("organizerRequired");
                void query.refetch();
              }}
              onNotFound={() => setForcedNotFound(true)}
            />
          )}
          <GroupLayout
            main={
              <Panel>
                <h2 className="text-xl font-bold">{copy.membersHeading}</h2>
                <ul className="mt-4 space-y-3">
                  {details.members.map((member) => (
                    <li key={member.memberId} className="break-words">
                      <span>{member.displayName}</span>
                      {member.isOrganizer && <span> · {copy.organizer}</span>}
                      {!member.availableForTrips && (
                        <span> · {copy.unavailable}</span>
                      )}
                    </li>
                  ))}
                </ul>
              </Panel>
            }
          />
        </>
      )}
    </section>
  );
}
