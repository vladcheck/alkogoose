import { Link, Outlet } from "react-router";
import type { ReactNode } from "react";
import { useSession } from "../auth/session";

export function SiteLayout(): ReactNode {
  const { cart, status } = useSession();
  const count = cart?.items.reduce((n, i) => n + i.qty, 0) ?? 0;
  return (
    <div data-testid="site-layout">
      <header>
        <Link to="/" data-testid="logo">
          Алкогусь
        </Link>
        <nav aria-label="Основная">
          <Link to="/" data-testid="nav-catalog">
            Каталог
          </Link>
          <Link to="/vibe" data-testid="nav-vibe">
            Вайб
          </Link>
          <Link to="/cart" data-testid="nav-cart">
            Корзина{count > 0 ? ` (${count})` : ""}
          </Link>
          {status === "guest" || status === "loading" ? (
            <Link to="/me" data-testid="nav-me">
              Войти
            </Link>
          ) : (
            <>
              <Link to="/account" data-testid="nav-account">
                Аккаунт
              </Link>
              <Link to="/me" data-testid="nav-me">
                Профиль
              </Link>
              <Link to="/profile" data-testid="nav-profile">
                Мои данные
              </Link>
            </>
          )}
        </nav>
      </header>
      <main>
        <Outlet />
      </main>
      <footer>
        <small>Алкогусь · 18+</small>
      </footer>
    </div>
  );
}

export function AdminLayout(): ReactNode {
  return (
    <div data-testid="admin-layout">
      <nav aria-label="Админка">
        <Link to="/admin/users" data-testid="admin-nav-users">
          Пользователи
        </Link>
        <Link to="/admin/products" data-testid="admin-nav-products">
          Товары
        </Link>
        <Link to="/admin/orders" data-testid="admin-nav-orders">
          Заказы
        </Link>
      </nav>
      <Outlet />
    </div>
  );
}
