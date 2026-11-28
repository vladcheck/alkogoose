import type { ReactNode, TableHTMLAttributes } from "react";
import type { TestId } from "@/ui/components/shared";

export interface Column<T> {
  key: string;
  header: string;
  render: (row: T) => ReactNode;
  numeric?: boolean;
}

export function Table<T extends { id: string }>({
  columns,
  rows,
  caption,
  ...rest
}: {
  columns: Column<T>[];
  rows: T[];
  caption?: string;
} & TableHTMLAttributes<HTMLTableElement> &
  TestId): ReactNode {
  const { ["data-testid"]: testId, ...tableRest } = rest;
  return (
    <table data-testid={testId ?? "table"} {...tableRest}>
      {caption ? <caption>{caption}</caption> : null}
      <thead>
        <tr>
          {columns.map((c) => (
            <th key={c.key} data-numeric={c.numeric || undefined}>
              {c.header}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map((row) => (
          <tr key={row.id}>
            {columns.map((c) => (
              <td key={c.key} data-numeric={c.numeric || undefined}>
                {c.render(row)}
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  );
}
