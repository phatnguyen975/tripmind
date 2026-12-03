export function SkipLink({
  href = "#main",
  label,
}: {
  href?: string;
  label: string;
}) {
  return (
    <a href={href} className="tm-skip-link">
      {label}
    </a>
  );
}
