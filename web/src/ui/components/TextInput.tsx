import { useId } from "react";
import type { InputHTMLAttributes, ReactNode } from "react";
import type { FieldProps, TestId } from "@/ui/components/shared";

export interface TextInputProps extends InputHTMLAttributes<HTMLInputElement>, FieldProps {}

export function TextInput({
  label,
  error,
  touched,
  id,
  ...rest
}: TextInputProps & TestId): ReactNode {
  const autoId = useId();
  const inputId = id ?? autoId;
  const showError = touched && error ? error : undefined;
  const { ["data-testid"]: _tid, ...inputRest } = rest as InputHTMLAttributes<HTMLInputElement> &
    TestId & { "data-testid"?: string };
  return (
    <div>
      <label htmlFor={inputId}>{label}</label>
      <input
        id={inputId}
        data-testid={rest["data-testid"]}
        aria-invalid={showError ? true : undefined}
        aria-describedby={showError ? `${inputId}-error` : undefined}
        {...inputRest}
      />
      {showError ? (
        <p id={`${inputId}-error`} role="alert">
          {showError}
        </p>
      ) : null}
    </div>
  );
}
