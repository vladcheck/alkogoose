import { useCallback, useEffect, useState } from "react";
import type { ReactNode } from "react";
import { useNavigate, useParams } from "react-router";
import { ApiError } from "@/api/client";
import { isRecord } from "@/api/guards";
import { cancelOrder, getOrder, payOrder, recreateOrder } from "@/api/endpoints";
import type { OrderWithPayment } from "@/api/types";
import { Badge, Banner, Button, Modal, PriceTag, Skeleton, Table } from "@/ui/components";
import { formatMoney } from "@/ui/format";
import { usePrivateClient, errorMessage } from "@/routes/private/client";

const sleep = async (ms: number): Promise<unknown> => {
  const { promise, resolve } = Promise.withResolvers<unknown>();
  setTimeout(() => resolve(undefined), ms);
  return promise;
};
export interface DeadLine {
  product_id: string;
  name: string;
}

/**
 * Pull the dead lines out of a pay-time 409 stock conflict (`detail.lines` / `detail.items` carry
 * `{product_id, name}`, `detail.product_ids` carries bare ids). Returns null when the error is not
 * a stock conflict.
 */
export function extractStockConflict(e: unknown): DeadLine[] | null {
  if (!(e instanceof ApiError) || e.status !== 409) return null;
  if (!isRecord(e.detail)) return null;
  // ApiError keeps the whole body in `detail`; the lines live either
  // top-level or one `detail` nesting down.
  const body: Record<string, unknown> = isRecord(e.detail["detail"])
    ? e.detail["detail"]
    : e.detail;
  const rawLines: unknown =
    body["dead_lines"] ?? body["lines"] ?? body["items"] ?? body["product_ids"];
  if (!Array.isArray(rawLines)) return null;
  const out: DeadLine[] = [];
  for (const raw of rawLines) {
    const line: unknown = raw;
    if (typeof line === "string") {
      out.push({ product_id: line, name: line });
    } else if (isRecord(line) && typeof line["product_id"] === "string") {
      const name = typeof line["name"] === "string" ? line["name"] : line["product_id"];
      out.push({ product_id: line["product_id"], name });
    }
  }
  return out.length > 0 ? out : null;
}

/**
 * Pull the suggested slot out of a 409 `slot_busy` response (`detail.suggested_slot`). Returns
 * undefined when the error is not a slot conflict or carries no hint.
 */
