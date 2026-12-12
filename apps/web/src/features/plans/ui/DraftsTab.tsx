import { useRef, useState, type RefObject } from "react";
import { Link } from "react-router";
import { formatDateTime, useLocale } from "@/shared/i18n";
import {
  Button,
  FeedbackBanner,
  LiveAnnouncer,
  Panel,
  StatusChip,
  type Announcement,
} from "@/shared/ui";
import type { PlanningSessionSummary } from "../api/plansApi";
import { plansMessages } from "../locales/messages";
import type { PlanningProblem } from "../model/planningProblem";
import { describeTrip } from "../model/tripLabels";
import { CancelDraftDialog, type CancelOutcome } from "./CancelDraftDialog";

export const OPEN_SESSION_LIMIT = 20;

const linkButton =
  "inline-flex min-h-[44px] items-center rounded-[var(--radius-control)] border px-3.5 py-2 font-semibold no-underline";

interface Props {
  drafts: PlanningSessionSummary[];
  /** Whether each draft names its planning mode. */
  showMode: boolean;
  hasMore: boolean;
  loadingMore: boolean;
  onShowMore: () => Promise<number | null>;
  onCancel: (sessionId: string) => Promise<unknown>;
  onRemoved: (sessionId: string) => void;
  onSessionProblem: (problem: PlanningProblem) => void;
  /** Takes focus when the last draft leaves the list. */
  newPlanLink: RefObject<HTMLAnchorElement | null>;
}

export function DraftsTab({
  drafts,
  showMode,
  hasMore,
  loadingMore,
  onShowMore,
  onCancel,
  onRemoved,
  onSessionProblem,
  newPlanLink,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const cancelButtons = useRef(new Map<string, HTMLElement>());
  const [announcement, setAnnouncement] = useState<Announcement | null>(null);
  const announce = (message: string) =>
    setAnnouncement((previous) => ({ id: (previous?.id ?? 0) + 1, message }));

  const removed = (sessionId: string, outcome: CancelOutcome) => {
    const index = drafts.findIndex((item) => item.sessionId === sessionId);
    const neighbour = drafts[index + 1] ?? drafts[index - 1];
    onRemoved(sessionId);
    announce(
      outcome === "cancelled" ? copy.draftCancelled : copy.alreadyClosed,
    );
    // Wait for the list to re-render without the removed card.
    window.requestAnimationFrame(() => {
      const target = neighbour
        ? cancelButtons.current.get(neighbour.sessionId)
        : newPlanLink.current;
      target?.focus();
    });
  };

  const showMore = async () => {
    const count = await onShowMore();
    if (count !== null)
      announce(copy.loadedMore.replace("{count}", String(count)));
  };

  return (
    <div className="space-y-4">
      <LiveAnnouncer announcement={announcement} testId="plans-announcer" />
      <p className="font-semibold">
        {copy.draftCount.replace("{count}", String(drafts.length))}
      </p>
      {drafts.length >= OPEN_SESSION_LIMIT && (
        <FeedbackBanner tone="info" message={copy.draftLimitReached} />
      )}
      {drafts.length === 0 && !hasMore ? (
        <Panel className="space-y-3">
          <h2 className="text-xl font-bold">{copy.draftsEmptyTitle}</h2>
          <p>{copy.draftsEmptyBody}</p>
          <Link
            to="/plans/new"
            className={`${linkButton} border-[var(--action)] bg-[var(--action)] text-[var(--on-action)] hover:brightness-90`}
          >
            {copy.newPlan}
          </Link>
        </Panel>
      ) : (
        <ul
          aria-label={copy.tabDrafts}
          className="grid grid-cols-1 gap-4 md:grid-cols-2"
        >
          {drafts.map((item) => {
            const { scope, dates } = describeTrip(item, locale);
            const description = `${scope}, ${dates}`;
            return (
              <li
                key={item.sessionId}
                className="min-w-0 space-y-3 rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-5"
              >
                <h2 className="text-lg font-bold break-words">{scope}</h2>
                {showMode && (
                  <p>
                    <StatusChip
                      label={
                        item.mode === "agent"
                          ? copy.modeAgent
                          : copy.draftModeManual
                      }
                    />
                  </p>
                )}
                <p>{dates}</p>
                <p className="text-sm text-[var(--muted)]">
                  {copy.updatedAt.replace(
                    "{when}",
                    formatDateTime(item.updatedAt, locale),
                  )}
                </p>
                <div
                  className="flex flex-wrap gap-2"
                  ref={(node) => {
                    const button = node?.querySelector<HTMLElement>(
                      "[data-cancel-draft]",
                    );
                    if (button)
                      cancelButtons.current.set(item.sessionId, button);
                    else cancelButtons.current.delete(item.sessionId);
                  }}
                >
                  <Link
                    to={`/plans/${encodeURIComponent(item.sessionId)}`}
                    aria-label={`${copy.resume} · ${description}`}
                    className={`${linkButton} border-[var(--action)] bg-[var(--action)] text-[var(--on-action)] hover:brightness-90`}
                  >
                    {copy.resume}
                  </Link>
                  <CancelDraftDialog
                    description={description}
                    onCancel={() => onCancel(item.sessionId)}
                    onClosed={(outcome) => removed(item.sessionId, outcome)}
                    onSessionProblem={onSessionProblem}
                  />
                </div>
              </li>
            );
          })}
        </ul>
      )}
      {hasMore && (
        <Button disabled={loadingMore} onClick={() => void showMore()}>
          {copy.showMore}
        </Button>
      )}
    </div>
  );
}
