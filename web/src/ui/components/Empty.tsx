import { Button } from "@/ui/components/Button";

import type { HTMLAttributes, ReactNode } from "react";
import type { TestId } from "@/ui/components/shared";

export function Empty({
  text,
  cta,
  onCta,
  ...rest
}: {
  text: string;
  cta?: string;
  onCta?: () => void;
} & HTMLAttributes<HTMLDivElement> &
  TestId): ReactNode {
  const { ["data-testid"]: testId, ...divRest } = rest;
  return (
    <div data-testid={testId ?? "empty"} {...divRest}>
      <p>{text}</p>
      {cta ? (
        <Button data-testid="empty-cta" onClick={onCta}>
          {cta}
        </Button>
      ) : null}
    </div>
  );
}
