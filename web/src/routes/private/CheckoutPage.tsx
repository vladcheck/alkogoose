import { useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import { Link, Navigate, useNavigate } from "react-router";
import { createOrder, getCart, getOrder, payOrder, setCartShop } from "@/api/endpoints";
import { ApiError } from "@/api/client";
import type { Cart } from "@/api/types";
import { Banner, Button, PriceTag, Select, Skeleton } from "@/ui/components";
import "./CheckoutPage.css";
import { usePrivateClient, errorMessage } from "@/routes/private/client";
import { useShopPick } from "@/shop/ShopPickContext";
import type { DeadLine } from "@/routes/private/OrderPage";
import { extractStockConflict, extractSuggestedSlot } from "@/routes/private/OrderPage";
const SLOTS = ["10:00–12:00", "12:00–14:00", "14:00–16:00", "16:00–18:00", "18:00–20:00"];

async function sleep(ms: number): Promise<unknown> {
  const { promise, resolve } = Promise.withResolvers<unknown>();
  setTimeout(() => resolve(undefined), ms);
  return promise;
}
function namesList(conflict: { name: string }[]): string {
  return `Нет в наличии: ${conflict.map((d) => d.name).join(", ")}`;
}

/**
 * Pickup checkout: the order is always fulfilled at the picked shop, so the shop address renders
 * read-only and there is no address step on the order path — only the pickup window (slot) is
 * chosen.
 */
const PENDING_ORDER_KEY = "checkout:pending-order-id";

export function CheckoutPage(): ReactNode {
  const client = usePrivateClient();
  const navigate = useNavigate();
  const { picked, openPicker } = useShopPick();
  const [cart, setCart] = useState<Cart | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [slot, setSlot] = useState(SLOTS[0]);
  const [orderId, setOrderId] = useState<string | null>(() =>
    sessionStorage.getItem(PENDING_ORDER_KEY),
  );
  const [paymentUrl, setPaymentUrl] = useState<string | null>(null);
  const [paying, setPaying] = useState(false);
  const [busy, setBusy] = useState(false);
  const [cartChanged, setCartChanged] = useState(false);
  const [suggestedSlot, setSuggestedSlot] = useState<string | null>(null);
  const [payConflict, setPayConflict] = useState<DeadLine[] | null>(null);
  useEffect(() => {
    let alive = true;
    async function loadCart(): Promise<void> {
      try {
        const fresh = await getCart(client);
        if (!alive) return;
        setCart(fresh);
      } catch (e: unknown) {
        if (!alive) return;
        setError(errorMessage(e));
      } finally {
        if (alive) setLoading(false);
      }
    }
    void loadCart();
    return (): void => {
      alive = false;
    };
  }, [client]);
  // A reload (or nav-away-back) wipes mount-scoped orderId and would invite a
  // duplicate create. Recover the pending created order only when the mount
  // itself carries one (restored from storage below): if it is still payable,
  // point at it; otherwise drop the stale pointer so the form (with its own
  // guards) renders again. In-session creates skip this fetch — the pay block
  // is already showing.
  const initialOrderId = useRef(orderId);
  useEffect(() => {
    let alive = true;
    async function recover(id: string | null): Promise<void> {
      if (id === null) return;
      try {
        const o = await getOrder(client, id);
        if (!alive) return;
        if (o.status !== "created" && o.status !== "payment_pending") {
          sessionStorage.removeItem(PENDING_ORDER_KEY);
          setOrderId(null);
        }
      } catch {
        if (!alive) return;
        sessionStorage.removeItem(PENDING_ORDER_KEY);
        setOrderId(null);
      }
    }
    void recover(initialOrderId.current);
    return (): void => {
      alive = false;
    };
  }, [client]);

  if (loading) return <Skeleton />;
  if (!cart) return <Banner tone="error" message={error ?? "Неизвестная ошибка"} />;
  if (cart.items.length === 0) return <Navigate to="/cart" replace />;

  async function create(): Promise<void> {
    if (busy || cartChanged) return;
    if (!picked) {
      setError("Выберите магазин для самовывоза");
      return;
    }
    // A stale page can hold a cart bound to another shop: say so explicitly
    // instead of silently wiping it and failing later.
    const cartShopId = cart?.shop_id ?? "";
    if (cartShopId !== "" && cartShopId !== picked.id) {
      setError("Корзина принадлежит другому магазину — выберите его или очистите корзину");
      return;
    }
    setBusy(true);
    setError(null);
    setSuggestedSlot(null);
    try {
      // The order path carries no address: the snapshot comes from the
      // picked shop. Rebind first (unless already bound) so a stale
      // server cart cannot 422.
      if (cartShopId !== picked.id) await setCartShop(client, picked.id);
      const order = await createOrder(client, { slot });
      sessionStorage.setItem(PENDING_ORDER_KEY, order.id);
      setOrderId(order.id);
    } catch (e) {
      if (e instanceof ApiError && e.status === 409 && e.code === "slot_busy") {
        // One banner for one condition: the suggested-slot block carries the
        // recovery action, so the generic error banner stays out of the way.
        setSuggestedSlot(extractSuggestedSlot(e) ?? null);
        setError(null);
      } else {
        const conflict = extractStockConflict(e);
        if (conflict || (e instanceof ApiError && e.status === 422 && e.code === "unprocessable")) {
          setCartChanged(true);
          setError(conflict ? namesList(conflict) : "Наличие изменилось. Проверьте корзину.");
        } else {
          setError(errorMessage(e));
        }
      }
    } finally {
      setBusy(false);
    }
  }

  async function pay(): Promise<void> {
    if (!orderId) return;
    setPaying(true);
    setError(null);
    setPayConflict(null);
    try {
      const res = await payOrder(client, orderId, { provider: "stub" });
      setPaymentUrl(res.payment_url);
    } catch (e) {
      // Lost the race at pay time: name the dead lines and point at the
      // order — recreate lives there (see OrderPage).
      const conflict = extractStockConflict(e);
      if (conflict) setPayConflict(conflict);
      setError(conflict ? namesList(conflict) : errorMessage(e));
    } finally {
      setPaying(false);
    }
  }

  async function confirmPaid(): Promise<void> {
    if (!orderId) return;
    const pendingOrderId: string = orderId;
    setPaying(true);
    try {
      // Polls sequentially on purpose: each attempt depends on the previous
      // response (stop early once paid and navigate) and attempts are spaced
      // by a delay. Recursion keeps the attempts ordered without `await` in
      // a loop body.
      async function poll(attempt: number): Promise<boolean> {
        const o = await getOrder(client, pendingOrderId);
        if (o.status === "paid") {
          sessionStorage.removeItem(PENDING_ORDER_KEY);
          await navigate(`/orders/${pendingOrderId}`);
          return true;
        }
        if (attempt >= 2) return false;
        await sleep(1000);
        return poll(attempt + 1);
      }
      if (!(await poll(0))) setError("Оплата пока не подтверждена, попробуйте позже");
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setPaying(false);
    }
  }

  const lines = (
    <>
      {cart.items.map((i) => (
        <div key={i.product_id} className="checkout-line">
          <span>
            {i.card?.name ?? i.product_id} × {i.qty}
          </span>
          {i.card ? <PriceTag money={i.card.price} /> : null}
        </div>
      ))}
      <PriceTag money={cart.total} className="checkout-total" />
    </>
  );

  return (
    <div className="checkout-page">
      <h1 className="checkout-title">Оформление заказа</h1>
      {error ? <Banner tone="error" message={error} /> : null}
      {cartChanged ? <Link to="/cart">Вернуться в корзину</Link> : null}
      {suggestedSlot ? (
        <div data-testid="slot-busy-banner" role="alert">
          <p>Слот занят. Предлагаем: {suggestedSlot}</p>
          <Button
            type="button"
            variant="secondary"
            data-testid="use-suggested-slot"
            onClick={() => {
              setSlot(suggestedSlot);
              setSuggestedSlot(null);
              setError(null);
            }}
          >
            Использовать предложенный
          </Button>
        </div>
      ) : null}
      {!orderId ? (
        picked ? (
          <form
            data-testid="checkout-form"
            className="checkout-form"
            onSubmit={(e) => {
              e.preventDefault();
              void create();
            }}
          >
            <div className="checkout-address-row">
              <div className="checkout-address-field" data-testid="checkout-shop-address">
                <span>Самовывоз: {picked.name}</span>
                <span>{picked.address_line}</span>
              </div>
            </div>
            <div className="checkout-section">
              <Select
                label="Окно самовывоза"
                value={slot}
                onChange={(e) => setSlot(e.target.value)}
                options={SLOTS.map((s) => ({ value: s, label: s }))}
              />
            </div>
            <div data-testid="checkout-summary" className="checkout-section">
              {lines}
            </div>
            <Button
              type="submit"
              loading={busy}
              disabled={busy || cartChanged}
              className="checkout-submit"
            >
              Создать заказ
            </Button>
          </form>
        ) : (
          <div data-testid="checkout-pick-shop">
            <p>Выберите магазин для самовывоза.</p>
            <Button type="button" onClick={() => openPicker()}>
              Выбрать магазин
            </Button>
          </div>
        )
      ) : null}
      {orderId ? (
        <div data-testid="checkout-pay" className="order-summary">
          <div className="checkout-section">{lines}</div>
          <p className="checkout-order-number">
            Номер заказа: <span className="checkout-order-id">{orderId}</span>{" "}
            <Link to={`/orders/${orderId}`} data-testid="checkout-order-link">
              Перейти к заказу
            </Link>
          </p>
          <div className="checkout-pay-row">
            <Button loading={paying} onClick={() => void pay()} className="checkout-pay-button">
              Оплатить (stub)
            </Button>
            {paymentUrl ? (
              <Button
                disabled={paying}
                onClick={() => void confirmPaid()}
                className="checkout-pay-button"
              >
                Я оплатил
              </Button>
            ) : null}
          </div>
          {payConflict ? (
            <div data-testid="checkout-stock-conflict" role="alert">
              <p>Нет в наличии: {payConflict.map((d) => d.name).join(", ")}</p>
              <Link to={`/orders/${orderId}`} data-testid="checkout-conflict-order-link">
                Перейти к заказу — там можно создать его заново
              </Link>
            </div>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
