import { render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { RichTextDocument } from "../api/publishingSchemas";
import { linkRel } from "../model/richTextSubset";
import { RichText } from "./RichText";

// The renderer must not load the editor: importing any Tiptap module from
// its module graph fails this file. Mock factories are hoisted, so each one
// throws on its own.
vi.mock("@tiptap/react", () => {
  throw new Error("The renderer loaded @tiptap/react.");
});
vi.mock("@tiptap/core", () => {
  throw new Error("The renderer loaded @tiptap/core.");
});
vi.mock("@tiptap/starter-kit", () => {
  throw new Error("The renderer loaded @tiptap/starter-kit.");
});
vi.mock("@tiptap/extension-link", () => {
  throw new Error("The renderer loaded @tiptap/extension-link.");
});
vi.mock("@tiptap/pm/state", () => {
  throw new Error("The renderer loaded @tiptap/pm.");
});

const text = (value: string, marks?: unknown[]) =>
  marks ? { type: "text", text: value, marks } : { type: "text", text: value };
const paragraph = (...content: unknown[]) => ({ type: "paragraph", content });
const doc = (...content: unknown[]) =>
  ({ type: "doc", content }) as RichTextDocument;
const link = (href: unknown, extra: Record<string, unknown> = {}) => ({
  type: "link",
  attrs: { href, ...extra },
});
const item = (...content: unknown[]) => ({ type: "listItem", content });
const bullets = (...items: unknown[]) => ({
  type: "bulletList",
  content: items,
});

function show(content: RichTextDocument, cardHeadingLevel: 1 | 2 = 2) {
  return render(
    <RichText content={content} cardHeadingLevel={cardHeadingLevel} />,
  ).container.firstElementChild as HTMLElement;
}

const allowedTags = new Set([
  "P",
  "H2",
  "H3",
  "H4",
  "UL",
  "OL",
  "LI",
  "BLOCKQUOTE",
  "BR",
  "STRONG",
  "EM",
  "S",
  "A",
  "SPAN",
]);
const allowedAttributes = new Set(["class", "href", "target", "rel", "start"]);

/** Only the subset's elements and attributes were created. */
function expectInert(root: HTMLElement) {
  for (const element of root.querySelectorAll("*")) {
    expect(allowedTags).toContain(element.tagName);
    for (const attribute of element.getAttributeNames()) {
      expect(allowedAttributes).toContain(attribute);
    }
  }
}

// The AC-025 moment: a heading, a bold phrase, a bulleted list and a link.
const ac025 = doc(
  { type: "heading", attrs: { level: 2 }, content: [text("Breakfast walk")] },
  paragraph(
    text("Bánh mì at dawn,"),
    text(" best in District 1", [{ type: "bold" }]),
  ),
  bullets(
    item(
      paragraph(
        text("Stall map", [
          link("https://example.com/food", {
            target: "_blank",
            rel: "opener",
            class: null,
          }),
        ]),
      ),
    ),
  ),
);

describe("moment rich text", () => {
  it("renders a heading, bold phrase, list and link as submitted on the feed", () => {
    const root = show(ac025);
    expect(
      screen.getByRole("heading", { level: 3, name: "Breakfast walk" }),
    ).toBeVisible();
    expect(screen.getByText("best in District 1").tagName).toBe("STRONG");
    expect(root).toHaveTextContent("Bánh mì at dawn, best in District 1");
    const list = screen.getByRole("list");
    const anchor = within(list).getByRole("link", { name: "Stall map" });
    expect(anchor).toHaveAttribute("href", "https://example.com/food");
    expect(anchor).toHaveAttribute("target", "_blank");
    expect(anchor).toHaveAttribute("rel", linkRel);
    expectInert(root);
  });

  it("renders content headings one level below the post page heading", () => {
    show(
      doc(...(ac025.content as unknown[]), {
        type: "heading",
        attrs: { level: 3 },
        content: [text("Stalls")],
      }),
      1,
    );
    expect(
      screen.getByRole("heading", { level: 2, name: "Breakfast walk" }),
    ).toBeVisible();
    expect(
      screen.getByRole("heading", { level: 3, name: "Stalls" }),
    ).toBeVisible();
  });

  it("renders italic, strike, hard breaks, blockquotes, ordered lists and three list levels", () => {
    const root = show(
      doc(
        paragraph(
          text("slow", [{ type: "italic" }, { type: "strike" }]),
          { type: "hardBreak" },
          text("morning"),
        ),
        { type: "blockquote", content: [paragraph(text("Worth it."))] },
        {
          type: "orderedList",
          attrs: { start: 3, type: null },
          content: [item(paragraph(text("third")))],
        },
        bullets(
          item(
            paragraph(text("one")),
            bullets(
              item(
                paragraph(text("two")),
                bullets(item(paragraph(text("three")))),
              ),
            ),
          ),
        ),
      ),
    );
    const slow = screen.getByText("slow");
    expect(slow.tagName).toBe("S");
    expect(slow.closest("em")).not.toBeNull();
    expect(root.querySelector("p br")).not.toBeNull();
    expect(root.querySelector("blockquote")).toHaveTextContent("Worth it.");
    expect(root.querySelector("ol")).toHaveAttribute("start", "3");
    expect(root.querySelectorAll("ul ul ul")).toHaveLength(1);
    expect(root.querySelector("ul ul ul")).toHaveTextContent("three");
    expectInert(root);
  });

  it("keeps spaces and line breaks inside text as written", () => {
    const root = show(doc(paragraph(text("Cà phê  sữa đá\nở chợ Bến Thành"))));
    expect(root.querySelector("p")!.textContent).toBe(
      "Cà phê  sữa đá\nở chợ Bến Thành",
    );
    expect(root).toHaveClass("whitespace-pre-wrap");
  });
});

describe("hostile moment content", () => {
  it("shows markup inside text as text", () => {
    const root = show(
      doc(
        paragraph(text("<script>alert(1)</script>")),
        paragraph(text('<img src="x" onerror="alert(1)">')),
      ),
    );
    expect(root).toHaveTextContent("<script>alert(1)</script>");
    expect(root).toHaveTextContent('<img src="x" onerror="alert(1)">');
    expect(root.querySelector("script, img")).toBeNull();
    expectInert(root);
  });

  it.each([
    "javascript:alert(1)",
    "JavaScript:alert(1)",
    " javascript:alert(1)",
    "data:text/html,<script>alert(1)</script>",
    "mailto:lan@example.com",
    "//example.com/food",
    "https://example.com/a b",
    "https://example.com/\u0001",
    `https://example.com/${"a".repeat(2048)}`,
  ])("shows a link to %j as its text", (href) => {
    const root = show(doc(paragraph(text("Stall map", [link(href)]))));
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
    expect(root).toHaveTextContent("Stall map");
  });

  it("accepts http and https in any case", () => {
    show(
      doc(
        paragraph(text("a", [link("HTTPS://EXAMPLE.COM/FOOD")])),
        paragraph(text("b", [link("http://example.com")])),
      ),
    );
    expect(screen.getAllByRole("link")).toHaveLength(2);
  });

  it("ignores the stored target, rel and class of a link", () => {
    show(
      doc(
        paragraph(
          text("Stall map", [
            link("https://example.com/food", {
              target: "_self",
              rel: "opener",
              class: "evil",
              onclick: "alert(1)",
            }),
          ]),
        ),
      ),
    );
    const anchor = screen.getByRole("link", { name: "Stall map" });
    expect(anchor).toHaveAttribute("target", "_blank");
    expect(anchor).toHaveAttribute("rel", linkRel);
    expect(anchor).not.toHaveClass("evil");
    expect(anchor).not.toHaveAttribute("onclick");
  });

  it("leaves out unsupported nodes, marks and attributes", () => {
    const root = show(
      doc(
        { type: "image", attrs: { src: "https://example.com/x.png" } },
        { type: "iframe", attrs: { src: "https://example.com" } },
        { type: "codeBlock", content: [text("rm -rf /")] },
        { type: "horizontalRule" },
        {
          type: "paragraph",
          attrs: { style: "color:red", onclick: "alert(1)" },
          content: [
            text("kept", [{ type: "underline" }, { type: "code" }]),
            { type: "mention", attrs: { id: "x" } },
          ],
        },
        { type: "heading", attrs: { level: 1 }, content: [text("Level one")] },
      ),
    );
    expect(root.querySelector("img, iframe, pre, code, hr, u, h1")).toBeNull();
    expect(root).not.toHaveTextContent("rm -rf");
    expect(screen.getByText("kept")).toBeVisible();
    // A heading outside levels 2 and 3 is shown as a paragraph.
    expect(screen.getByText("Level one").closest("p")).not.toBeNull();
    expectInert(root);
  });

  it.each<[string, RichTextDocument]>([
    ["content that is not an array", { type: "doc", content: "x" }],
    [
      "a document of another type",
      { type: "html", content: [paragraph(text("x"))] },
    ],
    [
      "children that are not objects",
      doc("x", null, 3, [paragraph(text("x"))]),
    ],
    [
      "text without a string",
      doc(paragraph({ type: "text" }, { type: "text", text: 3 })),
    ],
    [
      "marks that are not an array",
      doc(paragraph({ type: "text", text: "x", marks: "bold" })),
    ],
    [
      "marks that are not objects",
      doc(paragraph(text("x", [null, "bold", 1]))),
    ],
    ["a link without attrs", doc(paragraph(text("x", [{ type: "link" }])))],
    [
      "a link with a non-string href",
      doc(paragraph(text("x", [link({ toString: "https://x" })]))),
    ],
    [
      "a heading without a level",
      doc({ type: "heading", content: [text("x")] }),
    ],
    [
      "a list whose items are not list items",
      doc(bullets(paragraph(text("x")), "y")),
    ],
    [
      "an ordered list with an invalid start",
      doc({
        type: "orderedList",
        attrs: { start: "1; x" },
        content: [item(paragraph(text("x")))],
      }),
    ],
  ])("renders %s without throwing", (_, content) => {
    const root = show(content);
    expectInert(root);
    expect(root.querySelector("ol[start]")).toBeNull();
  });

  it("shows a fourth list level as the text of its items", () => {
    const root = show(
      doc(
        bullets(
          item(
            paragraph(text("1")),
            bullets(
              item(
                paragraph(text("2")),
                bullets(
                  item(
                    paragraph(text("3")),
                    bullets(
                      item(paragraph(text("4a"))),
                      item(paragraph(text("4b"))),
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
    expect(root.querySelector("ul ul ul ul")).toBeNull();
    expect(root.querySelector("ul ul ul")).toHaveTextContent("34a4b");
  });

  it("stops at absurdly deep content without throwing", () => {
    let nested: unknown = paragraph(text("bottom"));
    for (let level = 0; level < 10_000; level += 1) {
      nested = { type: "blockquote", content: [bullets(item(nested))] };
    }
    const root = show(doc(paragraph(text("top")), nested));
    expect(root).toHaveTextContent("top");
    expect(root).not.toHaveTextContent("bottom");
    expectInert(root);
  });
});
