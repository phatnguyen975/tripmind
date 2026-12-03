import { Check, ChevronDown } from "lucide-react";
import { Select as RadixSelect } from "radix-ui";

export interface SelectOption<T extends string> {
  value: T;
  label: string;
}

export interface SelectProps<T extends string> {
  id?: string;
  ariaLabel: string;
  value: T;
  options: readonly SelectOption<T>[];
  onValueChange: (value: T) => void;
  icon?: React.ReactNode;
  hideValueOnMobile?: boolean;
}

/**
 * Accessible styled Select built on Radix UI Select primitives.
 */
export function Select<T extends string>({
  id,
  ariaLabel,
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
        className="inline-flex min-h-[44px] min-w-[44px] cursor-pointer items-center justify-center gap-1.5 rounded-[var(--radius-control)] border border-transparent bg-transparent px-2.5 py-2 text-sm font-semibold text-[var(--text)] transition-colors duration-[var(--motion)] hover:bg-[var(--soft)] data-[state=open]:bg-[var(--soft)]"
      >
        {icon ? <span aria-hidden="true">{icon}</span> : null}
        <span className={hideValueOnMobile ? "hidden sm:inline" : ""}>
          <RadixSelect.Value />
        </span>
        <RadixSelect.Icon aria-hidden="true">
          <ChevronDown size={16} />
        </RadixSelect.Icon>
      </RadixSelect.Trigger>

      <RadixSelect.Portal>
        <RadixSelect.Content
          position="popper"
          sideOffset={6}
          className="z-50 min-w-[10rem] overflow-hidden rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] p-1 text-[var(--text)] shadow-[var(--overlay-shadow)]"
        >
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
        </RadixSelect.Content>
      </RadixSelect.Portal>
    </RadixSelect.Root>
  );
}
