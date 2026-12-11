import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import {
  momentsApi,
  paragraphDocument,
  publishDocumentOverHttp,
  type MomentPost,
} from "../support/moments.js";
import {
  apiAccessToken,
  MemberSessions,
  seedAccount,
} from "../support/travelGroups.js";

const PROBE_HOST = "probe.example.test";

const feedCard = (page: Page, marker: string) =>
  page
    .getByRole("list", { name: "Khoảnh khắc" })
    .getByRole("article")
    .filter({ hasText: marker });

/** Content that must never render as an active element. */
const inertSelector =
  "script, img, iframe, object, embed, u, code, pre, [onerror], [onclick], a[href^='javascript:'], a[href^='data:']";

const text = (value: string, marks?: unknown[]) => ({
  type: "text",
  text: value,
  ...(marks ? { marks } : {}),
});
const paragraph = (...content: unknown[]) => ({ type: "paragraph", content });
const doc = (...content: unknown[]) => ({ type: "doc", content });
const link = (href: string, extra: Record<string, unknown> = {}) => ({
  type: "link",
  attrs: {
    href,
    target: "_blank",
    rel: "noopener noreferrer nofollow ugc",
    class: null,
    ...extra,
  },
});
const bulletList = (inner: unknown) => ({
  type: "bulletList",
  content: [
    {
      type: "listItem",
      content: [paragraph(text("mục")), ...(inner ? [inner] : [])],
    },
  ],
});

