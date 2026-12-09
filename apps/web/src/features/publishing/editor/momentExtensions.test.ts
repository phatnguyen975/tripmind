import { Editor, type JSONContent } from "@tiptap/react";
import { afterEach, describe, expect, it } from "vitest";
import {
  linkRel,
  supportedMarks,
  supportedNodes,
} from "../model/richTextSubset";
import { momentExtensions } from "./momentExtensions";

let editor: Editor | null = null;

function headless(content: JSONContent | string = "") {
  editor = new Editor({ extensions: momentExtensions, content });
  return editor;
}

afterEach(() => {
  editor?.destroy();
  editor = null;
});

type Json = Record<string, unknown>;

/**
 * The problems the server would report for a moment document, following the
 * backend's content grammar (`apps/backend/internal/modules/publishing/
 * content_grammar.go`): allowed keys, structure, attribute values and marks.
 * Text length is checked by the server alone and is left out.
 */
function contractProblems(doc: JSONContent): string[] {
  const problems: string[] = [];
  const keys = (node: Json, path: string, ...allowed: string[]) => {
    for (const key of Object.keys(node)) {
      if (!allowed.includes(key)) problems.push(`${path}: key ${key}`);
    }
  };
  const children = (node: Json) =>
    Array.isArray(node.content) ? (node.content as Json[]) : [];

  const inlines = (node: Json, path: string) =>
    children(node).forEach((child, index) => {
      const at = `${path}/${index}`;
      if (child.type === "hardBreak") return keys(child, at, "type");
      if (child.type !== "text") return problems.push(`${at}: ${child.type}`);
      keys(child, at, "type", "text", "marks");
      if (typeof child.text !== "string" || child.text === "") {
        problems.push(`${at}: text`);
      }
      const seen = new Set<string>();
      for (const mark of (child.marks ?? []) as Json[]) {
        if (seen.has(String(mark.type))) problems.push(`${at}: repeated mark`);
        seen.add(String(mark.type));
        if (mark.type !== "link") {
          if (!["bold", "italic", "strike"].includes(String(mark.type))) {
            problems.push(`${at}: mark ${mark.type}`);
          }
          keys(mark, at, "type");
          continue;
        }
        keys(mark, at, "type", "attrs");
        const attrs = (mark.attrs ?? {}) as Json;
        keys(attrs, `${at} link`, "href", "target", "rel", "class");
        if (!/^https?:\/\/[^\s\p{Cc}]+$/iu.test(String(attrs.href))) {
          problems.push(`${at}: href`);
        }
        if (attrs.target != null && attrs.target !== "_blank") {
          problems.push(`${at}: target`);
        }
        if (
          attrs.rel != null &&
          (typeof attrs.rel !== "string" || [...attrs.rel].length > 100)
        ) {
          problems.push(`${at}: rel`);
        }
        if (attrs.class != null) problems.push(`${at}: class`);
      }
    });

  const paragraph = (node: Json, path: string) => {
    keys(node, path, "type", "content");
    inlines(node, path);
  };

  const list = (node: Json, path: string, level: number) => {
    keys(
      node,
      path,
      ...(node.type === "orderedList"
        ? ["type", "attrs", "content"]
        : ["type", "content"]),
    );
    if (node.type === "orderedList" && node.attrs) {
      const attrs = node.attrs as Json;
      keys(attrs, `${path} attrs`, "start", "type");
      const start = attrs.start;
      if (
        "start" in attrs &&
        !(
          Number.isInteger(start) &&
          (start as number) >= 1 &&
          (start as number) <= 10_000
        )
      ) {
        problems.push(`${path}: start ${String(start)}`);
      }
      if (attrs.type != null)
        problems.push(`${path}: type ${String(attrs.type)}`);
    }
    children(node).forEach((item, itemIndex) => {
      const at = `${path}/${itemIndex}`;
      if (item.type !== "listItem") {
        problems.push(`${at}: ${String(item.type)}`);
        return;
      }
      keys(item, at, "type", "content");
      children(item).forEach((child, index) => {
        const childAt = `${at}/${index}`;
        if (child.type === "paragraph") return paragraph(child, childAt);
        const nested =
          child.type === "bulletList" || child.type === "orderedList";
        if (index > 0 && level < 3 && nested) {
          return list(child, childAt, level + 1);
        }
        problems.push(`${childAt}: ${String(child.type)} at level ${level}`);
      });
    });
  };

  const block = (node: Json, path: string, topLevel: boolean): void => {
    if (node.type === "paragraph") return paragraph(node, path);
    if (node.type === "bulletList" || node.type === "orderedList") {
      return list(node, path, 1);
    }
    if (topLevel && node.type === "heading") {
      keys(node, path, "type", "attrs", "content");
      const level = (node.attrs as Json | undefined)?.level;
      if (level !== 2 && level !== 3) {
        problems.push(`${path}: level ${String(level)}`);
      }
      inlines(node, path);
      return;
    }
    if (topLevel && node.type === "blockquote") {
      keys(node, path, "type", "content");
      children(node).forEach((child, index) =>
        block(child, `${path}/${index}`, false),
      );
      return;
    }
    problems.push(`${path}: ${String(node.type)}`);
  };

  const root = doc as Json;
  keys(root, "", "type", "content");
  if (root.type !== "doc") problems.push("type");
  children(root).forEach((child, index) => block(child, `/${index}`, true));
  return problems;
}

