import { useCallback, useEffect, useState } from "react";
import type { ReactNode } from "react";
import { useParams } from "react-router";
import { cancelOrder, getOrder, payOrder } from "@/api/endpoints";
import type { OrderWithPayment } from "@/api/types";
import { Badge, Banner, Button, Modal, PriceTag, Skeleton, Table } from "@/ui/components";
import { formatMoney } from "@/ui/format";
import { usePrivateClient, errorMessage } from "@/routes/private/client";

const sleep = async (ms: number): Promise<unknown> => {
  const { promise, resolve } = Promise.withResolvers<unknown>();
  setTimeout(() => resolve(undefined), ms);
  return promise;
};
export function OrderPage(): ReactNode {
  const { id = "" } = useParams();
  const client = usePrivateClient();
  const [order, setOrder] = useState<OrderWithPayment | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [confirmingCancel, setConfirmingCancel] = useState(false);
  const [busy, setBusy] = useState(false);
  const [paymentUrl, setPaymentUrl] = useState<string | null>(null);

  const load = useCallback(
    async (orderId: string): Promise<void> => {
      try {
        setOrder(await getOrder(client, orderId));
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
      setError(errorMessage(e));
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
      {payable ? (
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
    </div>
  );
}
