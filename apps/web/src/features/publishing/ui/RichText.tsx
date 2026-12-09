import { Fragment, type ReactNode } from "react";
import type { RichTextDocument } from "../api/publishingSchemas";
import {
  headingLevels,
  isSafeHref,
  linkRel,
  maxListDepth,
  maxOrderedListStart,
} from "../model/richTextSubset";

type JsonObject = Record<string, unknown>;

interface Context {
  /** The level of the card heading the content sits under. */
  cardHeadingLevel: 1 | 2;
  listDepth: number;
  inQuote: boolean;
  /** Nodes entered so far, bounding absurdly deep content. */
  depth: number;
}

// Valid content is at most a few levels deep; anything deeper is not shown.
const maxDepth = 16;

const asObject = (value: unknown): JsonObject | null =>
  typeof value === "object" && value !== null && !Array.isArray(value)
    ? (value as JsonObject)
    : null;

const childrenOf = (node: JsonObject): unknown[] =>
  Array.isArray(node.content) ? node.content : [];

const headingClass = ["text-lg font-bold", "text-base font-bold"];

function renderInline(nodes: unknown[]): ReactNode[] {
  return nodes.map((value, index) => {
    const node = asObject(value);
    if (node?.type === "hardBreak") return <br key={index} />;
    if (node?.type !== "text" || typeof node.text !== "string") return null;

    const marks = new Set<string>();
    let href: string | null = null;
    for (const markValue of Array.isArray(node.marks) ? node.marks : []) {
      const mark = asObject(markValue);
      if (mark?.type === "link") {
        const linkHref = asObject(mark.attrs)?.href;
        // A link to anything but http(s) is shown as its text.
        if (isSafeHref(linkHref)) href = linkHref;
      } else if (
        mark?.type === "bold" ||
        mark?.type === "italic" ||
        mark?.type === "strike"
      ) {
        marks.add(mark.type);
      }
    }

    let element: ReactNode = node.text;
    if (marks.has("strike")) element = <s>{element}</s>;
    if (marks.has("italic")) element = <em>{element}</em>;
    if (marks.has("bold")) element = <strong>{element}</strong>;
    if (href !== null) {
      // The stored target, rel and class are ignored.
      element = (
        <a
          href={href}
          target="_blank"
          rel={linkRel}
          className="font-semibold text-[var(--route)] underline underline-offset-4"
        >
          {element}
        </a>
      );
    }
    return <span key={index}>{element}</span>;
  });
}

function renderList(
  node: JsonObject,
  index: number,
  context: Context,
): ReactNode {
  const items = childrenOf(node)
    .map(asObject)
    .filter((item): item is JsonObject => item?.type === "listItem");
  if (context.listDepth >= maxListDepth) {
    // A list nested deeper than the subset allows shows its items' text.
    return (
      <Fragment key={index}>
        {items.map((item, itemIndex) => (
          <Fragment key={itemIndex}>
            {renderBlocks(childrenOf(item), context)}
          </Fragment>
        ))}
      </Fragment>
    );
  }
  const inner = { ...context, listDepth: context.listDepth + 1 };
  const listItems = items.map((item, itemIndex) => (
    <li key={itemIndex} className="space-y-2">
      {renderBlocks(childrenOf(item), inner)}
    </li>
  ));
  if (node.type === "bulletList") {
    return (
      <ul key={index} className="list-disc space-y-1 pl-6">
        {listItems}
      </ul>
    );
  }
  const start = asObject(node.attrs)?.start;
  const validStart =
    Number.isInteger(start) &&
    (start as number) >= 1 &&
    (start as number) <= maxOrderedListStart
      ? (start as number)
      : undefined;
  return (
    <ol key={index} start={validStart} className="list-decimal space-y-1 pl-6">
      {listItems}
    </ol>
  );
}

function renderBlocks(nodes: unknown[], parent: Context): ReactNode[] {
  if (parent.depth >= maxDepth) return [];
  const context = { ...parent, depth: parent.depth + 1 };
  return nodes.map((value, index) => {
    const node = asObject(value);
    switch (node?.type) {
      case "paragraph":
        return <p key={index}>{renderInline(childrenOf(node))}</p>;
      case "heading": {
        const level = asObject(node.attrs)?.level;
        if (level !== 2 && level !== 3) {
          return <p key={index}>{renderInline(childrenOf(node))}</p>;
        }
        // Content headings sit one level below the card heading.
        const rank = headingLevels.indexOf(level);
        const Tag = `h${level + context.cardHeadingLevel - 1}` as
          "h2" | "h3" | "h4";
        return (
          <Tag key={index} className={headingClass[rank]}>
            {renderInline(childrenOf(node))}
          </Tag>
        );
      }
      case "bulletList":
      case "orderedList":
        return renderList(node, index, context);
      case "blockquote":
        if (context.inQuote) {
          return (
            <Fragment key={index}>
              {renderBlocks(childrenOf(node), context)}
            </Fragment>
          );
        }
        return (
          <blockquote
            key={index}
            className="space-y-2 border-l-4 border-[var(--line)] pl-4"
          >
            {renderBlocks(childrenOf(node), { ...context, inQuote: true })}
          </blockquote>
        );
      default:
        // Unsupported nodes are not shown.
        return null;
    }
  });
}

interface Props {
  content: RichTextDocument;
  /** The level of the card heading: 2 on the feed, 1 on the post page. */
  cardHeadingLevel: 1 | 2;
}

/**
 * Shows stored moment content through the supported subset. Only the
 * subset's elements are created, links get safe attributes, and anything
 * else is left out, so hostile content renders inert.
 */
export function RichText({ content, cardHeadingLevel }: Props) {
  const blocks =
    content.type === "doc"
      ? renderBlocks(childrenOf(content), {
          cardHeadingLevel,
          listDepth: 0,
          inQuote: false,
          depth: 0,
        })
      : [];
  return (
    <div className="space-y-3 break-words whitespace-pre-wrap [overflow-wrap:anywhere]">
      {blocks}
    </div>
  );
}
