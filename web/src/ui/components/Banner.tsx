import { Button } from "@/ui/components/Button";

import type { HTMLAttributes, ReactNode } from "react";
import type { TestId } from "@/ui/components/shared";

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
        <Button variant="secondary" data-testid="banner-retry" onClick={onRetry}>
          Повторить
        </Button>
      ) : null}
    </div>
  );
}
