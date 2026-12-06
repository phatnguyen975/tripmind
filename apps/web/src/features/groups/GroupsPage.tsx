import { useQuery } from "@tanstack/react-query";
import { useEffect, useRef } from "react";
import { Link } from "react-router";
import { ApiError, type HttpClient, type SessionAccount } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, Panel } from "@/shared/ui";
import { listGroups } from "./api";
import { groupMessages } from "./messages";

export interface GroupsPageProps {
  status: "restoring" | "authenticated" | "unauthenticated";
  account: SessionAccount | null;
  client: HttpClient;
  denied: boolean;
  denyGroups: (accountId: string) => void;
  signOutLocal: (notice: "sessionExpired") => void;
}

export function GroupsPage({
  status,
  account,
  client,
  denied,
  denyGroups,
  signOutLocal,
}: GroupsPageProps) {
  const { locale } = useLocale();
  const copy = groupMessages[locale];
  const heading = useRef<HTMLHeadingElement>(null);
  const eligible =
    status === "authenticated" && account?.role === "member" && !denied;
  const id = account?.id ?? "";
  const query = useQuery({
    queryKey: ["groups", id, "list"],
    queryFn: ({ signal }) => listGroups(client, signal),
    enabled: !!eligible,
    retry: false,
    gcTime: 0,
  });
  const accessDenied =
    query.error instanceof ApiError &&
    query.error.status === 403 &&
    query.error.problem.type === "urn:tripmind:problem:access-denied";
  const unauthenticated =
    query.error instanceof ApiError && query.error.status === 401;
  useEffect(() => {
    if (accessDenied && id) denyGroups(id);
  }, [accessDenied, denyGroups, id]);
  useEffect(() => {
    if (unauthenticated) signOutLocal("sessionExpired");
  }, [unauthenticated, signOutLocal]);
  useEffect(() => {
    heading.current?.focus();
  }, []);
  useEffect(() => {
    document.title = `${copy.title} · TripMind`;
  }, [copy.title]);

  return (
    <section className="mx-auto w-full max-w-6xl space-y-6">
      <h1 ref={heading} tabIndex={-1} className="text-3xl font-bold">
        {copy.title}
      </h1>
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
      {eligible && !accessDenied && query.isPending && (
        <p role="status">{copy.loading}</p>
      )}
      {eligible && !accessDenied && query.isError && (
        <Panel>
          <p>{copy.error}</p>
          <Button onClick={() => void query.refetch()}>{copy.retry}</Button>
        </Panel>
      )}
      {eligible &&
        !accessDenied &&
        query.isSuccess &&
        (query.data.items.length === 0 ? (
          <Panel>{copy.empty}</Panel>
        ) : (
          <ul className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
            {query.data.items.map((group) => (
              <li
                key={group.groupId}
                className="relative rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-5 hover:bg-[var(--soft)]"
              >
                <Link
                  to={`/groups/${encodeURIComponent(group.groupId)}`}
                  className="block break-words text-lg font-bold text-[var(--text)] no-underline before:absolute before:inset-0"
                >
                  {group.name}
                </Link>
                <span>
                  {group.memberCount} {copy.members}
                </span>
                {group.isOrganizer && <span> · {copy.organizer}</span>}
              </li>
            ))}
          </ul>
        ))}
    </section>
  );
}
