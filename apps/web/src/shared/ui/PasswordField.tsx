import { Eye, EyeOff } from "lucide-react";
import {
  forwardRef,
  useState,
  type InputHTMLAttributes,
  type ReactNode,
} from "react";
import { FormField } from "./FormField";

export interface PasswordFieldProps extends Omit<
  InputHTMLAttributes<HTMLInputElement>,
  "type"
> {
  id: string;
  label: string;
  labelAction?: ReactNode;
  hint?: string;
  error?: string;
  showLabel: string;
  hideLabel: string;
}

export const inputBaseClasses =
  "min-h-[44px] w-full rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3 py-2 text-[var(--text)] placeholder:text-[var(--muted)] aria-[invalid=true]:border-[var(--error)]";

/**
 * Password input with an accessible visibility toggle button.
 */
export const PasswordField = forwardRef<HTMLInputElement, PasswordFieldProps>(
  function PasswordField(
    {
      id,
      label,
      labelAction,
      required,
      hint,
      error,
      showLabel,
      hideLabel,
      className = "",
      ...inputProps
    },
    ref,
  ) {
    const [visible, setVisible] = useState(false);

    return (
      <FormField
        id={id}
        label={label}
        labelAction={labelAction}
        required={required}
        hint={hint}
        error={error}
      >
        {(controlProps) => (
          <div className="relative flex items-center">
            <input
              ref={ref}
              type={visible ? "text" : "password"}
              className={`${inputBaseClasses} pe-12 ${className}`}
              {...controlProps}
              {...inputProps}
            />
            <button
              type="button"
              onClick={() => setVisible((prev) => !prev)}
              aria-label={visible ? hideLabel : showLabel}
              aria-pressed={visible}
              className="absolute inset-e-0 flex min-h-[44px] min-w-[44px] cursor-pointer items-center justify-center rounded-[var(--radius-control)] text-[var(--route)] transition-colors duration-[var(--motion)] hover:text-[var(--action)]"
            >
              {visible ? (
                <EyeOff size={20} aria-hidden="true" />
              ) : (
                <Eye size={20} aria-hidden="true" />
              )}
            </button>
          </div>
        )}
      </FormField>
    );
  },
);