/** The node and mark types used anywhere in a document. */
function typesIn(node: JSONContent, found = new Set<string>()) {
  if (node.type) found.add(node.type);
  for (const mark of node.marks ?? []) found.add(mark.type);
  for (const child of node.content ?? []) typesIn(child, found);
  return found;
}

const text = (value: string) => ({ type: "text", text: value });
const item = (...content: JSONContent[]): JSONContent => ({
  type: "listItem",
  content: [{ type: "paragraph", content: [text("x")] }, ...content],
});
const bullets = (...items: JSONContent[]): JSONContent => ({
  type: "bulletList",
  content: items,
});
/** A document with lists nested `depth` levels deep. */
function nestedLists(depth: number): JSONContent {
  let list = bullets(item());
  for (let level = 1; level < depth; level += 1) list = bullets(item(list));
  return { type: "doc", content: [list] };
}
const isList = (node: JSONContent) =>
  node.type === "bulletList" || node.type === "orderedList";
const listDepth = (node: JSONContent): number =>
  Math.max(
    0,
    ...(node.content ?? []).map(
      (child) => (isList(child) ? 1 : 0) + listDepth(child),
    ),
  );

describe("moment editor configuration", () => {
  it("builds a schema with exactly the supported nodes and marks", () => {
    const { schema } = headless();
    expect(Object.keys(schema.nodes).sort()).toEqual(
      [...supportedNodes].sort(),
    );
    expect(Object.keys(schema.marks).sort()).toEqual(
      [...supportedMarks].sort(),
    );
  });

  it("emits a full moment the server accepts", () => {
    const instance = headless(
      [
        "<h2>Breakfast walk</h2>",
        "<p>Bánh mì <strong>at</strong> <em>dawn</em> <s>late</s><br>",
        '<a href="https://example.com/food" title="Map">Stall map</a></p>',
        "<ul><li><p>one</p><ul><li><p>two</p><ol><li><p>three</p></li></ol></li></ul></li></ul>",
        '<ol start="3"><li><p>three</p></li></ol>',
        "<blockquote><p>Worth it.</p><ul><li><p>quoted</p></li></ul></blockquote>",
        "<h3>Stalls</h3>",
      ].join(""),
    );
    const json = instance.getJSON();
    expect(contractProblems(json)).toEqual([]);
    expect([...typesIn(json)].sort()).toEqual(
      [...supportedNodes, ...supportedMarks].sort(),
    );
  });

  it("offers headings at levels 2 and 3 only", () => {
    const instance = headless("<p>Breakfast</p>");
    expect(instance.commands.setHeading({ level: 1 })).toBe(false);
    expect(instance.commands.setHeading({ level: 4 })).toBe(false);
    expect(instance.commands.setHeading({ level: 2 })).toBe(true);
    expect(instance.getJSON().content?.[0]).toMatchObject({
      type: "heading",
      attrs: { level: 2 },
    });
    // Loaded level 1 headings, code and rules become supported content.
    instance.commands.setContent(
      "<h1>Title</h1><pre><code>x</code></pre><hr><p><u>u</u><code>c</code></p>",
    );
    expect(typesIn(instance.getJSON())).not.toContain("heading");
    expect(contractProblems(instance.getJSON())).toEqual([]);
  });

  it("emits links with fixed attributes, even when pasted with their own", () => {
    const instance = headless("<p>Stall map</p>");
    instance.commands.selectAll();
    expect(
      instance.commands.setLink({ href: "https://example.com/food" }),
    ).toBe(true);
    const fixed = {
      type: "link",
      attrs: {
        href: "https://example.com/food",
        target: "_blank",
        rel: linkRel,
        class: null,
      },
    };
    expect(instance.getJSON().content?.[0]?.content?.[0]?.marks).toEqual([
      fixed,
    ]);

    instance.commands.setContent(
      `<p><a href="https://example.com/food" class="btn" target="_self" title="t" rel="${"x".repeat(150)}">Stall map</a></p>`,
    );
    expect(instance.getJSON().content?.[0]?.content?.[0]?.marks).toEqual([
      fixed,
    ]);
    expect(contractProblems(instance.getJSON())).toEqual([]);
  });

  it.each([
    "javascript:alert(1)",
    "mailto:lan@example.com",
    "data:text/html,x",
  ])("refuses a link to %s", (href) => {
    const instance = headless("<p>Stall map</p>");
    instance.commands.selectAll();
    instance.commands.setLink({ href });
    expect(typesIn(instance.getJSON())).not.toContain("link");
    instance.commands.setContent(`<p><a href="${href}">Stall map</a></p>`);
    expect(typesIn(instance.getJSON())).not.toContain("link");
  });

  it.each([
    ['<ol type="a"><li><p>a</p></li></ol>', 1],
    ['<ol start="0"><li><p>a</p></li></ol>', 1],
    ['<ol start="99999"><li><p>a</p></li></ol>', 10_000],
    ['<ol start="x"><li><p>a</p></li></ol>', 1],
    ['<ol start="7"><li><p>a</p></li></ol>', 7],
  ])("fits the ordered list attributes of %s", (html, start) => {
    const instance = headless();
    instance.commands.setContent(html);
    const json = instance.getJSON();
    expect(json.content?.[0]?.attrs).toEqual({ start, type: null });
    expect(contractProblems(json)).toEqual([]);
  });

  it.each([
    "<blockquote><h2>x</h2></blockquote>",
    "<blockquote><blockquote><p>y</p></blockquote></blockquote>",
    "<ul><li><p>a</p><h3>b</h3></li></ul>",
    "<ul><li><p>a</p><blockquote><p>c</p></blockquote></li></ul>",
  ])("refuses content the server would reject: %s", (html) => {
    const instance = headless("<p>kept</p>");
    instance.commands.setContent(html);
    instance.commands.insertContent(html);
    expect(contractProblems(instance.getJSON())).toEqual([]);
    expect(instance.getText()).toContain("kept");
  });

  it("refuses a heading inside a quote and a quote inside a list item", () => {
    const instance = headless(
      "<blockquote><p>quote</p></blockquote><ul><li><p>item</p></li></ul>",
    );
    instance.commands.setTextSelection(3);
    expect(instance.state.selection.$from.parent.textContent).toBe("quote");
    instance.commands.setHeading({ level: 2 });
    instance.commands.setTextSelection(instance.state.doc.content.size - 5);
    expect(instance.state.selection.$from.parent.textContent).toBe("item");
    instance.commands.toggleBlockquote();
    expect(contractProblems(instance.getJSON())).toEqual([]);
    expect(typesIn(instance.getJSON())).not.toContain("heading");
  });

  it("accepts three list levels and refuses a fourth", () => {
    const instance = headless();
    instance.commands.setContent(nestedLists(3));
    expect(listDepth(instance.getJSON())).toBe(3);
    instance.commands.setContent(nestedLists(4));
    expect(listDepth(instance.getJSON())).toBe(3);
    instance.commands.insertContent(nestedLists(4).content!);
    expect(listDepth(instance.getJSON())).toBe(3);
    expect(contractProblems(instance.getJSON())).toEqual([]);
  });

  it("refuses to indent a third-level item into a fourth level", () => {
    // The third level has two items, so the second one could be indented.
    const instance = headless({
      type: "doc",
      content: [bullets(item(bullets(item(bullets(item(), item())))))],
    });
    // Put the cursor in the last third-level item and try to indent it.
    instance.commands.setTextSelection(instance.state.doc.content.size - 7);
    const { $from } = instance.state.selection;
    expect($from.node($from.depth - 1).type.name).toBe("listItem");
    expect($from.index($from.depth - 2)).toBe(1);
    instance.commands.sinkListItem("listItem");
    expect(listDepth(instance.getJSON())).toBe(3);
  });

  it("keeps accepting edits to loaded content that does not fit", () => {
    const instance = headless("<blockquote><h2>loaded</h2></blockquote>");
    // The end of the heading text, before its closing and the quote's.
    instance.commands.setTextSelection(instance.state.doc.content.size - 2);
    instance.commands.insertContent("!");
    expect(instance.getText()).toContain("loaded!");
  });
});
