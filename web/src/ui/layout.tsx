import { Link, Outlet } from "react-router";
import type { ReactNode } from "react";
import { AtSign, Clapperboard, Globe, Send } from "lucide-react";
import { useSession } from "../auth/session";

const FOOTER_SOCIALS = [
  { name: "instagram", label: "Мы в Instagram (скоро)", Icon: AtSign },
  { name: "telegram", label: "Мы в Telegram (скоро)", Icon: Send },
  { name: "youtube", label: "Мы в YouTube (скоро)", Icon: Clapperboard },
  { name: "vk", label: "Мы во VK (скоро)", Icon: Globe },
] as const;

const FOOTER_LINKS = [
  { testid: "footer-link-terms", label: "Условия использования" },
  { testid: "footer-link-privacy", label: "Условия обработки персональных данных" },
  { testid: "footer-link-help", label: "Помощь" },
] as const;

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
      <footer data-testid="site-footer">
        <span data-testid="footer-brand">Алкогусь</span>
        <span data-tone="warning" data-testid="footer-age-badge">
          18+
        </span>
        <nav aria-label="Мы в соцсетях">
          {FOOTER_SOCIALS.map(({ name, label, Icon }) => (
            <button
              key={name}
              type="button"
              data-testid={`footer-social-${name}`}
              aria-label={label}
            >
              <Icon size={18} aria-hidden="true" />
            </button>
          ))}
        </nav>
        <nav aria-label="Дополнительно">
          {FOOTER_LINKS.map(({ testid, label }) => (
            <button key={testid} type="button" data-testid={testid}>
              {label}
            </button>
          ))}
        </nav>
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
