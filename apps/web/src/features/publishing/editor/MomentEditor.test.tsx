import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, it, vi } from "vitest";
import { momentTextLength } from "../model/momentTextLength";
import MomentEditor from "./MomentEditor";

it("rejects an unsupported link without changing the draft", async () => {
  const user = userEvent.setup();
  const onChange = vi.fn();
  render(
    <MomentEditor
      locale="en"
      initialContent={initialContent}
      onChange={onChange}
    />,
  );
  await user.click(await screen.findByRole("button", { name: "Link" }));
  await user.type(
    screen.getByRole("textbox", { name: "Link address" }),
    "ftp://example.test",
  );
  await user.click(screen.getByRole("button", { name: "Apply" }));
  expect(screen.getByRole("alert")).toHaveTextContent("unsupported formatting");
  expect(
    screen.getByRole("textbox", { name: "Moment text" }),
  ).toHaveTextContent("ế😀");
  expect(onChange).not.toHaveBeenCalled();
});

const initialContent = {
  type: "doc",
  content: [
    {
      type: "paragraph",
      content: [
        { type: "text", text: "  ế😀" },
        { type: "hardBreak" },
        { type: "text", text: "a  " },
      ],
    },
  ],
};

it.each([
  ["\u0085 \n", 0],
  ["😀", 1],
  ["ế".repeat(5000), 5000],
  ["😀".repeat(5001), 5001],
])("counts the submitted text stream in Unicode code points", (text, count) => {
  expect(
    momentTextLength({ type: "doc", content: [{ type: "text", text }] }),
  ).toBe(count);
});

it("focuses the prefilled field and describes it with the contract character count", async () => {
  render(
    <MomentEditor
      locale="en"
      initialContent={initialContent}
      onChange={vi.fn()}
    />,
  );
  const field = await screen.findByRole("textbox", { name: "Moment text" });
  expect(field).toHaveFocus();
  expect(field).toHaveAccessibleDescription("4/5,000");
});

it("moves the single toolbar tab stop and keeps the draft on rejection", async () => {
  const user = userEvent.setup();
  render(
    <MomentEditor
      locale="en"
      initialContent={initialContent}
      error="invalid"
      onChange={vi.fn()}
    />,
  );
  const toolbar = await screen.findByRole("toolbar");
  const buttons = within(toolbar).getAllByRole("button");
  expect(buttons.filter((button) => button.tabIndex === 0)).toHaveLength(1);
  buttons[0]?.focus();
  await user.keyboard("{ArrowRight}");
  expect(buttons[1]).toHaveFocus();
  expect(buttons.filter((button) => button.tabIndex === 0)).toEqual([
    buttons[1],
  ]);
  const field = screen.getByRole("textbox", { name: "Moment text" });
  expect(field).toHaveTextContent("ế😀");
  expect(field).toHaveAttribute("aria-invalid", "true");
  expect(screen.getByRole("alert")).toBeVisible();
});