test.describe("Moment content safety in the real UI (FEAT-012-T06.7-AC-03)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("the API refuses unsupported content and unsafe links and keeps them out of the feed", async () => {
    const run = randomUUID().slice(0, 8);
    const author = await seedAccount(`Lan Author ${run}`);
    const token = await apiAccessToken(author);
    const marker = `Không được đăng ${run}`;
    const refused: Record<string, Record<string, unknown>> = {
      "a javascript link": doc(
        paragraph(text(marker, [link("javascript:alert(1)")])),
      ),
      "a data link": doc(
        paragraph(
          text(marker, [link("data:text/html,<script>alert(1)</script>")]),
        ),
      ),
      "a relative link": doc(paragraph(text(marker, [link("/trang-khac")]))),
      "a link with a class": doc(
        paragraph(
          text(marker, [link("https://example.test/", { class: "danger" })]),
        ),
      ),
      "an event attribute on a paragraph": doc({
        type: "paragraph",
        attrs: { onclick: "alert(1)" },
        content: [text(marker)],
      }),
      "a heading of level 1": doc({
        type: "heading",
        attrs: { level: 1 },
        content: [text(marker)],
      }),
      "an underline": doc(paragraph(text(marker, [{ type: "underline" }]))),
      code: doc(paragraph(text(marker, [{ type: "code" }]))),
      "a code block": doc({ type: "codeBlock", content: [text(marker)] }),
      "an image": doc({
        type: "image",
        attrs: { src: `https://${PROBE_HOST}/x.png` },
      }),
      "lists nested four levels deep": doc(
        bulletList(bulletList(bulletList(bulletList(null)))),
      ),
    };
    for (const [name, document] of Object.entries(refused)) {
      const res = await momentsApi<{ type: string }>(
        token,
        "POST",
        "/moments",
        {
          body: { content: document },
          idempotencyKey: randomUUID(),
        },
      );
      expect(res.status, name).toBe(422);
      expect(res.headers.get("Content-Type"), name).toContain(
        "application/problem+json",
      );
      expect(res.body.type, name).toBe("urn:tripmind:problem:invalid-input");
    }

    // Nothing was stored, and nothing of it reaches the feed.
    const feed = await momentsApi<{ items: MomentPost[] }>(
      null,
      "GET",
      "/posts",
    );
    expect(JSON.stringify(feed.body)).not.toContain(marker);
    // Safe content of the same shapes is accepted.
    const accepted = await publishDocumentOverHttp(
      token,
      doc(
        paragraph(
          text("Xem "),
          text("bản đồ", [link("https://example.test/ban-do")]),
        ),
        bulletList(bulletList(bulletList(null))),
      ),
    );
    expect(accepted.revision).toBe(1);
  });

  test("pasted HTML keeps only the approved subset, and what is kept survives a reload", async () => {
    const run = randomUUID().slice(0, 8);
    const author = await seedAccount(`Mai Author ${run}`);
    const { page } = await sessions.open(author);
    const marker = `Dán nội dung ${run}`;
    const probes: string[] = [];
    page.on("request", (request) => {
      if (request.url().includes(PROBE_HOST)) probes.push(request.url());
    });
    const dialogs: string[] = [];
    page.on("dialog", (dialog) => {
      dialogs.push(dialog.message());
      void dialog.dismiss();
    });

    await page.goto("/moments");
    await page.getByRole("button", { name: "Chia sẻ khoảnh khắc…" }).click();
    const editor = page.getByRole("textbox", { name: "Nội dung khoảnh khắc" });
    await expect(editor).toBeFocused();
    const html = [
      `<h2>${marker}</h2>`,
      `<p>Đoạn <b>đậm</b> và <u>gạch chân</u> và <code>mã</code>.</p>`,
      `<script>window.__xss = 1</script>`,
      `<img src="https://${PROBE_HOST}/x.png" onerror="window.__xss = 2">`,
      `<p><a href="javascript:alert(3)">liên kết xấu</a> và <a href="https://example.test/tot">liên kết tốt</a></p>`,
      `<ul><li>mục một</li><li>mục hai</li></ul>`,
    ].join("");
    await editor.evaluate((element, markup) => {
      const data = new DataTransfer();
      data.setData("text/html", markup);
      data.setData("text/plain", "Dán nội dung");
      element.dispatchEvent(
        new ClipboardEvent("paste", {
          clipboardData: data,
          bubbles: true,
          cancelable: true,
        }),
      );
    }, html);
    await expect(editor.getByText(marker)).toBeVisible();

    const request = page.waitForRequest(
      (req) =>
        req.method() === "POST" && new URL(req.url()).pathname === "/moments",
    );
    const response = page.waitForResponse(
      (res) =>
        res.request().method() === "POST" &&
        new URL(res.url()).pathname === "/moments",
    );
    await page.getByRole("button", { name: "Đăng", exact: true }).click();
    const sent = JSON.stringify((await request).postDataJSON());
    expect((await response).status()).toBe(201);
    // Nothing outside the approved subset is sent.
    for (const forbidden of [
      "javascript",
      "script",
      "image",
      "underline",
      '"code"',
      "onerror",
      PROBE_HOST,
    ]) {
      expect(sent, forbidden).not.toContain(forbidden);
    }

    await page.reload();
    const card = feedCard(page, marker);
    await expect(card).toBeVisible();
    await expect(card.locator(inertSelector)).toHaveCount(0);
    await expect(
      card.getByRole("heading", { level: 3, name: marker }),
    ).toBeVisible();
    await expect(card.locator("strong")).toHaveText("đậm");
    await expect(card.getByRole("listitem")).toHaveText(["mục một", "mục hai"]);
    const good = card.getByRole("link", { name: "liên kết tốt" });
    await expect(good).toHaveAttribute("href", "https://example.test/tot");
    await expect(good).toHaveAttribute(
      "rel",
      /noopener noreferrer nofollow ugc/,
    );
    // The unsafe link's words stay as text, with no link.
    await expect(card).toContainText("liên kết xấu");
    await expect(card.getByRole("link", { name: "liên kết xấu" })).toHaveCount(
      0,
    );
    expect(
      await page.evaluate(() => (window as { __xss?: unknown }).__xss),
    ).toBeUndefined();
    expect(probes).toEqual([]);
    expect(dialogs).toEqual([]);
  });

  test("the link dialog refuses an unsafe address", async () => {
    const run = randomUUID().slice(0, 8);
    const author = await seedAccount(`Mai Author ${run}`);
    const { page } = await sessions.open(author);
    const marker = `Liên kết ${run}`;
    await page.goto("/moments");
    await page.getByRole("button", { name: "Chia sẻ khoảnh khắc…" }).click();
    const editor = page.getByRole("textbox", { name: "Nội dung khoảnh khắc" });
    await expect(editor).toBeFocused();
    await page.keyboard.type(marker);
    for (let step = 0; step < marker.length; step += 1) {
      await page.keyboard.press("Shift+ArrowLeft");
    }
    await page
      .getByRole("toolbar", { name: "Định dạng" })
      .getByRole("button", { name: "Liên kết" })
      .click();
    await page
      .getByRole("textbox", { name: "Địa chỉ liên kết" })
      .fill("javascript:alert(1)");
    await page.getByRole("button", { name: "Áp dụng" }).click();
    await expect(
      page.getByRole("alert").filter({ hasText: /\S/ }).first(),
    ).toBeVisible();
    await expect(editor.locator("a")).toHaveCount(0);

    const response = page.waitForResponse(
      (res) =>
        res.request().method() === "POST" &&
        new URL(res.url()).pathname === "/moments",
    );
    await page.getByRole("button", { name: "Đăng", exact: true }).click();
    const published = await response;
    expect(published.status()).toBe(201);
    expect(JSON.stringify(published.request().postDataJSON())).not.toContain(
      "link",
    );
    await page.reload();
    const card = feedCard(page, marker);
    await expect(card).toBeVisible();
    // The only link on the card is its comment link, not one in the content.
    await expect(card.locator("a[target='_blank']")).toHaveCount(0);
  });

  test("markup in a moment or a comment is shown as text and runs nothing", async () => {
    const run = randomUUID().slice(0, 8);
    const author = await seedAccount(`Lan Author ${run}`);
    const reader = await seedAccount(`Hoa Reader ${run}`);
    const attack = `<img src="https://${PROBE_HOST}/x.png" onerror="window.__xss=1"><script>window.__xss=2</script><b>đậm?</b>`;
    const post = await publishDocumentOverHttp(
      await apiAccessToken(author),
      paragraphDocument(`Khoảnh khắc ${run} ${attack}`),
    );
    const { page } = await sessions.open(reader);
    const probes: string[] = [];
    page.on("request", (request) => {
      if (request.url().includes(PROBE_HOST)) probes.push(request.url());
    });
    const dialogs: string[] = [];
    page.on("dialog", (dialog) => {
      dialogs.push(dialog.message());
      void dialog.dismiss();
    });

    const expectInert = async () => {
      const region = page.getByRole("region", { name: "Bình luận" });
      await expect(region.getByText(attack, { exact: false })).toBeVisible();
      await expect(region.locator(inertSelector)).toHaveCount(0);
      await expect(region.locator("b")).toHaveCount(0);
      expect(
        await page.evaluate(() => (window as { __xss?: unknown }).__xss),
      ).toBeUndefined();
    };

    await page.goto(`/moments/${post.postId}`);
    await expect(
      page.getByText(attack, { exact: false }).first(),
    ).toBeVisible();
    // The selector does find an active element when one is there.
    const region = page.getByRole("region", { name: "Bình luận" });
    await region.evaluate((element) => {
      const control = document.createElement("img");
      control.id = "inert-control";
      element.append(control);
    });
    await expect(region.locator(inertSelector)).toHaveCount(1);
    await page.evaluate(() =>
      document.getElementById("inert-control")?.remove(),
    );
    await page.getByRole("textbox", { name: "Viết bình luận" }).fill(attack);
    await page.getByRole("button", { name: "Gửi", exact: true }).click();
    await expect(page.getByText("Đã gửi bình luận.")).toBeAttached();
    await expectInert();
    await page.reload();
    await expectInert();
    await page.goto("/moments");
    await expect(feedCard(page, run).first()).toBeVisible();
    await expect(feedCard(page, run).locator(inertSelector)).toHaveCount(0);

    const stored = await momentsApi<{ items: Array<{ text: string }> }>(
      null,
      "GET",
      `/posts/${post.postId}/comments`,
    );
    expect(stored.body.items.map((item) => item.text)).toEqual([attack]);
    expect(probes).toEqual([]);
    expect(dialogs).toEqual([]);
  });
});
