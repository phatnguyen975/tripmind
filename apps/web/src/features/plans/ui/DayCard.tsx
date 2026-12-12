import {
  closestCenter,
  DndContext,
  PointerSensor,
  useSensor,
  useSensors,
  type Announcements,
  type DragEndEvent,
} from "@dnd-kit/core";
import {
  SortableContext,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { useId } from "react";
import { useLocale } from "@/shared/i18n";
import { Button, Panel } from "@/shared/ui";
import type { DraftStop, TripWindow } from "../api/planningSchemas";
import { plansMessages } from "../locales/messages";
import { dayHeading } from "../model/dayHeading";
import { MAX_STOPS_PER_DATE } from "../model/draftEdits";
import { addStopFocusKey } from "../model/focusKeys";
import { clockTime, formatMinute } from "../model/stopTime";
import type { StopCost, StopNotes } from "../model/evaluationReview";
import { StopCard, type MoveTarget, type StopActions } from "./StopCard";
import type { OptionsTrip } from "./StopOptions";

// The planner announces each stored move itself, so dragging says nothing.
const silent: Announcements = {
  onDragStart: () => undefined,
  onDragMove: () => undefined,
  onDragOver: () => undefined,
  onDragEnd: () => undefined,
  onDragCancel: () => undefined,
};

interface Props {
  date: string;
  /** The date's window, or null when the date is no longer in the trip. */
  window: TripWindow | null;
  stops: DraftStop[];
  /** The number of the date's first stop across the whole trip. */
  firstNumber: number;
  /** Every trip date with whether it is full. */
  tripDates: MoveTarget[];
  trip: OptionsTrip;
  disabled: boolean;
  syncToken: string;
  actions: StopActions;
  /** The shown evaluation's notes, by `stopId`. */
  stopNotes: Record<string, StopNotes>;
  /** An Agent draft's amounts, by `stopId`. */
  stopCosts?: Record<string, StopCost[]>;
  onAddStop: (date: string) => void;
}

/** One trip date with its stops; a date no longer in the trip is dashed. */
export function DayCard({
  date,
  window,
  stops,
  firstNumber,
  tripDates,
  trip,
  disabled,
  syncToken,
  actions,
  stopNotes,
  stopCosts,
  onAddStop,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const headingId = useId();
  const fullId = useId();
  const outside = window === null;
  const full = stops.length >= MAX_STOPS_PER_DATE;
  const moveTargets = tripDates.filter((target) => target.date !== date);
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
  );

  const dragEnd = ({ active, over }: DragEndEvent) => {
    if (!over || active.id === over.id) return;
    const from = stops.findIndex((stop) => stop.stopId === active.id);
    const to = stops.findIndex((stop) => stop.stopId === over.id);
    if (from === -1 || to === -1) return;
    actions.reorder({ date, index: from }, to);
  };
  return (
    <section aria-labelledby={headingId}>
      <Panel
        className={`space-y-4 ${outside ? "border-2 border-dashed border-[var(--line)]" : ""}`}
      >
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <h2 id={headingId} className="text-xl font-bold">
            {dayHeading(date, locale)}
          </h2>
          {window && (
            <span className="text-[var(--muted)]">
              {copy.window
                .replace("{from}", clockTime(window.opensAtMinute))
                .replace("{to}", formatMinute(window.closesAtMinute, locale))}
            </span>
          )}
        </div>
        {outside && (
          <p className="font-medium text-[var(--error)]">{copy.outsideTrip}</p>
        )}
        {stops.length > 0 ? (
          <DndContext
            sensors={sensors}
            collisionDetection={closestCenter}
            accessibility={{ announcements: silent }}
            onDragEnd={dragEnd}
          >
            <SortableContext
              items={stops.map((stop) => stop.stopId)}
              strategy={verticalListSortingStrategy}
            >
              <ol className="space-y-3">
                {stops.map((stop, index) => (
                  <StopCard
                    key={stop.stopId}
                    stop={stop}
                    position={{ date, index }}
                    count={stops.length}
                    number={firstNumber + index}
                    window={window}
                    moveTargets={moveTargets}
                    trip={trip}
                    disabled={disabled}
                    syncToken={syncToken}
                    actions={actions}
                    notes={stopNotes[stop.stopId]}
                    costs={stopCosts?.[stop.stopId]}
                  />
                ))}
              </ol>
            </SortableContext>
          </DndContext>
        ) : (
          <p className="text-[var(--muted)]">{copy.noStops}</p>
        )}
        {/* A date no longer in the trip takes no new stops. */}
        {window && (
          <div className="space-y-2">
            {full && (
              <p id={fullId} className="text-sm text-[var(--muted)]">
                {copy.dateFull}
              </p>
            )}
            <Button
              data-focus-key={addStopFocusKey(date)}
              aria-describedby={full ? fullId : undefined}
              disabled={disabled || full}
              onClick={() => onAddStop(date)}
            >
              {copy.addStop}
            </Button>
          </div>
        )}
      </Panel>
    </section>
  );
}
