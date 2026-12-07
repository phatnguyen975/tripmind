// Synthetic scenario state. Accounts and activity are fictional; place IDs are
// real hcm-r1 places. Times are UTC; Ho Chi Minh City is UTC+7, so the
// prototype clock starts at 10:00 local time on 2026-12-08.
export const seed = {
  clock: "2026-12-08T03:00:00Z",
  release: "hcm-r1", // "hcm-r1", "hcm-r2" (retires p019) or "none"
  mode: "normal", // "normal", "error" (500) or "expired" (401)
  latency: 350,
  accounts: {
    lan: { name: "Lan", role: "member" },
    minh: { name: "Minh", role: "member" },
    biz: { name: "Cà phê Mẫu", role: "business" },
  },
  activity: {
    lan: {
      saved: {
        p109: "2026-12-05T02:00:00Z",
        p019: "2026-12-03T04:00:00Z",
        p079: "2026-12-01T01:00:00Z",
      },
      checkIns: [
        { placeId: "p002", at: "2026-12-06T02:30:00Z" },
        { placeId: "p019", at: "2026-12-02T09:00:00Z" },
        { placeId: "p054", at: "2026-11-30T12:00:00Z" },
        { placeId: "p002", at: "2026-11-20T03:00:00Z" },
      ],
      ratings: {
        p002: { stars: 4, ratedAt: "2026-12-06T05:00:00Z" },
        p019: { stars: 3, ratedAt: "2026-12-02T10:00:00Z" },
      },
    },
    minh: { saved: {}, checkIns: [], ratings: {} },
    biz: { saved: {}, checkIns: [], ratings: {} },
  },
};

// Places shown on the reduced Discover stand-in.
export const discoverIds = [
  "p002",
  "p079",
  "p019",
  "p054",
  "p109",
  "p001",
  "p098",
];
