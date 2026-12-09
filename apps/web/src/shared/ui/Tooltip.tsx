import { Tooltip as RadixTooltip } from "radix-ui";
import type { ReactElement } from "react";

/**
 * A supplemental label for an icon-only control, which keeps its own
 * accessible name. It shows on hover and keyboard focus, stays open while
 * the pointer moves onto it, and Escape hides it.
 */
export function Tooltip({
  label,
  children,
}: {
  label: string;
  /** The control, which must accept a ref and forward its props. */
  children: ReactElement;
}) {
  return (
    <RadixTooltip.Provider delayDuration={300}>
      <RadixTooltip.Root>
        <RadixTooltip.Trigger asChild>{children}</RadixTooltip.Trigger>
        <RadixTooltip.Portal>
          <RadixTooltip.Content
            side="top"
            sideOffset={6}
            className="z-50 rounded-[var(--radius-control)] bg-[var(--text)] px-2.5 py-1.5 text-sm font-semibold text-[var(--surface)] shadow-[var(--overlay-shadow)]"
          >
            {label}
          </RadixTooltip.Content>
        </RadixTooltip.Portal>
      </RadixTooltip.Root>
    </RadixTooltip.Provider>
  );
}
