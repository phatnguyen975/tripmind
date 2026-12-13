// Synthetic SVG data URIs so the prototype runs 100% offline with zero broken images.
function svgPhoto(title, bgA, bgB, accent) {
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 800 500" width="800" height="500">
    <defs>
      <linearGradient id="g" x1="0" y1="0" x2="1" y2="1">
        <stop offset="0%" stop-color="${bgA}"/>
        <stop offset="100%" stop-color="${bgB}"/>
      </linearGradient>
    </defs>
    <rect width="800" height="500" fill="url(#g)"/>
    <circle cx="640" cy="120" r="72" fill="${accent}" opacity="0.28"/>
    <path d="M0 390 Q240 310 460 370 T800 340 L800 500 L0 500 Z" fill="${accent}" opacity="0.22"/>
    <text x="48" y="438" fill="#ffffff" font-family="system-ui, sans-serif" font-size="34" font-weight="700">${title}</text>
  </svg>`;
  return `data:image/svg+xml;utf8,${encodeURIComponent(svg)}`;
}

export const SAMPLE_IMAGES = {
  banhMi: {
    imageId: "2c8f4a10-9e3b-4d7c-8a12-5f6e7d8c9b01",
    url: svgPhoto("Saigon Bites - Banh Mi", "#075c53", "#1e3a5f", "#ffb26b"),
    alt: "Crispy Vietnamese banh mi platter at Saigon Bites",
  },
  icedCoffee: {
    imageId: "3d9a5b21-0f4c-4e8d-9b23-6a7f8e9d0c12",
    url: svgPhoto("Ca Phe Sua Da", "#5c3407", "#9f3b19", "#f5d58a"),
    alt: "Iced milk coffee served at Saigon Bites",
  },
  patio: {
    imageId: "4e0b6c32-1a5d-4f9e-ac34-7b8a9f0e1d23",
    url: svgPhoto("District 1 Patio", "#1b4332", "#075c53", "#a5e5ad"),
    alt: "Sunny outdoor patio seating in District 1",
  },
  phoBowl: {
    imageId: "5f1c7d43-2b6e-40af-bd45-8c9b0a1f2e34",
    url: svgPhoto("Pho Corner Special", "#7c2d12", "#9f3b19", "#fed7aa"),
    alt: "Steaming bowl of beef pho at Pho Corner",
  },
};

export function createInitialAccounts() {
  return {
    "saigon-bites": {
      accountId: "7f3c8e91-4b2a-4d1c-9e52-8a6b3d4c5e10",
      displayName: "Saigon Bites",
      email: "hello@saigonbites.example",
      role: "business",
      status: "active",
      avatarUrl: null,
    },
    "pho-corner": {
      accountId: "8a4d9f02-5c3b-4e2d-af63-9b7c4e5d6f21",
      displayName: "Pho Corner",
      email: "contact@phocorner.example",
      role: "business",
      status: "active",
      avatarUrl: null,
    },
    an: {
      accountId: "1c2d3e4f-5a6b-4c7d-8e9f-0a1b2c3d4e5f",
      displayName: "Admin An",
      email: "an@tripmind.example",
      role: "admin",
      status: "active",
      avatarUrl: null,
    },
    binh: {
      accountId: "2d3e4f5a-6b7c-4d8e-9f0a-1b2c3d4e5f60",
      displayName: "Admin Binh",
      email: "binh@tripmind.example",
      role: "admin",
      status: "active",
      avatarUrl: null,
    },
    lan: {
      accountId: "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24",
      displayName: "Lan",
      email: "lan@example.com",
      role: "member",
      status: "active",
      avatarUrl: null,
    },
    minh: {
      accountId: "6c8e0a2b-4d6f-4b8c-ae20-3f5b7d9e1b35",
      displayName: "Minh",
      email: "minh@example.com",
      role: "member",
      status: "active",
      avatarUrl: null,
    },
  };
}

export function docFromText(text) {
  return {
    type: "doc",
    content: [
      {
        type: "paragraph",
        content: [{ type: "text", text }],
      },
    ],
  };
}

export function createInitialPosts() {
  return [
    {
      postId: "3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c",
      kind: "promotion",
      authorKey: "saigon-bites",
      state: "published",
      currentRevision: 2,
      createdAt: "2026-12-12T02:00:00Z",
      submittedAt: "2026-12-12T04:00:00Z",
      publishedAt: "2026-12-13T03:00:00Z",
      createKey: "promo-seed-00000001",
      revisions: [
        {
          revision: 1,
          content: docFromText(
            "Ưu đãi cuối tuần giảm 15% cho nhóm từ 4 khách tại Saigon Bites, Quận 1.",
          ),
          images: [SAMPLE_IMAGES.banhMi],
          submittedAt: "2026-12-12T02:00:00Z",
        },
        {
          revision: 2,
          content: docFromText(
            "Ưu đãi cuối tuần giảm 20% combo Bánh Mì & Cà Phê Sữa Đá tại Saigon Bites (Quận 1, 07:00–21:00).",
          ),
          images: [
            SAMPLE_IMAGES.banhMi,
            SAMPLE_IMAGES.icedCoffee,
            SAMPLE_IMAGES.patio,
          ],
          submittedAt: "2026-12-12T04:00:00Z",
        },
      ],
      moderationHistory: [
        {
          id: "8b1d2e3f-4a5b-4c6d-8e9f-0a1b2c3d4e5f",
          revision: 1,
          decision: "reject",
          recordedAt: "2026-12-12T03:00:00Z",
          reason: "Vui lòng bổ sung khung giờ áp dụng cụ thể trong bài viết.",
          actedByKey: "an",
        },
        {
          id: "9c2e3f4a-5b6c-4d7e-9f0a-1b2c3d4e5f6a",
          revision: 2,
          decision: "approve",
          recordedAt: "2026-12-13T03:00:00Z",
          reason: "Đã kiểm tra đầy đủ thông tin giờ mở cửa và ưu đãi.",
          actedByKey: "binh",
        },
      ],
      likes: ["lan", "minh"],
      comments: [
        {
          id: "c1111111-1111-4111-8111-111111111111",
          authorKey: "lan",
          text: "Cuối tuần này nhóm mình ghé thử combo này!",
          createdAt: "2026-12-13T03:20:00Z",
        },
      ],
    },
    {
      postId: "4b0f9d23-5c6e-407b-ad8f-2e3f4a5b6c7d",
      kind: "promotion",
      authorKey: "saigon-bites",
      state: "pending_review",
      currentRevision: 1,
      createdAt: "2026-12-13T01:00:00Z",
      submittedAt: "2026-12-13T01:00:00Z",
      publishedAt: null,
      createKey: "promo-seed-00000002",
      revisions: [
        {
          revision: 1,
          content: docFromText(
            "Happy Hour 14:00–17:00 mỗi thứ Năm: Mua 1 tặng 1 trà đào cam sả cho khách đặt bàn trước.",
          ),
          images: [SAMPLE_IMAGES.patio],
          submittedAt: "2026-12-13T01:00:00Z",
        },
      ],
      moderationHistory: [],
      likes: [],
      comments: [],
    },
    {
      postId: "5c10ae34-6d7f-418c-be90-3f4a5b6c7d8e",
      kind: "promotion",
      authorKey: "pho-corner",
      state: "pending_review",
      currentRevision: 1,
      createdAt: "2026-12-13T02:00:00Z",
      submittedAt: "2026-12-13T02:00:00Z",
      publishedAt: null,
      createKey: "promo-seed-00000003",
      revisions: [
        {
          revision: 1,
          content: docFromText(
            "Pho Corner Quận 3: Tặng quẩy nóng miễn phí khi gọi tô Phở Bò Đặc Biệt buổi sáng (06:00–10:00).",
          ),
          images: [SAMPLE_IMAGES.phoBowl],
          submittedAt: "2026-12-13T02:00:00Z",
        },
      ],
      moderationHistory: [],
      likes: [],
      comments: [],
    },
    {
      postId: "6d21bf45-7e80-429d-cf01-4a5b6c7d8e9f",
      kind: "promotion",
      authorKey: "saigon-bites",
      state: "rejected",
      currentRevision: 1,
      createdAt: "2026-12-11T05:00:00Z",
      submittedAt: "2026-12-11T05:00:00Z",
      publishedAt: null,
      createKey: "promo-seed-00000004",
      revisions: [
        {
          revision: 1,
          content: docFromText("Giảm giá đặc biệt cho sinh viên trong tháng 12."),
          images: [],
          submittedAt: "2026-12-11T05:00:00Z",
        },
      ],
      moderationHistory: [
        {
          id: "ad3f4a5b-6c7d-4e8f-9a0b-1c2d3e4f5a6b",
          revision: 1,
          decision: "reject",
          recordedAt: "2026-12-11T06:30:00Z",
          reason: "Chưa nêu rõ mức giảm giá và điều kiện áp dụng tại cửa hàng.",
          actedByKey: "an",
        },
      ],
      likes: [],
      comments: [],
    },
    {
      postId: "7e32c056-8f91-43ae-d012-5b6c7d8e9f0a",
      kind: "moment",
      authorKey: "lan",
      state: "published",
      currentRevision: 1,
      createdAt: "2026-12-13T01:30:00Z",
      submittedAt: "2026-12-13T01:30:00Z",
      publishedAt: "2026-12-13T01:30:00Z",
      createKey: "moment-seed-00000001",
      revisions: [
        {
          revision: 1,
          content: docFromText(
            "Buổi sáng đi dạo quanh Bến Thành, cà phê sữa đá vỉa hè rất chill!",
          ),
          images: [],
          submittedAt: "2026-12-13T01:30:00Z",
        },
      ],
      moderationHistory: [],
      likes: ["minh"],
      comments: [],
    },
  ];
}
