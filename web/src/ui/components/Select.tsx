import { useId } from "react";
import type { ReactNode, SelectHTMLAttributes } from "react";
import type { FieldProps, TestId } from "@/ui/components/shared";

export interface SelectProps extends SelectHTMLAttributes<HTMLSelectElement>, FieldProps {
  options: { value: string; label: string }[];
}

export function Select({
  label,
  error,
  touched,
  options,
  id,
  ...rest
}: SelectProps & TestId): ReactNode {
  const autoId = useId();
  const inputId = id ?? autoId;
  const showError = touched && error ? error : undefined;
  const { ["data-testid"]: testId, ...selectRest } =
    rest as SelectHTMLAttributes<HTMLSelectElement> & TestId;
  return (
    <div>
      <label htmlFor={inputId}>{label}</label>
      <select
        id={inputId}
        data-testid={testId}
        aria-invalid={showError ? true : undefined}
        aria-describedby={showError ? `${inputId}-error` : undefined}
        {...selectRest}
      >
        {options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
      {showError ? (
        <p id={`${inputId}-error`} role="alert">
          {showError}
        </p>
      ) : null}
    </div>
  );
}
