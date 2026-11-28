import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { Navigate, useNavigate } from "react-router";
import { addAddress, createOrder, getCart, getMe, getOrder, payOrder } from "@/api/endpoints";
import { ApiError } from "@/api/client";
import type { Address, Cart } from "@/api/types";
import { Banner, Button, PriceTag, Select, Skeleton } from "@/ui/components";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies page-scoped checkout styles
import "./CheckoutPage.css";
import { usePrivateClient, errorMessage } from "@/routes/private/client";

const SLOTS = ["10:00–12:00", "12:00–14:00", "14:00–16:00", "16:00–18:00", "18:00–20:00"];

async function sleep(ms: number): Promise<unknown> {
  const { promise, resolve } = Promise.withResolvers<unknown>();
  setTimeout(() => resolve(undefined), ms);
  return promise;
}

/**
 * Slot hint from a 409 `slot_busy` response (`detail.suggested_slot`). Reads one documented field
 * through a type guard instead of asserting.
 */
function extractSuggestedSlot(e: ApiError): string | undefined {
  const detail: unknown = e.detail;
  if (typeof detail !== "object" || detail === null) return undefined;
  if (!("suggested_slot" in detail)) return undefined;
  const slot: unknown = detail.suggested_slot;
  return typeof slot === "string" ? slot : undefined;
}

/** Saved addresses come from `GET /v1/me` (`MeAggregate.addresses`). */
export function CheckoutPage(): ReactNode {
  const client = usePrivateClient();
  const navigate = useNavigate();
  const [cart, setCart] = useState<Cart | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [addresses, setAddresses] = useState<Address[]>([]);
  const [addressId, setAddressId] = useState("");
  const [slot, setSlot] = useState(SLOTS[0]);
  const [showNew, setShowNew] = useState(false);
  const [label, setLabel] = useState("");
  const [line, setLine] = useState("");
  const [city, setCity] = useState("");
  const [postal, setPostal] = useState("");
  const [orderId, setOrderId] = useState<string | null>(null);
  const [paymentUrl, setPaymentUrl] = useState<string | null>(null);
  const [paying, setPaying] = useState(false);
  const [busy, setBusy] = useState(false);
  const [suggestedSlot, setSuggestedSlot] = useState<string | null>(null);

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
    async function loadAddresses(): Promise<void> {
      try {
        const me = await getMe(client);
        if (!alive) return;
        const saved = me.addresses;
        setAddresses(saved);
        setAddressId((prev) => prev || saved.find((a) => a.is_default)?.id || saved[0]?.id || "");
      } catch {
        // without saved addresses the user enters one manually
      }
    }
    void loadCart();
    void loadAddresses();
    return (): void => {
      alive = false;
    };
  }, [client]);

  if (loading) return <Skeleton />;
  if (!cart) return <Banner tone="error" message={error ?? "Неизвестная ошибка"} />;
  if (cart.items.length === 0) return <Navigate to="/cart" replace />;

  const selected = addresses.find((a) => a.id === addressId);

  async function addNewAddress(): Promise<void> {
    if (!label.trim() || !line.trim()) {
      setError("Заполните название и адрес");
      return;
    }
    setBusy(true);
    try {
      const created = await addAddress(client, {
        label: label.trim(),
        line: line.trim(),
        city: city.trim() || undefined,
        postal_code: postal.trim() || undefined,
      });
      setAddresses((prev) => {
        const next = [...prev, created];
        return next;
      });
      setAddressId(created.id);
      setShowNew(false);
      setLabel("");
      setLine("");
      setCity("");
      setPostal("");
      setError(null);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  async function create(): Promise<void> {
    const addressLine = selected?.line ?? line.trim();
    if (!addressLine) {
      setError("Выберите или добавьте адрес доставки");
      return;
    }
    setBusy(true);
    setError(null);
    setSuggestedSlot(null);
    try {
      const order = await createOrder(client, {
        address_line: addressLine,
        slot,
      });
      setOrderId(order.id);
    } catch (e) {
      if (e instanceof ApiError && e.status === 409 && e.code === "slot_busy") {
        setSuggestedSlot(extractSuggestedSlot(e) ?? null);
      }
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  async function pay(): Promise<void> {
    if (!orderId) return;
    setPaying(true);
    setError(null);
    try {
      const res = await payOrder(client, orderId, { provider: "stub" });
      setPaymentUrl(res.payment_url);
    } catch (e) {
      setError(errorMessage(e));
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
        <form
          data-testid="checkout-form"
          className="checkout-form"
          onSubmit={(e) => {
            e.preventDefault();
            void create();
          }}
        >
          <div className="checkout-address-row">
            <div className="checkout-address-field">
              {addresses.length > 0 ? (
                <Select
                  label="Адрес доставки"
                  value={addressId}
                  onChange={(e) => setAddressId(e.target.value)}
                  options={addresses.map((a) => ({
                    value: a.id,
                    label: `${a.label}: ${a.line}`,
                  }))}
                />
              ) : (
                <p>Добавьте адрес доставки.</p>
              )}
            </div>
            <Button
              type="button"
              variant="secondary"
              className="checkout-address-toggle"
              onClick={() => setShowNew((v) => !v)}
            >
              Новый адрес
            </Button>
          </div>
          {showNew ? (
            <div
              data-testid="checkout-new-address"
              className="checkout-section checkout-new-address"
            >
              <label>
                Название
                <input
                  aria-label="Название"
                  value={label}
                  onChange={(e) => setLabel(e.target.value)}
                />
              </label>
              <label>
                Адрес
                <input aria-label="Адрес" value={line} onChange={(e) => setLine(e.target.value)} />
              </label>
              <label>
                Город
                <input aria-label="Город" value={city} onChange={(e) => setCity(e.target.value)} />
              </label>
              <label>
                Индекс
                <input
                  aria-label="Индекс"
                  value={postal}
                  onChange={(e) => setPostal(e.target.value)}
                />
              </label>
              <Button type="button" loading={busy} onClick={() => void addNewAddress()}>
                Добавить адрес
              </Button>
            </div>
          ) : null}
          <div className="checkout-section">
            <Select
              label="Слот доставки"
              value={slot}
              onChange={(e) => setSlot(e.target.value)}
              options={SLOTS.map((s) => ({ value: s, label: s }))}
            />
          </div>
          <div data-testid="checkout-summary" className="checkout-section">
            {lines}
          </div>
          <Button type="submit" loading={busy} className="checkout-submit">
            Создать заказ
          </Button>
        </form>
      ) : null}
      {orderId ? (
        <div data-testid="checkout-pay" className="order-summary">
          <div className="checkout-section">{lines}</div>
          <p className="checkout-order-number">
            Номер заказа: <span className="checkout-order-id">{orderId}</span>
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
        </div>
      ) : null}
    </div>
  );
}
