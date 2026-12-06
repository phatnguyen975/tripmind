// Synthetic accounts and groups for the FEAT-003 prototype. No real people.
export const START = "2026-12-06T02:00:00Z";

export const ACCOUNTS = [
  {
    id: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
    name: "Linh",
    role: "member",
    status: "active",
  },
  {
    id: "a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13",
    name: "Minh",
    role: "member",
    status: "active",
  },
  {
    id: "c7e9a1b3-5d7f-4a2c-9e4b-6f8a0c2e4d57",
    name: "An",
    role: "member",
    status: "active",
  },
  {
    id: "e1f3a5c7-9b2d-4e6f-8a1c-3e5a7c9e1b24",
    name: "Bảo",
    role: "member",
    status: "active",
  },
  {
    id: "b8d0f2a4-6c8e-4a1b-9d3f-5b7d9f1a3c68",
    name: "Sen Travel",
    role: "business",
    status: "active",
  },
];

export const ACTORS = ["Linh", "Minh", "An", "Bảo", "Sen Travel"];

const day = 86_400_000;

// Each group lists its members in join order. The first member is the organizer.
export function initialGroups() {
  const t = Date.parse(START);
  return [
    {
      id: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
      name: "Cuối tuần Sài Gòn",
      budget: 4_000_000,
      createdAt: t - 9 * day,
      members: [
        { name: "Linh", joinedAt: t - 9 * day, cap: null },
        { name: "Minh", joinedAt: t - 8 * day, cap: 800_000 },
        { name: "An", joinedAt: t - 7 * day, cap: 600_000 },
      ],
      invitation: {
        token: "demo-live-invitation-token-0000000000000000",
        issuedAt: t - day,
        days: 7,
      },
    },
    {
      id: "5e7a9c1b-3d5f-4b7a-8c9e-1f3a5c7e9b20",
      name: "Đà Lạt nghỉ dưỡng",
      budget: null,
      createdAt: t - 5 * day,
      members: [{ name: "Minh", joinedAt: t - 5 * day, cap: null }],
      invitation: null,
    },
    {
      id: "9d1f3b5d-7a9c-4e2b-8f4a-6c8e0a2c4e93",
      name: "Ăn đêm Quận 4",
      budget: 1_500_000,
      createdAt: t - 3 * day,
      members: [
        { name: "An", joinedAt: t - 3 * day, cap: null },
        { name: "Minh", joinedAt: t - 2 * day, cap: null },
        { name: "Linh", joinedAt: t - 2 * day + 3_600_000, cap: null },
      ],
      invitation: null,
    },
  ];
}

// Tokens used by the prototype panel.
export const REVOKED_TOKEN = "demo-revoked-invitation-token-000000000000";
export const UNKNOWN_TOKEN = "demo-unknown-invitation-token-000000000000";
