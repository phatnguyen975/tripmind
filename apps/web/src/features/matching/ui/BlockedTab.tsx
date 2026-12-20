import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, FeedbackBanner, Panel, Spinner } from "@/shared/ui";
import {
  listMyMatchingBlocks,
  matchingQueryKeys,
  unblockMatchingMember,
} from "../api/matchingApi";
import type { BlockedMember } from "../api/matchingSchemas";
import { formatMatchingMessage, matchingMessages } from "../locales/messages";
import { formatMatchingTimestamp } from "../model/formatTimestamp";
import { describeMatchingProblem } from "../model/matchingProblem";

export interface BlockedTabProps {
  accountId: string;
  client: HttpClient;
  onSessionExpired?: () => void;
  onUnblocked?: (member: BlockedMember) => void;
}

export function BlockedTab({
  accountId,
  client,
  onSessionExpired,
  onUnblocked,
}: BlockedTabProps) {
  const { locale } = useLocale();
  const msg = matchingMessages[locale].blocked;
  const queryClient = useQueryClient();

  const blocksQuery = useQuery({
    queryKey: matchingQueryKeys.blocks(accountId),
    queryFn: ({ signal }) =>
      listMyMatchingBlocks(client, { limit: 20, locale, signal }),
    retry: false,
  });

  const unblockMutation = useMutation({
    mutationFn: (member: BlockedMember) =>
      unblockMatchingMember(client, member.memberId, { locale }),
    onSuccess: (_data, member) => {
      void queryClient.invalidateQueries({
        queryKey: matchingQueryKeys.blocks(accountId),
      });
      void queryClient.invalidateQueries({
        queryKey: matchingQueryKeys.candidates(accountId),
      });
      onUnblocked?.(member);
    },
    onError: (error) => {
      if (describeMatchingProblem(error).kind === "unauthenticated") {
        onSessionExpired?.();
      }
    },
  });

  if (blocksQuery.isPending) {
    return <FeedbackBanner tone="loading" message={msg.loading} />;
  }

  if (blocksQuery.isError) {
    if (describeMatchingProblem(blocksQuery.error).kind === "unauthenticated") {
      onSessionExpired?.();
    }
    return (
      <FeedbackBanner
        tone="error"
        message={msg.loadError}
        action={
          <Button
            type="button"
            variant="secondary"
            onClick={() => void blocksQuery.refetch()}
          >
            {msg.retry}
          </Button>
        }
      />
    );
  }

  const items = blocksQuery.data.items;

  if (items.length === 0) {
    return (
      <Panel className="space-y-2 text-center">
        <h3 className="text-base font-bold text-[var(--text)]">
          {msg.emptyTitle}
        </h3>
        <p className="text-sm text-[var(--muted)]">{msg.emptyBody}</p>
      </Panel>
    );
  }

  return (
    <div className="space-y-3">
      {unblockMutation.isError ? (
        <FeedbackBanner tone="error" message={msg.unblockError} />
      ) : null}

      <ul className="space-y-3">
        {items.map((member) => {
          const initial =
            member.displayName.trim().charAt(0).toUpperCase() || "?";
          const isUnblocking =
            unblockMutation.isPending &&
            unblockMutation.variables?.memberId === member.memberId;

          return (
            <li key={member.memberId}>
              <Panel className="flex flex-wrap items-center justify-between gap-3">
                <div className="flex min-w-0 items-center gap-3">
                  {member.avatarUrl ? (
                    <img
                      src={member.avatarUrl}
                      alt=""
                      aria-hidden="true"
                      className="h-11 w-11 shrink-0 rounded-full border border-[var(--line)] object-cover"
                    />
                  ) : (
                    <span
                      aria-hidden="true"
                      className="grid h-11 w-11 shrink-0 place-items-center rounded-full border border-[var(--line)] bg-[var(--soft)] text-sm font-bold text-[var(--text)]"
                    >
                      {initial}
                    </span>
                  )}

                  <div className="min-w-0">
                    <p className="truncate text-base font-bold text-[var(--text)]">
                      {member.displayName}
                    </p>
                    <p className="text-xs text-[var(--muted)]">
                      {formatMatchingMessage(msg.blockedAt, {
                        time: formatMatchingTimestamp(member.blockedAt, locale),
                      })}
                    </p>
                  </div>
                </div>

                <Button
                  type="button"
                  variant="secondary"
                  disabled={unblockMutation.isPending}
                  onClick={() => unblockMutation.mutate(member)}
                >
                  {isUnblocking ? (
                    <Spinner label={msg.unblocking} />
                  ) : (
                    msg.unblock
                  )}
                </Button>
              </Panel>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
