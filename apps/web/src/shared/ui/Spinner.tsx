export function Spinner({ label }: { label?: string }) {
  return (
    <span className="inline-flex items-center gap-2">
      <span className="tm-spinner" aria-hidden="true" />
      {label ? <span>{label}</span> : null}
    </span>
  );
}
