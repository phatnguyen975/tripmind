// Simulated Itinerary Planning API. Responses follow the shapes, status codes
// and problem types in docs/contracts/paths/planning/. The rule checks below
// stand in for the backend Schedule Rules so the prototype can show their
// results; they are not the rule implementation. Nothing here calls a backend.
import { places as releasePlaces } from "../../../FEAT-002/ui-prototype/data/hcm-r1.js";
import {
  seed,
  planningPlaceIds,
  placeFacts,
  optionRelations,
  fixtureOptions,
  travelMinutes,
  holidays,
  calendarYears,
  holidayHours,
} from "./fixtures.js";
import { words } from "./messages.js";

const HOUR = 3600_000;
const DAY = 24 * HOUR;
const byId = new Map(releasePlaces.map((p) => [p.id, p]));
const index = new Map(planningPlaceIds.map((id, i) => [id, i]));
const toMinutes = (hhmm) => {
  const [h, m] = hhmm.split(":").map(Number);
  return h * 60 + m;
};
// Ho Chi Minh City has no daylight saving time: local time is UTC+7.
export const localDate = (iso) =>
  new Date(Date.parse(iso) + 7 * HOUR).toISOString().slice(0, 10);
export const addDays = (date, n) =>
  new Date(Date.parse(`${date}T00:00:00Z`) + n * DAY)
    .toISOString()
    .slice(0, 10);
const weekday = (date) => (new Date(`${date}T00:00:00Z`).getUTCDay() + 6) % 7;
const instant = (date, minute) =>
  Date.parse(`${date}T00:00:00+07:00`) + minute * 60_000;
const uuid = () => crypto.randomUUID();

// The simulated store survives reloads in this tab, so a draft persists the
// way the backend keeps it; Reset prototype clears it.
const STORE = "tripmind-004-state";
const storage = typeof sessionStorage === "undefined" ? null : sessionStorage;

