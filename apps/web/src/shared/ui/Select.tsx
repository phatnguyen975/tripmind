import { Check, ChevronDown, ChevronUp } from "lucide-react";
import { Select as RadixSelect } from "radix-ui";

export interface SelectOption<T extends string> {
  value: T;
  label: string;
}

export interface SelectProps<T extends string> {
  id?: string;
  /** Accessible name. Use `labelledBy` with a visible label instead when there is one. */
  ariaLabel?: string;
  /** Id of a visible label. The trigger's name is that label plus the value. */
  labelledBy?: string;
  variant?: "ghost" | "field";
  value: T;
  options: readonly SelectOption<T>[];
  onValueChange: (value: T) => void;
  icon?: React.ReactNode;
  hideValueOnMobile?: boolean;
}

const triggerVariants = {
  ghost: "justify-center border-transparent bg-transparent",
  field: "w-full justify-between border-[var(--line)] bg-[var(--surface)]",
} as const;

const scrollCueClass =
  "flex h-7 shrink-0 items-center justify-center text-[var(--muted)]";

/**
 * Accessible styled Select built on Radix UI Select primitives.
 */
export function Select<T extends string>({
  id,
  ariaLabel,
  labelledBy,
  variant = "ghost",
  value,
  options,
  onValueChange,
  icon,
  hideValueOnMobile = false,
}: SelectProps<T>) {
  return (
    <RadixSelect.Root
      value={value}
      onValueChange={(next) => onValueChange(next as T)}
    >
      <RadixSelect.Trigger
        id={id}
        aria-label={ariaLabel}
        aria-labelledby={labelledBy && id ? `${labelledBy} ${id}` : undefined}
        className={`inline-flex min-h-[44px] min-w-[44px] cursor-pointer items-center gap-1.5 rounded-[var(--radius-control)] border px-2.5 py-2 text-sm font-semibold text-[var(--text)] transition-colors duration-[var(--motion)] hover:bg-[var(--soft)] data-[state=open]:bg-[var(--soft)] ${triggerVariants[variant]}`}
      >
        {icon ? <span aria-hidden="true">{icon}</span> : null}
        <span className={hideValueOnMobile ? "hidden sm:inline" : ""}>
          <RadixSelect.Value />
        </span>
        <RadixSelect.Icon
          aria-hidden="true"
          className={hideValueOnMobile ? "hidden sm:inline" : undefined}
        >
          <ChevronDown size={16} />
        </RadixSelect.Icon>
      </RadixSelect.Trigger>

      <RadixSelect.Portal>
        <RadixSelect.Content
          position="popper"
          sideOffset={6}
          className={`z-50 max-h-[var(--radix-select-content-available-height)] overflow-hidden rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] p-1 text-[var(--text)] shadow-[var(--overlay-shadow)] ${
            variant === "field"
              ? "w-[var(--radix-select-trigger-width)]"
              : "min-w-[10rem]"
          }`}
        >
          {/* Shown only while the list has more to scroll that way. */}
          <RadixSelect.ScrollUpButton
            data-testid="select-scroll-up"
            className={scrollCueClass}
          >
            <ChevronUp size={16} />
          </RadixSelect.ScrollUpButton>
          <RadixSelect.Viewport>
            {options.map((option) => (
              <RadixSelect.Item
                key={option.value}
                value={option.value}
                className="relative flex min-h-[44px] cursor-pointer items-center justify-between gap-3 rounded-[0.35rem] px-3 py-2 text-sm outline-none select-none data-[highlighted]:bg-[var(--soft)] data-[state=checked]:font-bold data-[state=checked]:text-[var(--route)]"
              >
                <RadixSelect.ItemText>{option.label}</RadixSelect.ItemText>
                <RadixSelect.ItemIndicator aria-hidden="true">
                  <Check size={16} />
                </RadixSelect.ItemIndicator>
              </RadixSelect.Item>
            ))}
          </RadixSelect.Viewport>
          <RadixSelect.ScrollDownButton
            data-testid="select-scroll-down"
            className={scrollCueClass}
          >
            <ChevronDown size={16} />
          </RadixSelect.ScrollDownButton>
        </RadixSelect.Content>
      </RadixSelect.Portal>
    </RadixSelect.Root>
  );
}
