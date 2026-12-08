import { useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { Link, useNavigate } from "react-router";
import { ApiError, type HttpClient, type SessionAccount } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import {
  Button,
  LiveAnnouncer,
  Panel,
  StatusChip,
  type Announcement,
} from "@/shared/ui";
import { createGroup, listGroups } from "./api";
import { GroupNameDialog } from "./GroupNameDialog";
import { formatMemberCount, groupMessages } from "./messages";
import "./groups.css";

export interface GroupsPageProps {
  status: "restoring" | "authenticated" | "unauthenticated";
  account: SessionAccount | null;
  client: HttpClient;
  denied: boolean;
  denyGroups: (accountId: string) => void;
  signOutLocal: (notice: "sessionExpired") => void;
  isCurrent: () => boolean;
}

export function GroupsPage({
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
  const heading = useRef<HTMLHeadingElement>(null);
  const cardRefs = useRef(new Map<string, HTMLAnchorElement>());
  const pendingFocus = useRef<{ accountId: string; pages: number } | null>(
    null,
  );
  const currentId = useRef("");
  const loadingAccount = useRef<string | null>(null);
  const [announcement, setAnnouncement] = useState<
    (Announcement & { accountId: string }) | null
  >(null);
  const [backgroundNotice, setBackgroundNotice] = useState<
    "created" | "unknown" | "unknownInDialog" | null
  >(null);
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const eligible =
    status === "authenticated" && account?.role === "member" && !denied;
  const id = account?.id ?? "";
  const announce = (message: string) =>
    setAnnouncement((previous) => ({
      accountId: id,
      id: (previous?.id ?? 0) + 1,
      message,
    }));
  useLayoutEffect(() => {
    currentId.current = id;
    return () => {
      currentId.current = "";
    };
  }, [id]);
  const query = useInfiniteQuery({
    queryKey: ["groups", id, "list"],
    initialPageParam: null as string | null,
    queryFn: ({ signal, pageParam }) => listGroups(client, signal, pageParam),
    getNextPageParam: (lastPage) => lastPage.nextCursor,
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
  const invalidCursor =
    query.error instanceof ApiError &&
    query.error.status === 400 &&
    query.error.problem.type === "urn:tripmind:problem:invalid-group-query";
  const pages = query.data?.pages;
  const items = pages?.flatMap((page) => page.items) ?? [];
  useEffect(() => {
    const pending = pendingFocus.current;
    if (
      !pending ||
      pending.accountId !== id ||
      !pages ||
      pages.length <= pending.pages
    )
      return;
    pendingFocus.current = null;
    const first = pages[pending.pages]?.items[0];
    (first ? cardRefs.current.get(first.groupId) : heading.current)?.focus();
  }, [id, pages]);
  const loadMore = async () => {
    if (loadingAccount.current === id || query.isFetchingNextPage || !pages)
      return;
    loadingAccount.current = id;
    pendingFocus.current = { accountId: id, pages: pages.length };
    const result = await query.fetchNextPage();
    if (loadingAccount.current === id) loadingAccount.current = null;
    if (currentId.current !== id || !isCurrent()) return;
    if (result.isFetchNextPageError) {
      pendingFocus.current = null;
      return;
    }
    const count = result.data?.pages[pages.length]?.items.length ?? 0;
    announce(copy.loaded.replace("{count}", String(count)));
  };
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
    document.title = `${copy.title} · TripMind`;
  }, [copy.title]);

  return (
    <section className="mx-auto w-full max-w-6xl space-y-6">
      <h1 ref={heading} tabIndex={-1} className="text-3xl font-bold">
        {copy.title}
      </h1>
      {eligible && !accessDenied && !unauthenticated && <p>{copy.intro}</p>}
      <LiveAnnouncer
        announcement={announcement?.accountId === id ? announcement : null}
        testId="group-announcer"
      />
      {eligible &&
        !accessDenied &&
        !unauthenticated &&
        backgroundNotice === "created" && <p>{copy.created}</p>}
      {eligible &&
        !accessDenied &&
        !unauthenticated &&
        (backgroundNotice === "unknown" ||
          backgroundNotice === "unknownInDialog") && (
          // The reopened dialog already raises its own alert for this failure.
          <Panel role={backgroundNotice === "unknown" ? "alert" : undefined}>
            <p>{copy.createError}</p>
            <Button
              onClick={() =>
                void queryClient.resetQueries({
                  queryKey: ["groups", id, "list"],
                  exact: true,
                })
              }
            >
              {copy.checkGroups}
            </Button>
          </Panel>
        )}
      {eligible && !accessDenied && !unauthenticated && (
        <GroupNameDialog
          onSave={(name) => createGroup(client, name)}
          isCurrent={isCurrent}
          onOpen={() => setBackgroundNotice(null)}
          onAttempt={() => setBackgroundNotice(null)}
          onBackgroundFailure={(shownInDialog) =>
            setBackgroundNotice(shownInDialog ? "unknownInDialog" : "unknown")
          }
          onSuccess={(group, dialogStillOpen) => {
            if (currentId.current !== id) return;
            if (!dialogStillOpen) {
              setBackgroundNotice("created");
              announce(copy.created);
              void queryClient.resetQueries({
                queryKey: ["groups", id, "list"],
                exact: true,
              });
              return;
            }
            queryClient.setQueryData(
              ["groups", id, "detail", group.groupId],
              group,
            );
            void queryClient.invalidateQueries({
              queryKey: ["groups", id, "list"],
            });
            navigate(`/groups/${encodeURIComponent(group.groupId)}`, {
              state: { created: true },
            });
          }}
          onDenied={() => denyGroups(id)}
          onExpired={() => signOutLocal("sessionExpired")}
          onCheck={() =>
            void queryClient.resetQueries({
              queryKey: ["groups", id, "list"],
              exact: true,
            })
          }
        />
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
      {eligible &&
        !accessDenied &&
        !unauthenticated &&
        query.isError &&
        !query.data && (
          <Panel>
            <p>{copy.error}</p>
            <Button onClick={() => void query.refetch()}>{copy.retry}</Button>
          </Panel>
        )}
      {eligible &&
        !accessDenied &&
        !unauthenticated &&
        query.data &&
        (items.length === 0 && !query.hasNextPage ? (
          <Panel>
            <p className="font-semibold">{copy.empty}</p>
            <p>{copy.emptyHelp}</p>
          </Panel>
        ) : (
          <ul className="grid grid-cols-1 gap-4 sm:grid-cols-2 min-[75rem]:grid-cols-3">
            {items.map((group) => (
              <li
                key={group.groupId}
                className="relative min-w-0 rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-5 hover:bg-[var(--soft)]"
              >
                <Link
                  ref={(node) => {
                    if (node) cardRefs.current.set(group.groupId, node);
                    else cardRefs.current.delete(group.groupId);
                  }}
                  to={`/groups/${encodeURIComponent(group.groupId)}`}
                  className="group-card-link block break-words text-lg font-bold text-[var(--text)] no-underline before:absolute before:inset-0"
                >
                  {group.name}
                </Link>
                <div className="mt-2 flex flex-wrap items-center gap-2">
                  <span>{formatMemberCount(group.memberCount, locale)}</span>
                  {group.isOrganizer && <StatusChip label={copy.organizer} />}
                </div>
              </li>
            ))}
          </ul>
        ))}
      {eligible &&
        !accessDenied &&
        !unauthenticated &&
        query.data &&
        (items.length > 0 || query.hasNextPage) && (
          <>
            {query.isFetchNextPageError && (
              <Panel>
                <p>{copy.error}</p>
                {invalidCursor ? (
                  <Button
                    onClick={() =>
                      void queryClient.resetQueries({
                        queryKey: ["groups", id, "list"],
                        exact: true,
                      })
                    }
                  >
                    {copy.refresh}
                  </Button>
                ) : (
                  <Button onClick={() => void loadMore()}>{copy.retry}</Button>
                )}
              </Panel>
            )}
            {!query.isFetchNextPageError && query.hasNextPage && (
              <Button
                disabled={query.isFetchingNextPage}
                onClick={() => void loadMore()}
              >
                {copy.showMore}
              </Button>
            )}
            {!query.hasNextPage && <p>{copy.allShown}</p>}
          </>
        )}
    </section>
  );
}
