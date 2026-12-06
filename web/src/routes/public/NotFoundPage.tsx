import { Link } from "react-router";
import type { ReactNode } from "react";
import { WineOff } from "lucide-react";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies page-scoped not-found styles
import "./NotFoundPage.css";

export function NotFoundPage(): ReactNode {
  return (
    <section data-testid="not-found">
      <WineOff data-testid="not-found-icon" size={80} aria-hidden="true" />
      <h1>Страница не найдена</h1>
      <p>Такой полки в нашем погребе нет.</p>
      <Link to="/">На главную</Link>
    </section>
  );
}
