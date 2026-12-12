import type {
  PlanningDraft,
  PlanningMode,
  TripWindow,
} from "../api/planningSchemas";

/** Stops a date may hold, as the draft contract allows. */
export const MAX_STOPS_PER_DATE = 12;
const MAX_START_MINUTE = 2879;
const MAX_END_MINUTE = 2880;

export interface EditableSelection {
  participantId: string;
  optionIds: string[];
  /** Units by option ID; only quantities other than one are kept. */
  quantities?: Record<string, number>;
}

/** A selection as a draft write sends it; Agent drafts carry quantities. */
export type SelectionRequest =
  | { participantId: string; optionIds: string[] }
  | {
      participantId: string;
      options: { optionId: string; quantity: number }[];
    };

/** A stop as the draft request sends it. A new stop has no `stopId` yet. */
export interface EditableStop {
  stopId?: string;
  placeId: string;
  startMinute: number;
  endMinute: number;
  selections: EditableSelection[];
}

export interface EditableDay {
  date: string;
  stops: EditableStop[];
}

/** A stop by its date and visit order; new stops have no identity to use. */
export interface StopPosition {
  date: string;
  index: number;
}

export type EditResult =
  | { ok: true; itinerary: EditableDay[] }
  | { ok: false; reason: "dateFull" | "timeOutOfRange" };

export interface ReplaceDraftRequest {
  draftRevision: number;
  itinerary: {
    date: string;
    stops: (Omit<EditableStop, "selections"> & {
      selections: SelectionRequest[];
    })[];
  }[];
}

/** A selection holding only the quantities of its options that are not one. */
function selectionOf(
  participantId: string,
  optionIds: string[],
  quantities: Record<string, number>,
): EditableSelection {
  const kept = Object.entries(quantities).filter(
    ([optionId, quantity]) => quantity !== 1 && optionIds.includes(optionId),
  );
  return kept.length === 0
    ? { participantId, optionIds }
    : { participantId, optionIds, quantities: Object.fromEntries(kept) };
}

/**
 * Takes the stored draft as the starting point of one edit. Every stop is
 * kept, including stops on dates no longer in the trip and places or options
 * the active release no longer contains, so the edit never drops them.
 */
export function toEditableItinerary(draft: PlanningDraft): EditableDay[] {
  return draft.itinerary.map(({ date, stops }) => ({
    date,
    stops: stops.map(
      ({ stopId, place, startMinute, endMinute, selections }) => ({
        stopId,
        placeId: place.placeId,
        startMinute,
        endMinute,
        selections: selections.map(({ participantId, options }) =>
          selectionOf(
            participantId,
            options.map((option) => option.optionId),
            Object.fromEntries(
              options.map((option) => [option.optionId, option.quantity]),
            ),
          ),
        ),
      }),
    ),
  }));
}

function selectionRequest(
  { participantId, optionIds, quantities }: EditableSelection,
  mode: PlanningMode,
): SelectionRequest {
  if (mode === "manual") return { participantId, optionIds };
  return {
    participantId,
    options: optionIds.map((optionId) => ({
      optionId,
      quantity: quantities?.[optionId] ?? 1,
    })),
  };
}

/**
 * Builds the whole-draft request; dates left without stops are omitted. An
 * Agent draft states every quantity, or the server would read one unit.
 */
export function toDraftRequest(
  draftRevision: number,
  itinerary: EditableDay[],
  mode: PlanningMode = "manual",
): ReplaceDraftRequest {
  return {
    draftRevision,
    itinerary: itinerary
      .filter((day) => day.stops.length > 0)
      .map(({ date, stops }) => ({
        date,
        stops: stops.map(({ stopId, selections, ...rest }) => ({
          ...(stopId === undefined ? {} : { stopId }),
          ...rest,
          selections: selections
            .filter((item) => item.optionIds.length > 0)
            .map((item) => selectionRequest(item, mode)),
        })),
      })),
  };
}

function fitsDay(startMinute: number, endMinute: number): boolean {
  return (
    startMinute >= 0 &&
    startMinute <= MAX_START_MINUTE &&
    endMinute > startMinute &&
    endMinute <= MAX_END_MINUTE
  );
}

function stopsOn(itinerary: EditableDay[], date: string): EditableStop[] {
  return itinerary.find((day) => day.date === date)?.stops ?? [];
}

/** Replaces the stops of one date, adding the date in order when missing. */
function withStops(
  itinerary: EditableDay[],
  date: string,
  stops: EditableStop[],
): EditableDay[] {
  if (!itinerary.some((day) => day.date === date)) {
    return [...itinerary, { date, stops }].sort((a, b) =>
      a.date.localeCompare(b.date),
    );
  }
  return itinerary.map((day) => (day.date === date ? { date, stops } : day));
}

function stopAt(itinerary: EditableDay[], { date, index }: StopPosition) {
  const stop = stopsOn(itinerary, date)[index];
  if (stop === undefined) {
    throw new RangeError(`No stop ${index} on ${date}`);
  }
  return stop;
}

function updateStop(
  itinerary: EditableDay[],
  position: StopPosition,
  change: (stop: EditableStop) => EditableStop,
): EditableDay[] {
  const current = stopAt(itinerary, position);
  return withStops(
    itinerary,
    position.date,
    stopsOn(itinerary, position.date).map((stop) =>
      stop === current ? change(stop) : stop,
    ),
  );
}

/**
 * Adds a stop at the end of a trip date. It starts when the previous stop
 * ends, or when the day's hours begin, and lasts the given duration.
 */
