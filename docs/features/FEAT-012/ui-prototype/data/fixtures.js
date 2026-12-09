// Synthetic accounts and posts for the FEAT-012 prototype. No real people.
export const accounts = {
  lan: { name: "Lan", role: "member", status: "active" },
  minh: { name: "Minh", role: "member", status: "active" },
  biz: { name: "Saigon Bites", role: "business", status: "active" },
  an: { name: "An", role: "admin", status: "active" },
};

const doc = (...blocks) => ({ type: "doc", content: blocks });
const p = (...inline) => ({ type: "paragraph", content: inline });
const txt = (text, marks) => ({
  type: "text",
  text,
  ...(marks ? { marks } : {}),
});

// Times are UTC; Ho Chi Minh City is UTC+7.
export function seedPosts() {
  const posts = [
    {
      id: "m-lan-1",
      author: "lan",
      revisions: [
        {
          content: doc(
            {
              type: "heading",
              attrs: { level: 2 },
              content: [txt("Sáng sớm ở Quận 1")],
            },
            p(
              txt("Bánh mì lúc bình minh, "),
              txt("ngon nhất khu này", [{ type: "bold" }]),
              txt("."),
            ),
            {
              type: "bulletList",
              content: [
                { type: "listItem", content: [p(txt("Bánh mì chả cá"))] },
                {
                  type: "listItem",
                  content: [
                    p(
                      txt("Bản đồ quầy", [
                        {
                          type: "link",
                          attrs: { href: "https://example.com/food" },
                        },
                      ]),
                    ),
                  ],
                },
              ],
            },
          ),
          at: "2026-12-09T02:00:00Z",
        },
      ],
      publishedAt: "2026-12-09T02:00:00Z",
      state: "published",
      likes: ["minh", "biz", "an"],
    },
    {
      id: "m-minh-1",
      author: "minh",
      revisions: [
        {
          content: doc(p(txt("Cà phê sữa đá ở chợ Bến Thành, trời mưa nhẹ."))),
          at: "2026-12-09T01:10:00Z",
        },
      ],
      publishedAt: "2026-12-09T01:10:00Z",
      state: "published",
      likes: ["lan"],
    },
  ];
  // Older filler moments so the feed has more than one page.
  for (let i = 1; i <= 12; i++) {
    const hour = String(23 - i).padStart(2, "0");
    posts.push({
      id: `m-old-${i}`,
      author: i % 2 ? "minh" : "lan",
      revisions: [
        {
          content: doc(p(txt(`Khoảnh khắc cũ số ${i}: một góc phố Sài Gòn.`))),
          at: `2026-12-08T${hour}:00:00Z`,
        },
      ],
      publishedAt: `2026-12-08T${hour}:00:00Z`,
      state: "published",
      likes: i % 3 ? [] : ["lan"],
    });
  }
  const comments = [
    {
      id: "c1",
      post: "m-lan-1",
      author: "biz",
      body: "Looks great",
      at: "2026-12-09T03:00:00Z",
      key: "seed-key-000000001",
    },
    {
      id: "c2",
      post: "m-lan-1",
      author: "minh",
      body: "Quầy nào vậy?",
      at: "2026-12-09T03:30:00Z",
      key: "seed-key-000000002",
    },
  ];
  return { posts, comments };
}
