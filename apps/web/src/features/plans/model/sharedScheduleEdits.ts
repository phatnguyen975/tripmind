import type {
  Schedule,
  SchedulePlace,
  SharedScheduleEvaluation,
} from "../api/scheduleSchemas";
import type { SharedScheduleEditPayload } from "../api/schedulesApi";

export interface SharedEditOption {
  optionId: string;
  name: string;
  priceVnd: number | null;
  visitChargeRelation: "coversVisit" | "addOn" | "unresolved" | null;
  available: boolean;
  quantity: number;
}

export interface SharedEditSelection {
  participantId: string;
  options: SharedEditOption[];
}

export interface SharedEditStop {
  stopId: string;
  place: SchedulePlace;
  startMinute: number;
  endMinute: number;
  selections: SharedEditSelection[];
}

export interface SharedEditDay {
  date: string;
  stops: SharedEditStop[];
}

export interface SharedScheduleProposal {
  scheduleId: string;
  revision: number;
  mode: "manual" | "agent";
  days: Schedule["days"];
  startingPlace: SchedulePlace;
  participants: Schedule["participants"];
  acceptedItinerary: SharedEditDay[];
  itinerary: SharedEditDay[];
}

const DEFAULT_STOP_DURATION_MINUTES = 60;

function cloneItinerary(itinerary: SharedEditDay[]): SharedEditDay[] {
  return itinerary.map((day) => ({
    date: day.date,
    stops: day.stops.map((stop) => ({
      ...stop,
      place: { ...stop.place },
      selections: stop.selections.map((sel) => ({
        participantId: sel.participantId,
        options: sel.options.map((opt) => ({ ...opt })),
      })),
    })),
  }));
}

