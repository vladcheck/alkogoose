import type { HTMLAttributes, ReactNode } from "react";
import { formatMoney } from "@/ui/format";
import type { Money } from "@/api/types";
import type { TestId } from "@/ui/components/shared";

export function PriceTag({
  money,
  ...rest
}: { money: Money } & HTMLAttributes<HTMLSpanElement> & TestId): ReactNode {
  const { ["data-testid"]: testId, ...spanRest } = rest;
  return (
    <span data-testid={testId ?? "price-tag"} {...spanRest}>
      {formatMoney(money)}
    </span>
  );
}
