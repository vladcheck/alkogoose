import { Button } from "@/ui/components/Button";

import type { HTMLAttributes, ReactNode } from "react";
import type { TestId } from "@/ui/components/shared";

export function Pagination({
  page,
  pageSize,
  total,
  onChange,
  ...rest
}: {
  page: number;
  pageSize: number;
  total: number;
  onChange: (page: number) => void;
} & Omit<HTMLAttributes<HTMLDivElement>, "onChange"> &
  TestId): ReactNode {
  const { ["data-testid"]: testId, ...navRest } = rest;
  const pages = Math.max(1, Math.ceil(total / pageSize));
  return (
    <nav data-testid={testId ?? "pagination"} aria-label="Пагинация" {...navRest}>
      <span data-testid="pagination-info">
        {page} / {pages}
      </span>
      <Button
        variant="secondary"
        data-testid="pagination-prev"
        disabled={page <= 1}
        onClick={() => onChange(page - 1)}
      >
        Назад
      </Button>
      <Button
        variant="secondary"
        data-testid="pagination-next"
        disabled={page >= pages}
        onClick={() => onChange(page + 1)}
      >
        Вперёд
      </Button>
    </nav>
  );
}
