import type { HTMLAttributes, ReactNode } from "react";
import type { TestId } from "@/ui/components/shared";

export function Skeleton({ ...rest }: HTMLAttributes<HTMLDivElement> & TestId): ReactNode {
  const { ["data-testid"]: testId, ...divRest } = rest;
  return (
    <div data-testid={testId ?? "skeleton"} aria-busy="true" aria-label="Загрузка" {...divRest} />
  );
}
