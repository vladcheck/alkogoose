import type { ButtonHTMLAttributes, ReactNode } from "react";
import type { TestId } from "@/ui/components/shared";
import type { ButtonSize, ButtonVariant } from "@/ui/components/Button";

export interface IconButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  /** Accessible name for the icon-only button (rendered as aria-label). */
  label: string;
  variant?: ButtonVariant;
  size?: ButtonSize;
  loading?: boolean;
  children: ReactNode;
}

/**
 * Icon-only button speaking the same variant language as Button. Defaults to `ghost`: icon actions
 * are usually quiet affordances — pass primary/secondary/danger when the action needs emphasis.
 */
export function IconButton({
  label,
  variant = "ghost",
  size = "md",
  loading = false,
  disabled,
  children,
  ...rest
}: IconButtonProps & TestId): ReactNode {
  const { ["data-testid"]: testId, ["aria-label"]: _ignoredLabel, ...buttonRest } = rest;
  return (
    <button
      type="button"
      aria-label={label}
      data-testid={testId ?? "icon-button"}
      data-variant={variant}
      data-size={size}
      data-icon="true"
      aria-busy={loading || undefined}
      disabled={disabled ?? loading}
      {...buttonRest}
    >
      {loading ? <span data-testid="button-spinner" aria-hidden="true" /> : null}
      {children}
    </button>
  );
}