function createLocalStopId(): string {
  if (
    typeof crypto !== "undefined" &&
    typeof crypto.randomUUID === "function"
  ) {
    return crypto.randomUUID();
  }
  return `local-stop-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

/**
 * Hydrates an in-memory shared schedule proposal from an accepted Schedule.
 * Normalizes omitted option quantities to 1 and preserves Agent Mode quantities.
 */
export function hydrateSharedScheduleProposal(
  schedule: Schedule,
): SharedScheduleProposal {
  const byDate = new Map(
    schedule.itinerary.map((day) => [
      day.date,
      day.stops.map((stop) => ({
        stopId: stop.stopId,
        place: { ...stop.place },
        startMinute: stop.startMinute,
        endMinute: stop.endMinute,
        selections: stop.selections.map((sel) => ({
          participantId: sel.participantId,
          options: sel.options.map((opt) => ({
            ...opt,
            quantity: opt.quantity ?? 1,
          })),
        })),
      })),
    ]),
  );

  const normalized: SharedEditDay[] = schedule.days.map((day) => ({
    date: day.date,
    stops: byDate.get(day.date) ?? [],
  }));

  return {
    scheduleId: schedule.scheduleId,
    revision: schedule.sharedEdit?.revision ?? schedule.revision ?? 1,
    mode: schedule.mode ?? "manual",
    days: schedule.days,
    startingPlace: schedule.startingPlace,
    participants: schedule.participants,
    acceptedItinerary: cloneItinerary(normalized),
    itinerary: cloneItinerary(normalized),
  };
}

/** Returns true when the local proposal differs from the hydrated accepted revision. */
export function isProposalDirty(proposal: SharedScheduleProposal): boolean {
  return (
    JSON.stringify(proposal.itinerary) !==
    JSON.stringify(proposal.acceptedItinerary)
  );
}

/** Resets the local proposal back to the hydrated accepted revision. */
export function resetSharedScheduleProposal(
  proposal: SharedScheduleProposal,
): SharedScheduleProposal {
  return {
    ...proposal,
    itinerary: cloneItinerary(proposal.acceptedItinerary),
  };
}

/** Adds a new stop to the specified saved trip date. */
export function addStopToDay(
  proposal: SharedScheduleProposal,
  date: string,
  place: SchedulePlace,
): SharedScheduleProposal {
  const daySpec = proposal.days.find((d) => d.date === date);
  if (!daySpec) return proposal;

  return {
    ...proposal,
    itinerary: proposal.itinerary.map((day) => {
      if (day.date !== date) return day;
      const lastStop = day.stops.at(-1);
      const startMinute = lastStop
        ? Math.min(
            lastStop.endMinute + 15,
            Math.max(
              daySpec.opensAtMinute,
              daySpec.closesAtMinute - DEFAULT_STOP_DURATION_MINUTES,
            ),
          )
        : daySpec.opensAtMinute;
      const endMinute = Math.min(
        startMinute + DEFAULT_STOP_DURATION_MINUTES,
        daySpec.closesAtMinute,
      );
      const newStop: SharedEditStop = {
        stopId: createLocalStopId(),
        place: { ...place },
        startMinute,
        endMinute: Math.max(endMinute, startMinute + 1),
        selections: [],
      };
      return { ...day, stops: [...day.stops, newStop] };
    }),
  };
}

/** Replaces the place of an existing stop and clears its prior selections. */
export function replaceStopPlace(
  proposal: SharedScheduleProposal,
  stopId: string,
  place: SchedulePlace,
): SharedScheduleProposal {
  return {
    ...proposal,
    itinerary: proposal.itinerary.map((day) => ({
      ...day,
      stops: day.stops.map((stop) =>
        stop.stopId === stopId
          ? { ...stop, place: { ...place }, selections: [] }
          : stop,
      ),
    })),
  };
}

/** Removes a stop from the proposal. */
export function removeStop(
  proposal: SharedScheduleProposal,
  stopId: string,
): SharedScheduleProposal {
  return {
    ...proposal,
    itinerary: proposal.itinerary.map((day) => ({
      ...day,
      stops: day.stops.filter((stop) => stop.stopId !== stopId),
    })),
  };
}

/** Moves a stop one position up or down within its current day. */
export function reorderStop(
  proposal: SharedScheduleProposal,
  stopId: string,
  direction: "up" | "down",
): SharedScheduleProposal {
  return {
    ...proposal,
    itinerary: proposal.itinerary.map((day) => {
      const idx = day.stops.findIndex((s) => s.stopId === stopId);
      if (idx === -1) return day;
      const targetIdx = direction === "up" ? idx - 1 : idx + 1;
      if (targetIdx < 0 || targetIdx >= day.stops.length) return day;
      const nextStops = [...day.stops];
      const [moved] = nextStops.splice(idx, 1);
      nextStops.splice(targetIdx, 0, moved);
      return { ...day, stops: nextStops };
    }),
  };
}

/** Moves a stop to another saved trip date. */
export function moveStopToDay(
  proposal: SharedScheduleProposal,
  stopId: string,
  targetDate: string,
): SharedScheduleProposal {
  if (!proposal.days.some((d) => d.date === targetDate)) return proposal;
  let movedStop: SharedEditStop | null = null;
  const withoutStop = proposal.itinerary.map((day) => {
    const found = day.stops.find((s) => s.stopId === stopId);
    if (found) {
      if (day.date === targetDate) return day;
      movedStop = found;
      return { ...day, stops: day.stops.filter((s) => s.stopId !== stopId) };
    }
    return day;
  });
  if (!movedStop) return proposal;

  return {
    ...proposal,
    itinerary: withoutStop.map((day) =>
      day.date === targetDate
        ? { ...day, stops: [...day.stops, movedStop!] }
        : day,
    ),
  };
}

/** Updates a stop's start time and duration, computing the displayed end time. */
export function updateStopTime(
  proposal: SharedScheduleProposal,
  stopId: string,
  startMinute: number,
  durationMinutes: number,
): SharedScheduleProposal {
  const safeStart = Math.max(0, Math.min(2879, Math.trunc(startMinute)));
  const safeDuration = Math.max(1, Math.trunc(durationMinutes));
  const endMinute = Math.min(2880, safeStart + safeDuration);
  return {
    ...proposal,
    itinerary: proposal.itinerary.map((day) => ({
      ...day,
      stops: day.stops.map((stop) =>
        stop.stopId === stopId
          ? { ...stop, startMinute: safeStart, endMinute }
          : stop,
      ),
    })),
  };
}

/** Updates a participant's selected options and quantities for a stop. */
export function updateParticipantSelections(
  proposal: SharedScheduleProposal,
  stopId: string,
  participantId: string,
  options: SharedEditOption[],
): SharedScheduleProposal {
  return {
    ...proposal,
    itinerary: proposal.itinerary.map((day) => ({
      ...day,
      stops: day.stops.map((stop) => {
        if (stop.stopId !== stopId) return stop;
        const normalizedOptions = options.map((opt) => ({
          ...opt,
          quantity: Math.max(1, Math.trunc(opt.quantity)),
        }));
        const existingIdx = stop.selections.findIndex(
          (s) => s.participantId === participantId,
        );
        const nextSelections = [...stop.selections];
        if (existingIdx === -1) {
          nextSelections.push({ participantId, options: normalizedOptions });
        } else {
          nextSelections[existingIdx] = {
            participantId,
            options: normalizedOptions,
          };
        }
        return { ...stop, selections: nextSelections };
      }),
    })),
  };
}

/** Serializes an in-memory proposal to the shared-schedule-edit wire format. */
export function serializeSharedScheduleProposal(
  proposal: SharedScheduleProposal,
): SharedScheduleEditPayload {
  return {
    revision: proposal.revision,
    itinerary: proposal.itinerary.map((day) => ({
      date: day.date,
      stops: day.stops.map((stop) => ({
        stopId: stop.stopId,
        placeId: stop.place.placeId,
        startMinute: stop.startMinute,
        endMinute: stop.endMinute,
        selections: stop.selections.map((sel) => ({
          participantId: sel.participantId,
          options: sel.options.map((opt) => ({
            optionId: opt.optionId,
            quantity: proposal.mode === "manual" ? 1 : opt.quantity,
          })),
        })),
      })),
    })),
  };
}

export interface SharedEditConflictState {
  attemptedProposal: SharedScheduleProposal;
  latestSchedule: Schedule;
}

export interface SharedEditSessionState {
  proposal: SharedScheduleProposal | null;
  evaluation: SharedScheduleEvaluation | null;
  conflict: SharedEditConflictState | null;
}

export function createSharedEditSessionState(
  proposal: SharedScheduleProposal,
): {
  proposal: SharedScheduleProposal;
  evaluation: SharedScheduleEvaluation | null;
  conflict: SharedEditConflictState | null;
} {
  return {
    proposal,
    evaluation: null,
    conflict: null,
  };
}

export function applyEvaluationSuccess<
  T extends { proposal: SharedScheduleProposal | null },
>(state: T, evaluation: SharedScheduleEvaluation) {
  return {
    ...state,
    evaluation,
  };
}

export function applyLocalProposalEdit<
  T extends {
    proposal: SharedScheduleProposal | null;
    evaluation: SharedScheduleEvaluation | null;
  },
>(state: T, nextProposal: SharedScheduleProposal) {
  return {
    ...state,
    proposal: nextProposal,
    evaluation: null,
  };
}

export function enterConflictRecovery(
  state: { proposal: SharedScheduleProposal },
  latestSchedule: Schedule,
): {
  proposal: SharedScheduleProposal;
  evaluation: null;
  conflict: SharedEditConflictState;
} {
  return {
    proposal: hydrateSharedScheduleProposal(latestSchedule),
    evaluation: null,
    conflict: {
      attemptedProposal: state.proposal,
      latestSchedule,
    },
  };
}

export function clearSharedEditSessionState(): SharedEditSessionState {
  return {
    proposal: null,
    evaluation: null,
    conflict: null,
  };
}
