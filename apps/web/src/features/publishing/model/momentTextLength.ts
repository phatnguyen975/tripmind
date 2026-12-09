import type { JSONContent } from "@tiptap/react";

export const MOMENT_TEXT_LIMIT = 5000;

/** Match the server's text stream and Unicode whitespace rules. */
export function momentTextLength(content: JSONContent): number {
  const parts: string[] = [];
  function append(node: JSONContent) {
    if (node.type === "hardBreak") parts.push("\n");
    if (node.type === "text" && node.text) parts.push(node.text);
    node.content?.forEach(append);
  }
  append(content);
  const trimmed = parts
    .join("")
    .replace(/^\p{White_Space}+|\p{White_Space}+$/gu, "");
  return Array.from(trimmed).length;
}
