import type { ReactNode } from "react";

export function GroupLayout({
  main,
  secondary,
}: {
  main: ReactNode;
  secondary?: ReactNode;
}) {
  return (
    <div
      className={
        secondary
          ? "grid gap-6 min-[900px]:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]"
          : "min-w-0"
      }
    >
      <div className="min-w-0">{main}</div>
      {secondary && <aside className="min-w-0">{secondary}</aside>}
    </div>
  );
}