export function createService() {
  let state;
  let locale = "vi";
  const save = () => storage?.setItem(STORE, JSON.stringify(state));
  const reset = () => {
    state = structuredClone(seed);
    storage?.removeItem(STORE);
  };
  const stored = storage?.getItem(STORE);
  if (stored) state = JSON.parse(stored);
  else reset();

  const say = (key, values = {}) =>
    String(words[locale][key] ?? key).replace(
      /\{(\w+)\}/g,
      (_, k) => values[k] ?? "",
    );
  const delay = () => new Promise((r) => setTimeout(r, state.latency));
  const problem = (status, type, extra = {}) => ({
    status,
    body: {
      type: `urn:tripmind:problem:${type}`,
      title: type,
      status,
      detail: say(`problem.${type}`),
      ...extra,
    },
  });
  const ok = (status, body) => ({ status, body });

  // ---------- Release facts ----------

  const releaseActive = () => state.release !== "none";
  const placeInRelease = (id) => releaseActive() && index.has(id);
  const optionsOf = (placeId) => {
    const base = (byId.get(placeId)?.options ?? []).map((o) => ({
      id: o.id,
      placeId,
      name: o.name,
      kind: o.kind,
      priceVnd: o.priceVnd,
    }));
    return [...base, ...fixtureOptions.filter((o) => o.placeId === placeId)]
      .filter((o) => !(state.release === "hcm-r2" && o.id === "p015-m2"))
      .map((o) =>
        state.release === "hcm-r2" && o.id === "p001-d1"
          ? { ...o, priceVnd: 30000 }
          : o,
      );
  };
  const optionFacts = (id) => {
    const placeId = id.split("-")[0];
    const latest = [
      ...(byId.get(placeId)?.options ?? []),
      ...fixtureOptions,
    ].find((o) => o.id === id);
    const current = optionsOf(placeId).find((o) => o.id === id);
    const available = releaseActive() && Boolean(current);
    return {
      optionId: id,
      name: latest?.name ?? id,
      priceVnd: available ? current.priceVnd : null,
      visitChargeRelation: available ? optionRelations[id] : null,
      available,
    };
  };
  const placeRef = (id) => {
    const p = byId.get(id);
    return {
      placeId: id,
      nameVi: p.nameVi,
      nameEn: p.nameEn,
      indoorOutdoor: placeFacts[id].indoorOutdoor,
      available: placeInRelease(id),
    };
  };

  // ---------- Access ----------

  const today = () => localDate(state.clock);
  const eligible = (accountId) => {
    const a = state.accounts[accountId];
    return a && a.role === "member" && a.status === "active";
  };
  function guard(account) {
    if (state.mode === "error") return problem(500, "internal-error");
    if (!account || state.mode === "expired")
      return problem(401, "invalid-access-token");
    if (!eligible(account)) return problem(403, "access-denied");
    return null;
  }
  const memberOf = (groupId, account) =>
    state.groups[groupId]?.members.some((m) => m.id === account);
  const findSession = (account, id) =>
    state.sessions.find((s) => s.sessionId === id && s.creator === account);

  // ---------- Rules (stand-in for the backend Schedule Rules) ----------

  function periodsFor(placeId, civil) {
    const exception = holidays[civil] && holidayHours[civil]?.[placeId];
    if (exception) return exception;
    const weekly = byId.get(placeId).hours[weekday(civil)] ?? [];
    return weekly.map(([a, b]) => [toMinutes(a), toMinutes(b)]);
  }
  // Applicable periods around a trip date, in minutes from its local midnight.
  // Touching periods merge, so a place open around the clock stays open.
  function applicablePeriods(placeId, date) {
    const list = [];
    for (const offset of [-1, 0, 1]) {
      const civil = addDays(date, offset);
      for (const [a, b] of periodsFor(placeId, civil))
        list.push([a + offset * 1440, b + offset * 1440]);
    }
    list.sort((x, y) => x[0] - y[0]);
    const merged = [];
    for (const p of list) {
      const last = merged.at(-1);
      if (last && p[0] <= last[1]) last[1] = Math.max(last[1], p[1]);
      else merged.push([...p]);
    }
    return merged;
  }
  const travel = (from, to) => travelMinutes[index.get(from)][index.get(to)];
  const rainAt = (ms) => {
    if (state.forecast === "outage") return undefined;
    const horizonEnd = Date.parse(state.clock) + 7 * DAY;
    if (ms < Date.parse(state.clock) - HOUR || ms >= horizonEnd) return null;
    if (state.forecast === "rain") {
      if (ms === instant("2026-12-12", 840)) return 70;
      if (ms === instant("2026-12-12", 900)) return 60;
    }
    return 10;
  };

  function costsFor(stop, participantId, violations, date) {
    const sel =
      stop.selections.find((x) => x.participantId === participantId)
        ?.optionIds ?? [];
    let visit = placeFacts[stop.placeId].defaultVisitVnd;
    let addOns = 0;
    const covers = [];
    for (const id of sel) {
      const facts = optionFacts(id);
      if (!facts.available) {
        violations.push({
          code: "optionNotInRelease",
          message: say("v.optionNotInRelease", { option: facts.name }),
          date,
          stopId: stop.stopId,
          optionId: id,
        });
        continue;
      }
      if (facts.visitChargeRelation === "coversVisit") covers.push(facts);
      else if (facts.visitChargeRelation === "addOn") addOns += facts.priceVnd;
      else
        violations.push({
          code: "optionUnresolved",
          message: say("v.optionUnresolved", { option: facts.name }),
          date,
          stopId: stop.stopId,
          participantId,
          optionId: id,
        });
    }
    if (covers.length > 1) {
      visit = null;
      violations.push({
        code: "multipleVisitOptions",
        message: say("v.multipleVisitOptions"),
        date,
        stopId: stop.stopId,
        participantId,
      });
    } else if (covers.length === 1) visit = covers[0].priceVnd;
    else if (visit === null)
      violations.push({
        code: "visitChargeUnresolved",
        message: say("v.visitChargeUnresolved"),
        date,
        stopId: stop.stopId,
        participantId,
      });
    return {
      participantId,
      visitChargeVnd: visit,
      addOnsVnd: addOns,
      totalVnd: visit === null ? null : visit + addOns,
    };
  }

  function evaluate(s) {
    const violations = [];
    const warnings = [];
    const tripDates = new Set(s.days.map((d) => d.date));
    const nameOf = (id) => {
      const p = byId.get(id);
      return locale === "en" ? (p.nameEn ?? p.nameVi) : p.nameVi;
    };
    const push = (list, entry) =>
      list.push({
        date: null,
        civilDate: null,
        stopId: null,
        participantId: null,
        optionId: null,
        ...entry,
      });
    const allStops = s.itinerary.flatMap((d) => d.stops);
    if (allStops.length === 0)
      push(violations, {
        code: "scheduleEmpty",
        message: say("v.scheduleEmpty"),
      });
    if (s.days[0].date < today())
      push(violations, {
        code: "tripDatePast",
        message: say("v.tripDatePast"),
        date: s.days[0].date,
      });
    if (!placeInRelease(s.startingPlaceId))
      push(violations, {
        code: "placeNotInRelease",
        message: say("v.startingPlaceNotInRelease"),
      });
    for (const id of s.participantIds)
      if (!eligible(id))
        push(violations, {
          code: "participantIneligible",
          message: say("v.participantIneligible", {
            name: state.accounts[id].name,
          }),
          participantId: id,
        });
    const unverifiedDates = new Set();
    const stopCosts = [];
    for (const day of s.itinerary) {
      const window = s.days.find((d) => d.date === day.date);
      day.stops.forEach((stop, i) => {
        const date = day.date;
        const base = { date, stopId: stop.stopId };
        const place = nameOf(stop.placeId);
        const costViolations = [];
        stopCosts.push({
          stopId: stop.stopId,
          costs: s.participantIds.map((pid) =>
            costsFor(stop, pid, costViolations, date),
          ),
        });
        costViolations.forEach((v) => push(violations, v));
        if (!tripDates.has(date)) {
          push(violations, {
            ...base,
            code: "outsideTripDates",
            message: say("v.outsideTripDates", { place }),
          });
          return;
        }
        if (!placeInRelease(stop.placeId)) {
          push(violations, {
            ...base,
            code: "placeNotInRelease",
            message: say("v.placeNotInRelease", { place }),
          });
          return;
        }
        if (
          stop.startMinute < window.opensAtMinute ||
          stop.endMinute > window.closesAtMinute
        )
          push(violations, {
            ...base,
            code: "outsideDailyWindow",
            message: say("v.outsideDailyWindow", { place }),
          });
        const prev = day.stops[i - 1];
        if (prev && stop.startMinute < prev.startMinute)
          push(violations, {
            ...base,
            code: "stopOrder",
            message: say("v.stopOrder", { place }),
          });
        else if (prev && stop.startMinute < prev.endMinute)
          push(violations, {
            ...base,
            code: "stopOverlap",
            message: say("v.stopOverlap", { place }),
          });
        else {
          const from = prev ? prev.placeId : s.startingPlaceId;
          const gapStart = prev ? prev.endMinute : window.opensAtMinute;
          const need = placeInRelease(from) ? travel(from, stop.placeId) : 0;
          if (stop.startMinute - gapStart < need)
            push(violations, {
              ...base,
              code: "travelGap",
              message: say("v.travelGap", {
                minutes: need,
                from: prev ? nameOf(prev.placeId) : nameOf(s.startingPlaceId),
                place,
              }),
            });
        }
        const startCivil = addDays(date, Math.floor(stop.startMinute / 1440));
        const civil = startCivil !== date ? startCivil : null;
        const year = Number(startCivil.slice(0, 4));
        const closure =
          holidays[startCivil] &&
          holidayHours[startCivil]?.[stop.placeId]?.length === 0;
        if (closure)
          push(violations, {
            ...base,
            civilDate: civil,
            code: "holidayClosure",
            message: say("v.holidayClosure", { place }),
          });
        else if (
          !applicablePeriods(stop.placeId, date).some(
            ([a, b]) => stop.startMinute >= a && stop.endMinute <= b,
          )
        )
          push(violations, {
            ...base,
            civilDate: civil,
            code: "openingPeriod",
            message: say("v.openingPeriod", { place }),
          });
        if (!calendarYears.includes(year)) {
          if (!unverifiedDates.has(startCivil)) {
            unverifiedDates.add(startCivil);
            push(warnings, {
              date,
              civilDate: civil,
              code: "holidayCalendarUnavailable",
              message: say("w.holidayCalendarUnavailable"),
            });
          }
        } else if (
          holidays[startCivil] &&
          !holidayHours[startCivil]?.[stop.placeId]
        )
          push(warnings, {
            ...base,
            civilDate: civil,
            code: "holidayHoursUnverified",
            message: say("w.holidayHoursUnverified", { place }),
          });
        if (placeFacts[stop.placeId].indoorOutdoor === "outdoor") {
          let missing = false;
          let rainy = false;
          const start = instant(date, stop.startMinute);
          const end = instant(date, stop.endMinute);
          for (let h = start - (start % HOUR); h < end; h += HOUR) {
            const p = rainAt(h);
            if (p === undefined) missing = true;
            else if (p !== null && p > 60) rainy = true;
          }
          if (rainy)
            push(violations, {
              ...base,
              code: "rain",
              message: say("v.rain", { place }),
            });
          if (missing && start < Date.parse(state.clock) + 7 * DAY)
            push(warnings, {
              ...base,
              code: "forecastUnavailable",
              message: say("w.forecastUnavailable", { place }),
            });
        }
      });
    }
    const participants = s.participantIds.map((pid) => {
      const mine = stopCosts.flatMap((x) =>
        x.costs.filter((c) => c.participantId === pid),
      );
      return {
        participantId: pid,
        displayName: state.accounts[pid].name,
        estimateVnd: mine.reduce((sum, c) => sum + (c.totalVnd ?? 0), 0),
        complete: mine.every((c) => c.totalVnd !== null),
        exceedsApplicableCap: false,
      };
    });
    const totalVnd = participants.reduce((sum, p) => sum + p.estimateVnd, 0);
    const group = s.groupId ? state.groups[s.groupId] : null;
    const budget = group
      ? { kind: "group", amountVnd: group.budgetVnd }
      : { kind: "individual", amountVnd: s.individualBudgetVnd };
    if (!group && totalVnd > budget.amountVnd)
      push(violations, {
        code: "individualBudgetExceeded",
        message: say("v.individualBudgetExceeded"),
      });
    if (group) {
      if (totalVnd > group.budgetVnd)
        push(violations, {
          code: "groupBudgetExceeded",
          message: say("v.groupBudgetExceeded"),
        });
      const caps = group.members
        .filter((m) => s.participantIds.includes(m.id) && eligible(m.id))
        .map((m) => m.capVnd)
        .filter((c) => c !== null);
      const cap = caps.length ? Math.min(...caps) : null;
      for (const p of participants)
        if (cap !== null && p.estimateVnd > cap) {
          p.exceedsApplicableCap = true;
          push(violations, {
            code: "participantCapExceeded",
            message: say("v.participantCapExceeded", { name: p.displayName }),
            participantId: p.participantId,
          });
        }
    }
    const digestSource = JSON.stringify([
      s.participantIds,
      stopCosts.map((x) =>
        x.costs.map((c) => [
          x.stopId,
          c.participantId,
          c.visitChargeVnd,
          c.addOnsVnd,
        ]),
      ),
    ]);
    let hash = 2166136261;
    for (const ch of digestSource)
      hash = Math.imul(hash ^ ch.charCodeAt(0), 16777619) >>> 0;
    return {
      evaluatedAt: state.clock,
      release: { version: state.release },
      inputRevision: s.inputRevision,
      draftRevision: s.draftRevision,
      budget,
      participants,
      stops: stopCosts,
      totalVnd,
      violations,
      warnings,
      saveable: violations.length === 0,
      estimateDigest: `e1.${hash.toString(16)}`,
    };
  }

  // ---------- Representations ----------

  const draftOut = (s) => ({
    draftRevision: s.draftRevision,
    itinerary: s.itinerary.map((d) => ({
      date: d.date,
      stops: d.stops.map((st) => ({
        stopId: st.stopId,
        place: placeRef(st.placeId),
        startMinute: st.startMinute,
        endMinute: st.endMinute,
        selections: st.selections
          .filter((x) => x.optionIds.length)
          .map((x) => ({
            participantId: x.participantId,
            options: x.optionIds.map(optionFacts),
          })),
      })),
    })),
  });
  function sessionOut(s) {
    const group = s.groupId ? state.groups[s.groupId] : null;
    const organizerFirst = group
      ? [...group.members].sort(
          (a, b) => (b.id === group.organizer) - (a.id === group.organizer),
        )
      : [];
    const open = s.state === "open";
    return {
      sessionId: s.sessionId,
      mode: s.mode,
      state: s.state,
      scheduleId: s.scheduleId,
      createdAt: s.createdAt,
      updatedAt: s.updatedAt,
      inputRevision: s.inputRevision,
      inputs: {
        scope: group ? "group" : "individual",
        group: group ? { groupId: s.groupId, name: group.name } : null,
        days: s.days,
        startingPlace: placeRef(s.startingPlaceId),
        individualBudgetVnd: group ? null : s.individualBudgetVnd,
        participants: s.participantIds.map((id) => ({
          participantId: id,
          displayName: state.accounts[id].name,
          isCreator: id === s.creator,
        })),
      },
      participantChoices: group
        ? {
            eligibleMembers: organizerFirst
              .filter((m) => eligible(m.id))
              .map((m) => ({
                memberId: m.id,
                displayName: state.accounts[m.id].name,
                isOrganizer: m.id === group.organizer,
              })),
            unavailableMembers: group.members
              .filter((m) => !eligible(m.id))
              .map((m) => ({
                memberId: m.id,
                displayName: state.accounts[m.id].name,
              })),
          }
        : null,
      draft: draftOut(s),
      evaluationStatus: !open
        ? "closed"
        : releaseActive()
          ? "available"
          : "unavailable",
      evaluation: open && releaseActive() ? evaluate(s) : null,
    };
  }
  function budgetStatus(sch) {
    const group = state.groups[sch.groupId];
    const total = sch.participants.reduce((a, p) => a + p.estimateVnd, 0);
    const caps = group.members
      .filter(
        (m) =>
          sch.participants.some((p) => p.participantId === m.id) &&
          eligible(m.id),
      )
      .map((m) => m.capVnd)
      .filter((c) => c !== null);
    const cap = caps.length ? Math.min(...caps) : null;
    const over = sch.participants
      .filter((p) => cap !== null && p.estimateVnd > cap)
      .map((p) => p.participantId);
    const exceeded = [];
    if (total > group.budgetVnd) exceeded.push("groupBudget");
    if (over.length) exceeded.push("applicableCap");
    return {
      state: exceeded.length ? "overBudget" : "withinLimits",
      currentGroupBudgetVnd: group.budgetVnd,
      exceededLimits: exceeded,
      participantsOverCap: over,
    };
  }
  const scheduleSummary = (sch) => ({
    scheduleId: sch.scheduleId,
    mode: sch.mode,
    scope: sch.groupId ? "group" : "individual",
    group: sch.groupId
      ? { groupId: sch.groupId, name: state.groups[sch.groupId].name }
      : null,
    startDate: sch.days[0].date,
    endDate: sch.days.at(-1).date,
    creatorDisplayName: state.accounts[sch.creator].name,
    savedAt: sch.savedAt,
    budgetStatus: sch.groupId ? budgetStatus(sch) : null,
  });
  const scheduleOut = (sch) => {
    const asSession = { ...sch, draftRevision: 1 };
    const saved = draftOut(asSession).itinerary.map((d) => ({
      ...d,
      stops: d.stops.map((st) => ({
        ...st,
        place: { ...st.place, available: true },
        selections: st.selections.map((x) => ({
          ...x,
          options: x.options.map((o) =>
            o.available ? o : savedOption(o.optionId),
          ),
        })),
      })),
    }));
    return {
      ...scheduleSummary(sch),
      release: { version: sch.release },
      days: sch.days,
      startingPlace: { ...placeRef(sch.startingPlaceId), available: true },
      participants: sch.participants.map((p) => ({
        ...p,
        displayName: state.accounts[p.participantId].name,
      })),
      itinerary: saved,
      totalVnd: sch.participants.reduce((a, p) => a + p.estimateVnd, 0),
      budgetAtAcceptanceVnd: sch.budgetAtAcceptanceVnd,
      warnings: sch.warnings.map((w) => ({
        ...w,
        message: say(`w.${w.code}`, { place: w.place ?? "" }),
      })),
    };
  };
  // Saved schedules keep the facts of their accepted release.
  const savedOption = (id) => {
    const placeId = id.split("-")[0];
    const o = [...(byId.get(placeId)?.options ?? []), ...fixtureOptions].find(
      (x) => x.id === id,
    );
    return {
      optionId: id,
      name: o.name,
      priceVnd: o.priceVnd,
      visitChargeRelation: optionRelations[id],
      available: true,
    };
  };

  // ---------- Validation helpers ----------

  const fieldError = (pointer, key) => ({
    pointer,
    code: "invalid",
    message: say(key),
  });
  function checkDays(days, errors, checkFirstDate) {
    if (!Array.isArray(days) || days.length < 1 || days.length > 7) {
      errors.push(fieldError("/days", "e.daysCount"));
      return;
    }
    days.forEach((d, i) => {
      if (i > 0 && d.date !== addDays(days[i - 1].date, 1))
        errors.push(fieldError(`/days/${i}/date`, "e.consecutive"));
      if (
        !(d.opensAtMinute >= 0 && d.opensAtMinute <= 1439) ||
        !(d.closesAtMinute > d.opensAtMinute) ||
        d.closesAtMinute - d.opensAtMinute > 1440
      )
        errors.push(fieldError(`/days/${i}/closesAtMinute`, "e.window"));
      const next = days[i + 1];
      if (next && d.closesAtMinute - 1440 > next.opensAtMinute)
        errors.push(fieldError(`/days/${i}/closesAtMinute`, "e.overlap"));
    });
    if (checkFirstDate) {
      const first = days[0].date;
      if (first < today() || first > addDays(today(), 365))
        errors.push(fieldError("/days/0/date", "e.firstDate"));
    }
  }
  const validBudget = (v) => Number.isInteger(v) && v >= 1000 && v <= 1e9;
  const invalid = (errors) => problem(422, "invalid-input", { errors });

  // ---------- Operations ----------

  const ops = {
    listSessions(account) {
      const g = guard(account);
      if (g) return g;
      const items = state.sessions
        .filter((s) => s.creator === account && s.state === "open")
        .sort((a, b) => b.updatedAt.localeCompare(a.updatedAt))
        .map((s) => ({
          sessionId: s.sessionId,
          mode: s.mode,
          scope: s.groupId ? "group" : "individual",
          group: s.groupId
            ? { groupId: s.groupId, name: state.groups[s.groupId].name }
            : null,
          startDate: s.days[0].date,
          endDate: s.days.at(-1).date,
          updatedAt: s.updatedAt,
        }));
      return ok(200, { items, nextCursor: null });
    },
    startSession(account, body) {
      const g = guard(account);
      if (g) return g;
      if (
        body.scope === "group" &&
        body.groupId &&
        !memberOf(body.groupId, account)
      )
        return problem(404, "group-not-found");
      if (!releaseActive()) return problem(503, "places-unavailable");
      const errors = [];
      checkDays(body.days, errors, true);
      if (!index.has(body.startingPlaceId))
        errors.push(fieldError("/startingPlaceId", "e.startingPlace"));
      if (body.scope === "individual" && !validBudget(body.individualBudgetVnd))
        errors.push(fieldError("/individualBudgetVnd", "e.budget"));
      if (body.scope === "group" && !body.groupId)
        errors.push(fieldError("/groupId", "e.group"));
      if (body.scope === "individual" && body.groupId)
        errors.push(fieldError("/groupId", "e.groupForIndividual"));
      if (errors.length) return invalid(errors);
      const group = body.groupId ? state.groups[body.groupId] : null;
      if (group && group.budgetVnd === null)
        return problem(409, "group-budget-required");
      if (
        state.sessions.filter(
          (s) => s.creator === account && s.state === "open",
        ).length >= 20
      )
        return problem(409, "open-session-limit");
      const s = {
        sessionId: uuid(),
        creator: account,
        mode: "manual",
        state: "open",
        scheduleId: null,
        createdAt: state.clock,
        updatedAt: state.clock,
        inputRevision: 1,
        draftRevision: 1,
        groupId: body.groupId ?? null,
        days: body.days,
        startingPlaceId: body.startingPlaceId,
        individualBudgetVnd: group ? null : body.individualBudgetVnd,
        participantIds: group
          ? group.members.filter((m) => eligible(m.id)).map((m) => m.id)
          : [account],
        itinerary: [],
      };
      state.sessions.push(s);
      return ok(201, sessionOut(s));
    },
    getSession(account, id) {
      const g = guard(account);
      if (g) return g;
      const s = findSession(account, id);
      if (!s) return problem(404, "planning-session-not-found");
      return ok(200, sessionOut(s));
    },
    patchSession(account, id, body) {
      const g = guard(account);
      if (g) return g;
      const s = findSession(account, id);
      if (!s) return problem(404, "planning-session-not-found");
      if (s.state !== "open")
        return problem(409, "planning-session-closed", {
          state: s.state,
          scheduleId: s.scheduleId,
        });
      if (body.inputRevision !== s.inputRevision)
        return problem(409, "planning-revision-stale", {
          currentInputRevision: s.inputRevision,
          currentDraft: draftOut(s),
        });
      if (body.startingPlaceId && !releaseActive())
        return problem(503, "places-unavailable");
      const errors = [];
      if (body.days)
        checkDays(body.days, errors, body.days[0]?.date !== s.days[0].date);
      if (body.startingPlaceId && !index.has(body.startingPlaceId))
        errors.push(fieldError("/startingPlaceId", "e.startingPlace"));
      if ("individualBudgetVnd" in body) {
        if (s.groupId)
          errors.push(fieldError("/individualBudgetVnd", "e.budgetForGroup"));
        else if (!validBudget(body.individualBudgetVnd))
          errors.push(fieldError("/individualBudgetVnd", "e.budget"));
      }
      if (body.participantIds) {
        const group = state.groups[s.groupId];
        if (!group)
          errors.push(fieldError("/participantIds", "e.participants"));
        else if (body.participantIds.length === 0)
          errors.push(fieldError("/participantIds", "e.participantsEmpty"));
        else
          body.participantIds.forEach((pid, i) => {
            const added = !s.participantIds.includes(pid);
            if (
              !group.members.some((m) => m.id === pid) ||
              (added && !eligible(pid))
            )
              errors.push(fieldError(`/participantIds/${i}`, "e.participant"));
          });
      }
      if (errors.length) return invalid(errors);
      if (body.days) s.days = body.days;
      if (body.startingPlaceId) s.startingPlaceId = body.startingPlaceId;
      if ("individualBudgetVnd" in body)
        s.individualBudgetVnd = body.individualBudgetVnd;
      if (body.participantIds) {
        const removed = s.participantIds.filter(
          (p) => !body.participantIds.includes(p),
        );
        s.participantIds = body.participantIds;
        if (removed.length) {
          for (const d of s.itinerary)
            for (const st of d.stops)
              st.selections = st.selections.filter(
                (x) => !removed.includes(x.participantId),
              );
          s.draftRevision += 1;
        }
      }
      s.inputRevision += 1;
      s.updatedAt = state.clock;
      return ok(200, sessionOut(s));
    },
    putDraft(account, id, body) {
      const g = guard(account);
      if (g) return g;
      const s = findSession(account, id);
      if (!s) return problem(404, "planning-session-not-found");
      if (s.state !== "open")
        return problem(409, "planning-session-closed", {
          state: s.state,
          scheduleId: s.scheduleId,
        });
      if (body.draftRevision !== s.draftRevision)
        return problem(409, "planning-revision-stale", {
          currentInputRevision: s.inputRevision,
          currentDraft: draftOut(s),
        });
      const known = new Map(
        s.itinerary.flatMap((d) =>
          d.stops.map((st) => [st.stopId, { st, date: d.date }]),
        ),
      );
      const introducesPlaces = body.itinerary.some((d) =>
        d.stops.some((st) => known.get(st.stopId)?.st.placeId !== st.placeId),
      );
      if (introducesPlaces && !releaseActive())
        return problem(503, "places-unavailable");
      const errors = [];
      const tripDates = new Set(s.days.map((d) => d.date));
      const seenDates = new Set();
      body.itinerary.forEach((d, di) => {
        if (seenDates.has(d.date))
          errors.push(fieldError(`/itinerary/${di}/date`, "e.repeatedDate"));
        seenDates.add(d.date);
        if (d.stops.length > 12)
          errors.push(fieldError(`/itinerary/${di}/stops`, "e.tooManyStops"));
        d.stops.forEach((st, si) => {
          const prior = known.get(st.stopId);
          if (!tripDates.has(d.date) && prior?.date !== d.date)
            errors.push(
              fieldError(`/itinerary/${di}/date`, "e.dateOutsideTrip"),
            );
          if (!(st.endMinute > st.startMinute))
            errors.push(
              fieldError(
                `/itinerary/${di}/stops/${si}/endMinute`,
                "e.endAfterStart",
              ),
            );
          if (prior?.st.placeId !== st.placeId && !placeInRelease(st.placeId))
            errors.push(
              fieldError(
                `/itinerary/${di}/stops/${si}/placeId`,
                "e.placeNotInRelease",
              ),
            );
          (st.selections ?? []).forEach((x) => {
            if (!s.participantIds.includes(x.participantId))
              errors.push(
                fieldError(
                  `/itinerary/${di}/stops/${si}/selections`,
                  "e.notParticipant",
                ),
              );
          });
        });
      });
      if (errors.length) return invalid(errors);
      s.itinerary = body.itinerary
        .filter((d) => d.stops.length)
        .sort((a, b) => a.date.localeCompare(b.date))
        .map((d) => ({
          date: d.date,
          stops: d.stops.map((st) => {
            const prior = known.get(st.stopId)?.st;
            const keep = prior && prior.placeId === st.placeId;
            return {
              stopId: keep ? st.stopId : uuid(),
              placeId: st.placeId,
              startMinute: st.startMinute,
              endMinute: st.endMinute,
              selections: (st.selections ?? []).map((x) => ({
                participantId: x.participantId,
                optionIds: [...x.optionIds],
              })),
            };
          }),
        }));
      s.draftRevision += 1;
      s.updatedAt = state.clock;
      return ok(200, sessionOut(s));
    },
    evaluate(account, id) {
      const g = guard(account);
      if (g) return g;
      const s = findSession(account, id);
      if (!s) return problem(404, "planning-session-not-found");
      if (s.state !== "open")
        return problem(409, "planning-session-closed", {
          state: s.state,
          scheduleId: s.scheduleId,
        });
      if (!releaseActive()) return problem(503, "places-unavailable");
      return ok(200, evaluate(s));
    },
    cancel(account, id) {
      const g = guard(account);
      if (g) return g;
      const s = findSession(account, id);
      if (!s) return problem(404, "planning-session-not-found");
      if (s.state !== "open")
        return problem(409, "planning-session-closed", {
          state: s.state,
          scheduleId: s.scheduleId,
        });
      s.state = "cancelled";
      s.updatedAt = state.clock;
      return ok(200, sessionOut(s));
    },
    save(account, key, body) {
      const g = guard(account);
      if (g) return g;
      if (!key || key.length < 16)
        return problem(400, "invalid-idempotency-key");
      const s = findSession(account, body.sessionId);
      if (!s) return problem(404, "planning-session-not-found");
      const digest = `${body.sessionId}|${body.inputRevision}|${body.draftRevision}|${body.estimateDigest}`;
      const replay = state.saveKeys?.[`${account}|${key}`];
      if (replay) {
        if (replay.digest !== digest)
          return problem(409, "idempotency-key-reused");
        const sch = state.schedules.find(
          (x) => x.scheduleId === replay.scheduleId,
        );
        return ok(200, scheduleOut(sch));
      }
      if (s.state !== "open")
        return problem(409, "planning-session-closed", {
          state: s.state,
          scheduleId: s.scheduleId,
        });
      if (!releaseActive()) return problem(503, "places-unavailable");
      if (
        body.inputRevision !== s.inputRevision ||
        body.draftRevision !== s.draftRevision
      )
        return problem(409, "planning-revision-stale", {
          currentInputRevision: s.inputRevision,
          currentDraft: draftOut(s),
        });
      const ev = evaluate(s);
      if (ev.violations.length)
        return problem(422, "schedule-invalid", {
          violations: ev.violations,
          evaluation: ev,
        });
      if (ev.estimateDigest !== body.estimateDigest)
        return problem(409, "estimate-changed", { evaluation: ev });
      const sch = {
        scheduleId: uuid(),
        sessionId: s.sessionId,
        creator: account,
        mode: s.mode,
        groupId: s.groupId,
        savedAt: state.clock,
        release: state.release,
        days: structuredClone(s.days),
        startingPlaceId: s.startingPlaceId,
        participants: ev.participants.map((p) => ({
          participantId: p.participantId,
          estimateVnd: p.estimateVnd,
        })),
        itinerary: structuredClone(s.itinerary),
        budgetAtAcceptanceVnd: ev.budget.amountVnd,
        // Stored like schedule_revisions.warnings; messages are generated on read.
        warnings: ev.warnings.map((w) => ({
          code: w.code,
          date: w.date,
          civilDate: w.civilDate,
          stopId: w.stopId,
          place: placeNameForStop(s, w.stopId),
        })),
      };
      state.schedules.unshift(sch);
      state.saveKeys = {
        ...(state.saveKeys ?? {}),
        [`${account}|${key}`]: { digest, scheduleId: sch.scheduleId },
      };
      s.state = "saved";
      s.scheduleId = sch.scheduleId;
      return ok(201, scheduleOut(sch));
    },
    listSchedules(account, groupId) {
      const g = guard(account);
      if (g) return g;
      if (groupId && !/^[0-9a-f-]{36}$/.test(groupId))
        return problem(400, "invalid-planning-query");
      const items = state.schedules
        .filter((sch) =>
          sch.groupId
            ? memberOf(sch.groupId, account) &&
              (!groupId || groupId === sch.groupId)
            : sch.creator === account && !groupId,
        )
        .sort((a, b) => b.savedAt.localeCompare(a.savedAt))
        .map(scheduleSummary);
      return ok(200, { items, nextCursor: null });
    },
    getSchedule(account, id) {
      const g = guard(account);
      if (g) return g;
      const sch = state.schedules.find((x) => x.scheduleId === id);
      const readable =
        sch &&
        (sch.groupId
          ? memberOf(sch.groupId, account)
          : sch.creator === account);
      if (!readable) return problem(404, "schedule-not-found");
      return ok(200, scheduleOut(sch));
    },
    // FEAT-003 stand-in for the group page entry point.
    myGroups(account) {
      const g = guard(account);
      if (g) return g;
      const items = Object.entries(state.groups)
        .filter(([gid]) => memberOf(gid, account))
        .map(([groupId, gr]) => ({
          groupId,
          name: gr.name,
          budgetVnd: gr.budgetVnd,
          isOrganizer: gr.organizer === account,
          memberCount: gr.members.length,
        }));
      return ok(200, { items });
    },
  };
  const placeNameForStop = (s, stopId) => {
    const st = s.itinerary
      .flatMap((d) => d.stops)
      .find((x) => x.stopId === stopId);
    if (!st) return "";
    const p = byId.get(st.placeId);
    return locale === "en" ? (p.nameEn ?? p.nameVi) : p.nameVi;
  };

  return {
    get state() {
      return state;
    },
    reset,
    setLocale(value) {
      locale = value;
    },
    placeIds: planningPlaceIds,
    placeFacts,
    optionsOf: (placeId) =>
      optionsOf(placeId).map((o) => ({
        ...o,
        visitChargeRelation: optionRelations[o.id],
      })),
    place: (id) => byId.get(id),
    // Simulates another tab storing an edit: the stored draft revision moves on.
    editFromOtherTab(account) {
      const s = state.sessions.find(
        (x) => x.creator === account && x.state === "open",
      );
      if (!s) return false;
      const first = s.itinerary[0]?.stops[0];
      if (first) {
        first.startMinute += 5;
        first.endMinute += 5;
      }
      s.draftRevision += 1;
      s.updatedAt = state.clock;
      return true;
    },
    async call(name, ...args) {
      await delay();
      const result = ops[name](...args);
      save();
      return result;
    },
    persist: save,
  };
}
