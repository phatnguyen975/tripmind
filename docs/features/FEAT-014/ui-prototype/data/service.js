import { places, travelers, tripDays } from "./fixtures.js";

export function availableOptions(stop, mode) {
  const place = places[stop.place];
  if (mode === "manual" || place.options.some((option) => option.covers))
    return place.options;
  return [
    {
      id: "admission",
      vi: place.base ? "Vé vào cửa" : "Vào cửa miễn phí",
      en: place.base ? "Admission" : "Free entry",
      covers: true,
      price: place.base,
    },
    ...place.options,
  ];
}

export function evaluate(
  stops,
  { mode, scenario, priceShift = 0, budget = 500000 },
) {
  const estimates = travelers.map((traveler) => ({
    ...traveler,
    cost: 0,
    complete: true,
  }));
  const issues = [];
  const warnings = [];
  const costs = new Map();
  if (stops.length === 0) issues.push({ code: "empty" });

  for (const date of tripDays) {
    let previousEnd = null;
    const day = stops.filter((stop) => stop.date === date);
    for (const stop of day) {
      if (
        stop.start < 480 ||
        stop.duration < 1 ||
        stop.start + stop.duration > 1140
      ) {
        issues.push({ code: "hours", stopId: stop.id });
      }
      if (previousEnd !== null && stop.start < previousEnd + 15) {
        issues.push({ code: "gap", stopId: stop.id });
      }
      previousEnd = stop.start + stop.duration;

      if (
        scenario === "checks" &&
        !places[stop.place].indoor &&
        stop.start >= 780
      ) {
        issues.push({ code: "rain", stopId: stop.id });
      }
      if (scenario === "checks" && stop.place === "museum") {
        warnings.push({ code: "holiday", stopId: stop.id });
      }
      const byTraveler = [];
      for (const estimate of estimates) {
        const options = availableOptions(stop, mode).filter(
          (option) => stop.selections[estimate.id]?.[option.id],
        );
        const covering = options.find((option) => option.covers);
        if (mode === "agent" && !covering) {
          estimate.complete = false;
          issues.push({
            code: "missingOption",
            stopId: stop.id,
            person: estimate.name,
          });
        }
        const optionCost = options.reduce((sum, option) => {
          const price =
            option.price + (option.id === "coffee" ? priceShift : 0);
          return sum + price * stop.selections[estimate.id][option.id];
        }, 0);
        const cost =
          optionCost +
          (mode === "manual" && !covering ? places[stop.place].base : 0);
        estimate.cost += cost;
        byTraveler.push({ name: estimate.name, cost });
      }
      costs.set(stop.id, byTraveler);
    }
  }

  const total = estimates.reduce((sum, row) => sum + row.cost, 0);
  if (total > budget) issues.push({ code: "budget" });
  return { estimates, issues, warnings, costs, total, budget };
}

export function describeChanges(before, after) {
  const initial = new Map(before.map((stop) => [stop.id, stop]));
  const current = new Map(after.map((stop) => [stop.id, stop]));
  const oldPositions = new Map();
  const newPositions = new Map();
  for (const day of tripDays) {
    before
      .filter((stop) => stop.date === day)
      .forEach((stop, index) => oldPositions.set(stop.id, index));
    after
      .filter((stop) => stop.date === day)
      .forEach((stop, index) => newPositions.set(stop.id, index));
  }
  const changes = [];
  for (const stop of before) {
    if (!current.has(stop.id)) changes.push({ kind: "removed", stop });
  }
  for (const stop of after) {
    const old = initial.get(stop.id);
    if (!old) changes.push({ kind: "added", stop });
    else if (
      JSON.stringify(old) !== JSON.stringify(stop) ||
      oldPositions.get(stop.id) !== newPositions.get(stop.id)
    ) {
      changes.push({ kind: "changed", stop });
    }
  }
  return changes;
}
