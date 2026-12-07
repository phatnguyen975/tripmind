// Simulated Place Activity API. Responses follow the shapes and status codes in
// docs/contracts/paths/places/ (saved-places, saved-place, check-ins,
// my-rating, my-activity, visited-places). Nothing here calls a backend.
import { places as releasePlaces } from "../../../FEAT-002/ui-prototype/data/hcm-r1.js";
import { seed } from "./fixtures.js";

const byId = new Map(releasePlaces.map((p) => [p.id, p]));
const HOUR = 3600_000;
// Ho Chi Minh City has no daylight saving time: local time is UTC+7.
export const localDate = (iso) =>
  new Date(Date.parse(iso) + 7 * HOUR).toISOString().slice(0, 10);

export function createService() {
  let state;
  const reset = () => {
    state = structuredClone(seed);
  };
  reset();

  const delay = () => new Promise((r) => setTimeout(r, state.latency));
  const now = () => state.clock;
  const inActiveRelease = (id) =>
    state.release !== "none" &&
    byId.has(id) &&
    !(state.release === "hcm-r2" && id === "p019");
  const problem = (status, type) => ({
    status,
    body: { type: `urn:tripmind:problem:${type}`, status },
  });
  const ledger = (account) => state.activity[account];

  const facts = (id) => {
    const p = byId.get(id);
    return {
      id,
      nameVi: p.nameVi,
      nameEn: p.nameEn,
      type: p.type,
      typeVi: p.typeVi,
      district: p.district,
      location: { latitude: p.lat, longitude: p.lon, precision: p.precision },
      available: inActiveRelease(id),
    };
  };
  const visitsAt = (account, id) =>
    ledger(account)
      .checkIns.filter((c) => c.placeId === id)
      .sort((a, b) => b.at.localeCompare(a.at));

  // Shared guards in contract order: session, eligibility, server error.
  function guard(account) {
    if (state.mode === "error") return problem(500, "internal-error");
    if (!account || state.mode === "expired")
      return problem(401, "invalid-access-token");
    if (state.accounts[account].role !== "member")
      return problem(403, "access-denied");
    return null;
  }
  function writeGuard(account, id) {
    const g = guard(account);
    if (g) return g;
    if (state.release === "none") return problem(503, "places-unavailable");
    if (!inActiveRelease(id)) return problem(404, "place-not-found");
    return null;
  }
  const page = (items, cursor, limit = 20) => {
    const start = cursor ? Number(cursor) : 0;
    const slice = items.slice(start, start + limit);
    return {
      items: slice,
      nextCursor: start + limit < items.length ? String(start + limit) : null,
    };
  };

  const ops = {
    listMySavedPlaces(account, cursor) {
      const g = guard(account);
      if (g) return g;
      const items = Object.entries(ledger(account).saved)
        .map(([id, savedAt]) => ({ ...facts(id), savedAt }))
        .sort(
          (a, b) =>
            b.savedAt.localeCompare(a.savedAt) || a.id.localeCompare(b.id),
        );
      return { status: 200, body: page(items, cursor) };
    },
    saveMyPlace(account, id) {
      const g = writeGuard(account, id);
      if (g) return g;
      const saved = ledger(account).saved;
      const created = !saved[id];
      if (created) saved[id] = now();
      return {
        status: created ? 201 : 200,
        body: { ...facts(id), savedAt: saved[id] },
      };
    },
    removeMySavedPlace(account, id) {
      const g = guard(account);
      if (g) return g;
      delete ledger(account).saved[id];
      return { status: 204 };
    },
    checkInAtPlace(account, id) {
      const g = writeGuard(account, id);
      if (g) return g;
      const today = localDate(now());
      const existing = visitsAt(account, id).find(
        (c) => localDate(c.at) === today,
      );
      if (!existing) ledger(account).checkIns.push({ placeId: id, at: now() });
      const visit = existing ?? { at: now() };
      return {
        status: existing ? 200 : 201,
        body: {
          checkIn: { checkedInAt: visit.at, localDate: today },
          newVisit: !existing,
          visitCount: visitsAt(account, id).length,
        },
      };
    },
    rateMyPlace(account, id, stars) {
      const g = writeGuard(account, id);
      if (g) return g;
      if (!Number.isInteger(stars) || stars < 1 || stars > 5)
        return problem(422, "invalid-input");
      if (!visitsAt(account, id).length)
        return problem(409, "check-in-required");
      ledger(account).ratings[id] = { stars, ratedAt: now() };
      return { status: 200, body: ledger(account).ratings[id] };
    },
    getMyPlaceActivity(account, id) {
      const g = guard(account);
      if (g) return g;
      if (!byId.has(id)) return problem(404, "place-not-found");
      const visits = visitsAt(account, id);
      const available = inActiveRelease(id);
      return {
        status: 200,
        body: {
          placeId: id,
          available,
          savedAt: ledger(account).saved[id] ?? null,
          visitCount: visits.length,
          lastCheckedInAt: visits[0]?.at ?? null,
          checkedInToday: visits.some(
            (c) => localDate(c.at) === localDate(now()),
          ),
          myRating: ledger(account).ratings[id] ?? null,
          canRate: available && visits.length > 0,
        },
      };
    },
    listMyVisitedPlaces(account, cursor) {
      const g = guard(account);
      if (g) return g;
      const grouped = new Map();
      for (const c of ledger(account).checkIns) {
        const entry = grouped.get(c.placeId) ?? { count: 0, last: "" };
        entry.count += 1;
        if (c.at > entry.last) entry.last = c.at;
        grouped.set(c.placeId, entry);
      }
      const items = [...grouped]
        .map(([id, v]) => {
          const { type, typeVi, district, ...rest } = facts(id);
          return {
            ...rest,
            district,
            visitCount: v.count,
            lastCheckedInAt: v.last,
            myRating: ledger(account).ratings[id] ?? null,
          };
        })
        .sort(
          (a, b) =>
            b.lastCheckedInAt.localeCompare(a.lastCheckedInAt) ||
            a.id.localeCompare(b.id),
        );
      return { status: 200, body: page(items, cursor) };
    },
    // Public FEAT-002 details stand-in: unchanged by any session (spec BR-008).
    getPlace(id) {
      if (state.mode === "error") return problem(500, "internal-error");
      if (state.release === "none") return problem(503, "places-unavailable");
      if (!inActiveRelease(id)) return problem(404, "place-not-found");
      return { status: 200, body: byId.get(id) };
    },
  };

  return {
    reset,
    get state() {
      return state;
    },
    place: (id) => byId.get(id),
    async call(name, ...args) {
      await delay();
      return structuredClone(ops[name](...args));
    },
  };
}
