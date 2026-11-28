import type { ButtonHTMLAttributes, ReactNode } from "react";
import type { TestId } from "@/ui/components/shared";

export type ButtonVariant = "primary" | "secondary" | "danger" | "ghost";
export type ButtonSize = "md" | "lg";

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
  loading?: boolean;
}

export function Button({
  type = "button",
  variant = "primary",
  size = "md",
  loading = false,
  disabled,
  children,
  ...rest
}: ButtonProps & TestId): ReactNode {
  const { ["data-testid"]: testId, ...buttonRest } = rest;
  return (
    <button
      type={type === "submit" ? "submit" : type === "reset" ? "reset" : "button"}
      data-testid={testId ?? `button-${variant}`}
      aria-busy={loading || undefined}
      disabled={disabled ?? loading}
      data-variant={variant}
      data-size={size}
      {...buttonRest}
    >
      {loading ? <span data-testid="button-spinner" aria-hidden="true" /> : null}
      {children}
    </button>
  );
}
