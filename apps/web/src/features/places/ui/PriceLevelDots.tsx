const LEVELS = [1, 2, 3, 4] as const;

/**
 * Four dots, `level` of them filled. Shape (solid vs hollow) carries the
 * meaning, not colour or opacity, so it stays readable in any theme. Decorative:
 * callers give the level in text alongside.
 */
export function PriceLevelDots({ level }: { level: number }) {
  return (
    <span aria-hidden="true" className="inline-flex items-center gap-1">
      {LEVELS.map((step) => (
        <span
          key={step}
          className={
            step <= level
              ? "size-2.5 rounded-full bg-current"
              : "size-2.5 rounded-full border-[1.5px] border-current opacity-50"
          }
        />
      ))}
    </span>
  );
}
