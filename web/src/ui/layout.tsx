import { Link, Outlet } from "react-router";
import type { ReactNode } from "react";
import { useCallback, useEffect, useRef, useState } from "react";
import { AtSign, Clapperboard, Globe, Send, ShoppingCart } from "lucide-react";
import { useSession } from "@/auth/session";
import { Button, IconButton } from "@/ui/components";
import type { Shop } from "@/api/types";
import { listShops } from "@/api/endpoints";
import { usePrivateClient } from "@/routes/private/client";
import { ShopPickProvider, useShopPick } from "@/shop/ShopPickContext";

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

/**
 * Header shop search: suggests matching shops (max 3); selecting one goes through the same pick
 * path (confirm when the cart is non-empty).
 */
function ShopSearch(): ReactNode {
  const client = usePrivateClient();
  const { picked, requestPick } = useShopPick();
  const [q, setQ] = useState("");
  const [suggestions, setSuggestions] = useState<Shop[] | null>(null);

  const fetchIdRef = useRef(0);
  const fetchSuggest = useCallback(
    async (query: string): Promise<void> => {
      const fetchId = fetchIdRef.current + 1;
      fetchIdRef.current = fetchId;
      try {
        const res = await listShops(client, { q: query, limit: 3 });
        if (fetchIdRef.current !== fetchId) return;
        setSuggestions(res.shops.slice(0, 3));
      } catch {
        if (fetchIdRef.current !== fetchId) return;
        setSuggestions([]);
      }
    },
    [client],
  );

  useEffect(() => {
    const query = q.trim();
    if (!query) return undefined;
    const timer = setTimeout(() => {
      void fetchSuggest(query);
    }, 150);
    return (): void => {
      clearTimeout(timer);
      // A newer query (or unmount) owns the next response; drop this one.
      fetchIdRef.current += 1;
    };
  }, [fetchSuggest, q]);

  function select(shop: Shop): void {
    setQ("");
    setSuggestions(null);
    // Drop any in-flight suggestion response after the choice.
    fetchIdRef.current += 1;
    requestPick(shop);
  }

  return (
    <div data-testid="shop-search">
      <input
        aria-label="Поиск магазина"
        data-testid="shop-search-input"
        value={q}
        onChange={(e) => {
          const next = e.target.value;
          setQ(next);
          if (!next.trim()) setSuggestions(null);
        }}
        placeholder={picked ? picked.name : "Найти магазин"}
      />
      {suggestions !== null && suggestions.length > 0 ? (
        <ul data-testid="shop-suggest-list">
          {suggestions.map((shop) => (
            <li key={shop.id}>
              <button
                type="button"
                data-testid={`shop-suggest-${shop.id}`}
                onClick={() => select(shop)}
              >
                {shop.name} · {shop.address_line}
              </button>
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}

export function SiteLayout(): ReactNode {
  return (
    <ShopPickProvider>
      <SiteFrame />
    </ShopPickProvider>
  );
}

function SiteFrame(): ReactNode {
  const { cart, logout, profile, status } = useSession();
  const count = cart?.items.reduce((n, i) => n + i.qty, 0) ?? 0;
  return (
    <div data-testid="site-layout">
      <header>
        <Link to="/" data-testid="logo">
          Алкогусь
        </Link>
        <ShopSearch />
        <nav aria-label="Основная">
          <Link to="/" data-testid="nav-catalog">
            Каталог
          </Link>
          <Link to="/vibe" data-testid="nav-vibe">
            Вайб
          </Link>
          <Link
            to="/cart"
            data-testid="nav-cart"
            aria-label={count > 0 ? `Корзина, ${Math.min(count, 999)}` : "Корзина"}
            style={{ marginLeft: "auto" }}
          >
            <ShoppingCart size={20} aria-hidden="true" />
            {count > 0 ? <span data-testid="nav-cart-badge">{Math.min(count, 999)}</span> : null}
          </Link>
          {status === "guest" || status === "loading" ? (
            <Link to="/login" data-testid="nav-login">
              Войти
            </Link>
          ) : (
            <>
              <Link to="/profile" data-testid="nav-profile" aria-label="Мои данные">
                {profile?.avatar_url ? (
                  <img
                    src={profile.avatar_url}
                    alt=""
                    width={32}
                    height={32}
                    style={{ width: 32, height: 32, borderRadius: "50%", objectFit: "cover" }}
                  />
                ) : (
                  <img
                    src="/img/avatar-placeholder.svg"
                    alt="аватар"
                    width={32}
                    height={32}
                    style={{ width: 32, height: 32, borderRadius: "50%", objectFit: "cover" }}
                  />
                )}
              </Link>
              <Button variant="ghost" data-testid="nav-logout" onClick={() => void logout()}>
                Выйти
              </Button>
            </>
          )}
        </nav>
      </header>
      <main>
        <Outlet />
      </main>
      <footer data-testid="site-footer">
        <nav aria-label="Мы в соцсетях">
          {FOOTER_SOCIALS.map(({ name, label, Icon }) => (
            <IconButton key={name} label={label} data-testid={`footer-social-${name}`}>
              <Icon size={18} aria-hidden="true" />
            </IconButton>
          ))}
        </nav>
        <nav aria-label="Дополнительно">
          {FOOTER_LINKS.map(({ testid, label }) => (
            <Button key={testid} variant="ghost" data-testid={testid}>
              {label}
            </Button>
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
