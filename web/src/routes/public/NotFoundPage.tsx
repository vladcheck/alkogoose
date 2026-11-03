import { Link } from "react-router";
import type { ReactNode } from "react";
import { Card } from "../../ui/components";

export function NotFoundPage(): ReactNode {
  return (
    <Card data-testid="not-found" data-wineband="true">
      <h1>Страница не найдена</h1>
      <p>Такой полки в нашем погребе нет.</p>
      <Link to="/">На главную</Link>
    </Card>
  );
}