export function extractSuggestedSlot(e: unknown): string | undefined {
  if (!(e instanceof ApiError) || e.status !== 409 || e.code !== "slot_busy") return undefined;
  const detail: unknown = e.detail;
  if (typeof detail !== "object" || detail === null) return undefined;
  if (!("suggested_slot" in detail)) return undefined;
  const slot: unknown = detail.suggested_slot;
  return typeof slot === "string" ? slot : undefined;
}
export function OrderPage(): ReactNode {
  const { id = "" } = useParams();
  const navigate = useNavigate();
  const client = usePrivateClient();
  const [order, setOrder] = useState<OrderWithPayment | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [confirmingCancel, setConfirmingCancel] = useState(false);
  const [busy, setBusy] = useState(false);
  const [paymentUrl, setPaymentUrl] = useState<string | null>(null);
  const [deadLines, setDeadLines] = useState<DeadLine[] | null>(null);
  const [unpayable, setUnpayable] = useState(false);
  const [recreateSlot, setRecreateSlot] = useState<string | null>(null);

  const load = useCallback(
    async (orderId: string): Promise<void> => {
      // Per-order UI state must not leak across orders: recreate navigates to
      // a fresh order reusing this component, and stale unpayable would hide
      // its pay button.
      setUnpayable(false);
      setDeadLines(null);
      setRecreateSlot(null);
      setPaymentUrl(null);
      setError(null);
      try {
        const fresh = await getOrder(client, orderId);
        setOrder(fresh);
        // A reload can land directly on an unpayable order (the race was lost
        // in another session/tab): surface the conflict block + recreate even
        // though no local dead lines were captured.
        if (fresh.status === "unpayable") setUnpayable(true);
      } catch (e) {
        setError(errorMessage(e));
      }
    },
    [client],
  );

  useEffect(() => {
    // Effect-local task so the fetch stays off the effect's synchronous path
    // (react/set-state-in-effect); load() still runs in the same tick.
    async function run(): Promise<void> {
      await load(id);
    }
    void run();
  }, [id, load]);

  async function pay(): Promise<void> {
    setBusy(true);
    setError(null);
    try {
      const res = await payOrder(client, id, { provider: "stub" });
      setPaymentUrl(res.payment_url);
    } catch (e) {
      const conflict = extractStockConflict(e);
      if (conflict) {
        // Lost the race: name the dead lines instead of a generic error and
        // mark the order unpayable.
        setDeadLines(conflict);
        setUnpayable(true);
      } else {
        setError(errorMessage(e));
      }
    } finally {
      setBusy(false);
    }
  }

  async function confirmPaid(): Promise<void> {
    setBusy(true);
    try {
      // Polls sequentially on purpose: each attempt depends on the previous
      // response (stop early once paid) and attempts are spaced by a delay.
      // Recursion keeps the attempts ordered without `await` in a loop body.
      async function poll(attempt: number): Promise<boolean> {
        const fresh = await getOrder(client, id);
        if (fresh.status === "paid") {
          setOrder(fresh);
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
      setBusy(false);
    }
  }

  async function cancel(): Promise<void> {
    setBusy(true);
    try {
      const cancelled = await cancelOrder(client, id);
      setOrder((prev) => (prev ? { ...prev, status: cancelled.status } : prev));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
      setConfirmingCancel(false);
    }
  }
  /**
   * One-tap recreate: the backend rebuilds a fresh order from the current cart minus the dead
   * lines, keeping the same slot.
   */
  async function recreate(): Promise<void> {
    if (!order) return;
    setBusy(true);
    setError(null);
    setRecreateSlot(null);
    try {
      const fresh = await recreateOrder(client, id, { slot: order.slot });
      await navigate(`/orders/${fresh.id}`);
    } catch (e) {
      // Same conflict surface as the create path: a lost race at recreate
      // names the dead lines or offers the suggested slot instead of a flat
      // generic banner.
      const conflict = extractStockConflict(e);
      const suggested = extractSuggestedSlot(e);
      if (conflict) {
        setDeadLines(conflict);
        setError(null);
      } else if (suggested) {
        setRecreateSlot(suggested);
        setError(null);
      } else {
        setError(errorMessage(e));
      }
    } finally {
      setBusy(false);
    }
  }

  if (!order && !error) return <Skeleton />;
  if (error && !order) return <Banner tone="error" message={error} onRetry={() => void load(id)} />;
  if (!order) return null;

  const payable = order.status === "created" || order.status === "payment_pending";

  return (
    <div data-testid="order-detail">
      <h1>Заказ #{order.id.slice(0, 8)}</h1>
      {error ? <Banner tone="error" message={error} /> : null}
      <Badge tone={order.status === "paid" ? "success" : "info"}>{order.status}</Badge>
      <p>
        Адрес: {order.address_line} · Слот: {order.slot}
      </p>
      <Table
        columns={[
          { key: "name", header: "Товар", render: (r) => r.name },
          {
            key: "qty",
            header: "Кол-во",
            numeric: true,
            render: (r) => String(r.qty),
          },
          {
            key: "price",
            header: "Цена",
            numeric: true,
            render: (r) => formatMoney(r.price),
          },
        ]}
        rows={order.items.map((i) => ({ ...i, id: i.product_id }))}
      />
      <div>
        Итого: <PriceTag money={order.total} />
      </div>
      <p>
        Оплата: {order.payment.provider} · {order.payment.status}
      </p>
      {payable && !unpayable ? (
        <>
          <Button data-testid="order-pay" loading={busy} onClick={() => void pay()}>
            Оплатить
          </Button>
          {paymentUrl ? (
            <a href={paymentUrl} target="_blank" rel="noreferrer">
              {paymentUrl}
            </a>
          ) : null}
          {paymentUrl ? (
            <Button disabled={busy} onClick={() => void confirmPaid()}>
              Я оплатил
            </Button>
          ) : null}
          <Button
            data-testid="order-cancel"
            variant="danger"
            disabled={busy}
            onClick={() => setConfirmingCancel(true)}
          >
            Отменить заказ
          </Button>
          {confirmingCancel ? (
            <Modal title="Отменить заказ?" onClose={() => setConfirmingCancel(false)}>
              <p>Заказ будет отменён. Продолжить?</p>
              <Button variant="danger" loading={busy} onClick={() => void cancel()}>
                Подтвердить
              </Button>
              <Button variant="ghost" onClick={() => setConfirmingCancel(false)}>
                Назад
              </Button>
            </Modal>
          ) : null}
        </>
      ) : null}
      {unpayable || order.status === "unpayable" ? (
        <div data-testid="stock-conflict" role="alert">
          {deadLines && deadLines.length > 0 ? (
            <>
              <p>Заказ не может быть оплачен: этих позиций больше нет в наличии:</p>
              <ul>
                {deadLines.map((d) => (
                  <li key={d.product_id} data-testid={`dead-line-${d.product_id}`}>
                    {d.name}
                  </li>
                ))}
              </ul>
            </>
          ) : (
            <p>Заказ не может быть оплачен: части позиций нет в наличии.</p>
          )}
          <Button data-testid="order-recreate" loading={busy} onClick={() => void recreate()}>
            Создать заказ заново без недоступных
          </Button>
          {recreateSlot ? (
            <div data-testid="recreate-slot-busy" role="alert">
              <p>Слот занят. Предлагаем: {recreateSlot}</p>
            </div>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
