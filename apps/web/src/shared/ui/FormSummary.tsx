export interface FormSummaryError {
  id: string;
  message: string;
}

export interface FormSummaryProps {
  title: string;
  errors: FormSummaryError[];
}

/**
 * Accessible validation summary linking to affected form fields.
 */
export function FormSummary({ title, errors }: FormSummaryProps) {
  if (errors.length === 0) return null;

  return (
    <div
      role="alert"
      tabIndex={-1}
      className="rounded-[var(--radius-control)] border-s-4 border-[var(--error)] bg-[var(--error-surface)] p-3 text-sm text-[var(--error)]"
    >
      <p className="font-bold">{title}</p>
      <ul className="mt-1.5 list-disc space-y-1 ps-5">
        {errors.map((err) => (
          <li key={`${err.id}-${err.message}`}>
            <a
              href={`#${err.id}`}
              className="underline underline-offset-2 hover:opacity-80"
            >
              {err.message}
            </a>
          </li>
        ))}
      </ul>
    </div>
  );
}
