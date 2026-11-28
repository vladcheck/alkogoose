import type { HTMLAttributes, ReactNode } from "react";
import type { TestId } from "@/ui/components/shared";

export function Card({ children, ...rest }: HTMLAttributes<HTMLDivElement> & TestId): ReactNode {
  const { ["data-testid"]: testId, ...divRest } = rest;
  return (
    <div data-testid={testId ?? "card"} {...divRest}>
      {children}
    </div>
  );
}
