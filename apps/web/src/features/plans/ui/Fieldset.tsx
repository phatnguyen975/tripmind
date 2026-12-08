import type { ReactNode } from "react";

export function Fieldset({
  legend,
  children,
}: {
  legend: string;
  children: ReactNode;
}) {
  return (
    <fieldset className="min-w-0 space-y-2">
      <legend className="text-sm font-semibold">{legend}</legend>
      {children}
    </fieldset>
  );
}