export function addStop(
  itinerary: EditableDay[],
  window: TripWindow,
  { placeId, durationMin }: { placeId: string; durationMin: number },
): EditResult {
  const stops = stopsOn(itinerary, window.date);
  if (stops.length >= MAX_STOPS_PER_DATE) {
    return { ok: false, reason: "dateFull" };
  }
  const startMinute = stops.at(-1)?.endMinute ?? window.opensAtMinute;
  const endMinute = startMinute + durationMin;
  if (!fitsDay(startMinute, endMinute)) {
    return { ok: false, reason: "timeOutOfRange" };
  }
  return {
    ok: true,
    itinerary: withStops(itinerary, window.date, [
      ...stops,
      { placeId, startMinute, endMinute, selections: [] },
    ]),
  };
}

export function setStopTimes(
  itinerary: EditableDay[],
  position: StopPosition,
  startMinute: number,
  durationMin: number,
): EditResult {
  const endMinute = startMinute + durationMin;
  if (!Number.isInteger(durationMin) || !fitsDay(startMinute, endMinute)) {
    return { ok: false, reason: "timeOutOfRange" };
  }
  return {
    ok: true,
    itinerary: updateStop(itinerary, position, (stop) => ({
      ...stop,
      startMinute,
      endMinute,
    })),
  };
}

/** Swaps a stop with its neighbor in visit order; times are unchanged. */
export function moveStopWithinDate(
  itinerary: EditableDay[],
  position: StopPosition,
  offset: -1 | 1,
): EditableDay[] {
  const stops = [...stopsOn(itinerary, position.date)];
  const target = position.index + offset;
  const moving = stopAt(itinerary, position);
  const other = stops[target];
  if (other === undefined) {
    throw new RangeError(`No stop ${target} on ${position.date}`);
  }
  stops[target] = moving;
  stops[position.index] = other;
  return withStops(itinerary, position.date, stops);
}

/**
 * Moves a stop to another place in its date's order, as a drag does. Stops
 * between the two places shift by one, and every stop keeps its times.
 */
export function reorderStop(
  itinerary: EditableDay[],
  position: StopPosition,
  toIndex: number,
): EditableDay[] {
  const stops = [...stopsOn(itinerary, position.date)];
  const moving = stopAt(itinerary, position);
  if (toIndex < 0 || toIndex >= stops.length) {
    throw new RangeError(`No stop ${toIndex} on ${position.date}`);
  }
  stops.splice(position.index, 1);
  stops.splice(toIndex, 0, moving);
  return withStops(itinerary, position.date, stops);
}

/** Moves a stop to the end of another date, keeping its identity and times. */
export function moveStopToDate(
  itinerary: EditableDay[],
  position: StopPosition,
  date: string,
): EditResult {
  if (date === position.date) {
    throw new RangeError(`The stop is already on ${date}`);
  }
  const moving = stopAt(itinerary, position);
  const target = stopsOn(itinerary, date);
  if (target.length >= MAX_STOPS_PER_DATE) {
    return { ok: false, reason: "dateFull" };
  }
  const without = withStops(
    itinerary,
    position.date,
    stopsOn(itinerary, position.date).filter((stop) => stop !== moving),
  );
  return { ok: true, itinerary: withStops(without, date, [...target, moving]) };
}

/**
 * Changes a stop's place. The server gives the stop a new identity, so the
 * existing one is sent with the new place, and its selections are cleared.
 */
export function replaceStopPlace(
  itinerary: EditableDay[],
  position: StopPosition,
  placeId: string,
): EditableDay[] {
  return updateStop(itinerary, position, (stop) => ({
    ...stop,
    placeId,
    selections: [],
  }));
}

export function removeStop(
  itinerary: EditableDay[],
  position: StopPosition,
): EditableDay[] {
  const removed = stopAt(itinerary, position);
  return withStops(
    itinerary,
    position.date,
    stopsOn(itinerary, position.date).filter((stop) => stop !== removed),
  );
}

/**
 * Selects or clears one option for the given participants at a stop. A
 * participant left with no options loses their selection entry.
 */
export function setOption(
  itinerary: EditableDay[],
  position: StopPosition,
  participantIds: string[],
  optionId: string,
  selected: boolean,
): EditableDay[] {
  return updateStop(itinerary, position, (stop) => {
    const selections = [...stop.selections];
    for (const participantId of participantIds) {
      const found = selections.findIndex(
        (item) => item.participantId === participantId,
      );
      const index = found < 0 ? selections.length : found;
      const { optionIds, quantities } = selections[index] ?? { optionIds: [] };
      const others = optionIds.filter((id) => id !== optionId);
      const next = !selected
        ? others
        : optionIds.includes(optionId)
          ? optionIds
          : [...optionIds, optionId];
      // A cleared option forgets its quantity.
      const kept = { ...quantities };
      if (!selected) delete kept[optionId];
      selections[index] = selectionOf(participantId, next, kept);
    }
    return {
      ...stop,
      selections: selections.filter((item) => item.optionIds.length > 0),
    };
  });
}

/** Sets how many units of a selected option one participant takes. */
export function setQuantity(
  itinerary: EditableDay[],
  position: StopPosition,
  participantId: string,
  optionId: string,
  quantity: number,
): EditableDay[] {
  return updateStop(itinerary, position, (stop) => ({
    ...stop,
    selections: stop.selections.map((item) =>
      item.participantId === participantId && item.optionIds.includes(optionId)
        ? selectionOf(participantId, item.optionIds, {
            ...item.quantities,
            [optionId]: quantity,
          })
        : item,
    ),
  }));
}
