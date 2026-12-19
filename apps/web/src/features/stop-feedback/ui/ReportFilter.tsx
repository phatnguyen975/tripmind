import { useId } from "react";
import { Select, type SelectOption } from "@/shared/ui";

/** One labelled filter of a report list. */
export function ReportFilter<T extends string>({
  label,
  value,
  options,
  onValueChange,
}: {
  label: string;
  value: T;
  options: readonly SelectOption<T>[];
  onValueChange: (value: T) => void;
}) {
  const id = useId();
  return (
    <div className="min-w-0 flex-1 basis-48 space-y-1">
      <span id={`${id}-label`} className="block text-sm font-semibold">
        {label}
      </span>
      {/* In a form the select adds a hidden native one beside itself, which
          must not take the spacing below the control. */}
      <div>
        <Select
          id={id}
          labelledBy={`${id}-label`}
          variant="field"
          value={value}
          options={options}
          onValueChange={onValueChange}
        />
      </div>
    </div>
  );
}
