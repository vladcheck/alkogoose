import { useId } from "react";
import type { ReactNode, TextareaHTMLAttributes } from "react";
import type { FieldProps, TestId } from "@/ui/components/shared";

export interface TextareaProps extends TextareaHTMLAttributes<HTMLTextAreaElement>, FieldProps {}

export function Textarea({
  label,
  error,
  touched,
  id,
  ...rest
}: TextareaProps & TestId): ReactNode {
  const autoId = useId();
  const inputId = id ?? autoId;
  const showError = touched && error ? error : undefined;
  const { ["data-testid"]: testId, ...areaRest } =
    rest as TextareaHTMLAttributes<HTMLTextAreaElement> & TestId;
  return (
    <div>
      <label htmlFor={inputId}>{label}</label>
      <textarea
        id={inputId}
        data-testid={testId}
        aria-invalid={showError ? true : undefined}
        aria-describedby={showError ? `${inputId}-error` : undefined}
        {...areaRest}
      />
      {showError ? (
        <p id={`${inputId}-error`} role="alert">
          {showError}
        </p>
      ) : null}
    </div>
  );
}
