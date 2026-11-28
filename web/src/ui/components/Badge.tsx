import type { HTMLAttributes, ReactNode } from "react";
import type { TestId } from "@/ui/components/shared";

export function Badge({
  tone = "info",
  children,
  ...rest
}: {
  tone?: "info" | "success" | "warning" | "error";
  children: ReactNode;
} & HTMLAttributes<HTMLSpanElement> &
  TestId): ReactNode {
  const { ["data-testid"]: testId, ...spanRest } = rest;
  return (
    <span data-testid={testId ?? "badge"} data-tone={tone} {...spanRest}>
      {children}
    </span>
  );
}
