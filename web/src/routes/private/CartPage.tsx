import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { Link, useNavigate } from "react-router";
import { clearCart, getCart, putCart } from "../../api/endpoints";
import type { Cart } from "../../api/types";
import { Banner, Button, Empty, IconButton, Modal, PriceTag, Skeleton } from "../../ui/components";
import { usePrivateClient, errorMessage } from "./client";

export function CartPage(): ReactNode {
  const client = usePrivateClient();
  const navigate = useNavigate();
  const [cart, setCart] = useState<Cart | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);

  async function load(): Promise<void> {
    setError(null);
    try {
      setCart(await getCart(client));
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  useEffect(() => {
    void load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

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
    const items = cart.items
      .map((i) => ({
        product_id: i.product_id,
        qty: i.qty + (i.product_id === productId ? delta : 0),
      }))
      .filter((i) => i.qty >= 1);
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
    <div>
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
              {i.card?.photo_url ? <img src={i.card.photo_url} alt={name} width={64} /> : null}
              <span>{name}</span>
              {price ? <PriceTag money={price} /> : null}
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
      <div data-testid="cart-total">{cart ? <PriceTag money={cart.total} /> : null}</div>
      {!empty ? (
        <Button
          data-testid="cart-clear"
          variant="danger"
          disabled={busy}
          onClick={() => setConfirming(true)}
        >
          Очистить
        </Button>
      ) : null}
      {empty ? (
        <p>Добавьте товары, чтобы оформить заказ.</p>
      ) : (
        <Link to="/checkout" data-testid="cart-checkout">
          К оформлению
        </Link>
      )}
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
    </div>
  );
}
