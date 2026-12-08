import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useRef, useState } from "react";
import { describe, expect, it, vi } from "vitest";
import { Combobox, type ComboboxOption } from "./Combobox";

const places: ComboboxOption[] = [
  { id: "p017", label: "Chợ Bến Thành" },
  { id: "p020", label: "Bến Nhà Rồng" },
  { id: "p031", label: "Bến Bạch Đằng" },
];

const messages = {
  matches: (count: number) => `${count} results.`,
  noMatches: "No places match.",
  searching: "Searching…",
  loadError: "Places can't be searched right now.",
  tryAgain: "Try again",
};

type Source = (query: string, signal: AbortSignal) => Promise<ComboboxOption[]>;

function byKeyword(query: string) {
  const needle = query.trim().toLowerCase();
  return places.filter((place) =>
    place.label
      .normalize("NFD")
      .replace(/\p{Diacritic}/gu, "")
      .toLowerCase()
      .includes(needle),
  );
}

function Harness({
  source = async (query) => byKeyword(query),
  error,
  onChange = () => {},
}: {
  source?: Source;
  error?: string;
  onChange?: (option: ComboboxOption | null) => void;
}) {
  const [value, setValue] = useState<ComboboxOption | null>(null);
  const input = useRef<HTMLInputElement>(null);
  return (
    <>
      <Combobox
        id="starting-place"
        label="Starting point"
        hint="Each day starts here."
        error={error}
        value={value}
        onChange={(option) => {
          setValue(option);
          onChange(option);
        }}
        loadOptions={source}
        messages={messages}
        inputRef={input}
      />
      <span data-testid="value">{value?.id ?? "none"}</span>
      <button type="button" onClick={() => input.current?.focus()}>
        Focus field
      </button>
    </>
  );
}

const field = () => screen.getByRole("combobox", { name: "Starting point" });

describe("Combobox", () => {
  it("lists the source's matches as the user types and announces the count", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    await user.type(field(), "ben");
    const listbox = await screen.findByRole("listbox", {
      name: "Starting point",
    });
    expect(field()).toHaveAttribute("aria-expanded", "true");
    expect(field()).toHaveAttribute("aria-controls", listbox.id);
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["Chợ Bến Thành", "Bến Nhà Rồng", "Bến Bạch Đằng"]);
    await waitFor(() =>
      expect(screen.getByRole("status")).toHaveTextContent("3 results."),
    );
  });

  it("says that nothing matches", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    await user.type(field(), "zzz");
    await waitFor(() =>
      expect(screen.getByRole("status")).toHaveTextContent("No places match."),
    );
    expect(screen.queryAllByRole("option")).toHaveLength(0);
  });

  it("never replaces newer results with a slower earlier response", async () => {
    const user = userEvent.setup();
    const pending = new Map<string, (options: ComboboxOption[]) => void>();
    const source: Source = (query) =>
      new Promise((resolve) => pending.set(query, resolve));
    render(<Harness source={source} />);
    await user.type(field(), "b");
    await waitFor(() => expect(pending.has("b")).toBe(true));
    await user.type(field(), "en n");
    await waitFor(() => expect(pending.has("ben n")).toBe(true));
    await act(async () => pending.get("ben n")?.([places[1]!]));
    await act(async () => pending.get("b")?.(places));
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["Bến Nhà Rồng"]);
  });

  it("moves through options with the arrow keys, Home and End, and commits with Enter", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<Harness onChange={onChange} />);
    await user.type(field(), "ben");
    await screen.findAllByRole("option");
    const [first, second, third] = screen.getAllByRole("option");
    await user.keyboard("{ArrowDown}");
    expect(field()).toHaveAttribute("aria-activedescendant", first!.id);
    expect(first).toHaveAttribute("aria-selected", "true");
    await user.keyboard("{ArrowDown}");
    expect(field()).toHaveAttribute("aria-activedescendant", second!.id);
    await user.keyboard("{End}");
    expect(field()).toHaveAttribute("aria-activedescendant", third!.id);
    await user.keyboard("{ArrowDown}");
    expect(field()).toHaveAttribute("aria-activedescendant", first!.id);
    await user.keyboard("{ArrowUp}{Home}{ArrowDown}");
    expect(field()).toHaveAttribute("aria-activedescendant", second!.id);
    await user.keyboard("{Enter}");
    expect(onChange).toHaveBeenLastCalledWith(places[1]);
    expect(screen.getByTestId("value")).toHaveTextContent("p020");
    expect(field()).toHaveValue("Bến Nhà Rồng");
    expect(field()).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByRole("listbox")).toBeNull();
  });

  it("closes with Escape without changing the value", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    await user.type(field(), "ben");
    await screen.findAllByRole("option");
    await user.keyboard("{ArrowDown}{Escape}");
    expect(screen.queryByRole("listbox")).toBeNull();
    expect(field()).toHaveAttribute("aria-expanded", "false");
    expect(field()).not.toHaveAttribute("aria-activedescendant");
    expect(screen.getByTestId("value")).toHaveTextContent("none");
    expect(field()).toHaveValue("ben");
  });

  it("commits a clicked option", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    await user.type(field(), "ben");
    await user.click(
      await screen.findByRole("option", { name: "Bến Bạch Đằng" }),
    );
    expect(screen.getByTestId("value")).toHaveTextContent("p031");
    expect(field()).toHaveValue("Bến Bạch Đằng");
    expect(field()).toHaveFocus();
  });

  it("clears the committed value when the text is edited again", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    await user.type(field(), "ben");
    await user.click(
      await screen.findByRole("option", { name: "Chợ Bến Thành" }),
    );
    await user.type(field(), "x");
    expect(screen.getByTestId("value")).toHaveTextContent("none");
  });

  it("wires its hint and error and focuses its input programmatically", async () => {
    const user = userEvent.setup();
    render(<Harness error="Choose a place from the list." />);
    expect(field()).toHaveAttribute("aria-invalid", "true");
    expect(field()).toHaveAccessibleDescription(
      "Each day starts here. Choose a place from the list.",
    );
    await user.click(screen.getByRole("button", { name: "Focus field" }));
    expect(field()).toHaveFocus();
  });

  it("has no error state while valid", () => {
    render(<Harness />);
    expect(field()).not.toHaveAttribute("aria-invalid");
    expect(field()).toHaveAccessibleDescription("Each day starts here.");
  });

  it("shows a failed source with Try again, which retries the same query", async () => {
    const user = userEvent.setup();
    let fail = true;
    const queries: string[] = [];
    const source: Source = async (query) => {
      queries.push(query);
      if (fail) throw new Error("503");
      return byKeyword(query);
    };
    render(<Harness source={source} />);
    await user.type(field(), "ben");
    expect(
      await screen.findByText("Places can't be searched right now."),
    ).toBeInTheDocument();
    expect(field()).toBeEnabled();
    fail = false;
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findAllByRole("option")).toHaveLength(3);
    expect(queries.at(-1)).toBe("ben");
    expect(
      screen.queryByText("Places can't be searched right now."),
    ).toBeNull();
  });
});
