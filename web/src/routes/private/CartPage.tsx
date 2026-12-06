import { useCallback, useEffect, useState } from "react";
import type { ReactNode } from "react";
import { Link, useNavigate } from "react-router";
import { ApiError } from "@/api/client";
import { clearCart, getCart, putCart, revalidateCart } from "@/api/endpoints";
import type { Cart, CartLineChange } from "@/api/types";
import { Banner, Button, Empty, IconButton, Modal, PriceTag, Skeleton } from "@/ui/components";
import { usePrivateClient, errorMessage } from "@/routes/private/client";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies page-scoped cart styles
import "./CartPage.css";

export function CartPage(): ReactNode {
  const client = usePrivateClient();
  const navigate = useNavigate();
  const [cart, setCart] = useState<Cart | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [preview, setPreview] = useState<CartLineChange[] | null>(null);
  const [previewNames, setPreviewNames] = useState<Record<string, string>>({});

  const load = useCallback(async (): Promise<void> => {
    setError(null);
    try {
      // Every cart-page visit revalidates the cart against current stock.
      const res = await revalidateCart(client);
      setCart(res.cart);
      if (res.changes.length > 0) {
        setPreview(res.changes);
        // The backend names nothing; label preview lines from the fresh
        // cart's card names (dropped lines are gone — they fall back to id).
        const names: Record<string, string> = {};
        for (const item of res.cart.items) {
          if (item.card?.name) names[item.product_id] = item.card.name;
        }
        setPreviewNames(names);
      }
    } catch (e) {
      // Backends without the endpoint fall back to a plain cart load.
      if (e instanceof ApiError && (e.status === 404 || e.status === 405)) {
        try {
          setCart(await getCart(client));
        } catch (fallback) {
          setError(errorMessage(fallback));
        }
        return;
      }
      setError(errorMessage(e));
    }
  }, [client]);

  useEffect(() => {
    // Effect-local task so the fetch stays off the effect's synchronous path
    // (react/set-state-in-effect); load() still runs in the same tick.
    async function run(): Promise<void> {
      await load();
    }
    void run();
  }, [load]);

  async function putItems(items: { product_id: string; qty: number }[]): Promise<void> {
    setBusy(true);
    try {
      setCart(await putCart(client, { items }));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  function changeQty(productId: string, delta: number): void {
    if (!cart) return;
    // Decrement at qty 1 stays at 1: removal is removeLine's explicit job (R1 C11).
    const items = cart.items.map((i) => ({
      product_id: i.product_id,
      qty: Math.max(1, i.qty + (i.product_id === productId ? delta : 0)),
    }));
    void putItems(items);
  }

  function removeLine(productId: string): void {
    if (!cart) return;
    void putItems(
      cart.items
        .filter((i) => i.product_id !== productId)
        .map((i) => ({ product_id: i.product_id, qty: i.qty })),
    );
  }

  async function clear(): Promise<void> {
    setBusy(true);
    try {
      setCart(await clearCart(client));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
      setConfirming(false);
    }
  }

  if (!cart && !error) return <Skeleton />;
  if (error && !cart) return <Banner tone="error" message={error} onRetry={() => void load()} />;

  const items = cart?.items ?? [];
  const empty = items.length === 0;

  return (
    <div data-testid="cart-page">
      <h1>Корзина</h1>
      {error ? <Banner tone="error" message={error} /> : null}
      {empty ? (
        <Empty text="Корзина пуста" cta="В каталог" onCta={() => void navigate("/")} />
      ) : null}
      <div data-testid="cart-lines">
        {items.map((i) => {
          const name = i.card?.name ?? i.product_id;
          const price = i.card?.price;
          const lineTotal = price
            ? {
                amount_minor: price.amount_minor * i.qty,
                currency: price.currency,
              }
            : null;
          return (
            <div key={i.product_id} data-testid={`cart-line-${i.product_id}`}>
              {i.card?.photo_url ? (
                <img src={i.card.photo_url} alt={name} width={80} height={80} />
              ) : null}
              <span data-testid={`cart-name-${i.product_id}`}>{name}</span>
              {price ? <PriceTag money={price} /> : null}
              <div data-testid={`cart-stepper-${i.product_id}`}>
                <IconButton
                  label={`Уменьшить ${name}`}
                  data-testid={`cart-decr-${i.product_id}`}
                  disabled={busy || i.qty <= 1}
                  onClick={() => changeQty(i.product_id, -1)}
                >
                  <span aria-hidden="true">−</span>
                </IconButton>
                <span data-testid={`cart-qty-${i.product_id}`}>{i.qty}</span>
                <IconButton
                  label={`Увеличить ${name}`}
                  data-testid={`cart-incr-${i.product_id}`}
                  disabled={busy}
                  onClick={() => changeQty(i.product_id, 1)}
                >
                  <span aria-hidden="true">+</span>
                </IconButton>
              </div>
              {lineTotal ? <PriceTag money={lineTotal} /> : null}
              <Button
                variant="ghost"
                aria-label={`Удалить ${name}`}
                disabled={busy}
                onClick={() => removeLine(i.product_id)}
              >
                Удалить
              </Button>
            </div>
          );
        })}
      </div>
      <div data-testid="cart-summary">
        <div data-testid="cart-total">{cart ? <PriceTag money={cart.total} /> : null}</div>
        {empty ? (
          <p>Добавьте товары, чтобы оформить заказ.</p>
        ) : (
          <div data-testid="cart-actions">
            <Button
              data-testid="cart-clear"
              variant="danger"
              disabled={busy}
              onClick={() => setConfirming(true)}
            >
              Очистить
            </Button>
            <Link to="/checkout" data-testid="cart-checkout">
              К оформлению
            </Link>
          </div>
        )}
      </div>
      {confirming ? (
        <Modal title="Очистить корзину?" onClose={() => setConfirming(false)}>
          <p>Все товары будут удалены из корзины.</p>
          <Button variant="danger" loading={busy} onClick={() => void clear()}>
            Подтвердить
          </Button>
          <Button variant="ghost" onClick={() => setConfirming(false)}>
            Отмена
          </Button>
        </Modal>
      ) : null}
      {preview ? (
        <Modal title="Корзина обновлена" onClose={() => setPreview(null)}>
          <div data-testid="cart-sync-preview">
            <p>Наличие изменилось, показали что стало:</p>
            <ul>
              {preview.map((c) => {
                const label = previewNames[c.product_id] ?? c.product_id;
                return c.reason === "dropped" ? (
                  <li key={c.product_id} data-testid={`sync-dropped-${c.product_id}`}>
                    {label}: убран (больше нет в продаже, действий не нужно)
                  </li>
                ) : (
                  <li key={c.product_id} data-testid={`sync-line-${c.product_id}`}>
                    {label}: {c.old_qty} → {c.new_qty}
                  </li>
                );
              })}
            </ul>
            <Button data-testid="cart-sync-ok" onClick={() => setPreview(null)}>
              Понятно
            </Button>
          </div>
        </Modal>
      ) : null}
    </div>
  );
}
