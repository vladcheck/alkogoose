import type { HTMLAttributes, ReactNode } from "react";
import type { TestId } from "./shared";

export function Banner({
  tone,
  message,
  onRetry,
  ...rest
}: {
  tone: "error" | "info";
  message: string;
  onRetry?: () => void;
} & HTMLAttributes<HTMLDivElement> &
  TestId): ReactNode {
  const { ["data-testid"]: testId, ...divRest } = rest;
  return (
    <div data-testid={testId ?? `banner-${tone}`} role="alert" {...divRest}>
      <p>{message}</p>
      {onRetry ? (
        <button type="button" data-testid="banner-retry" onClick={onRetry}>
          Повторить
        </button>
      ) : null}
    </div>
  );
}
