import { useState } from "react";
import type { ReactNode } from "react";
import { createClient } from "@/api/client";
import { friendlyError } from "@/api/errors";
import type { ApiClient } from "@/api/client";
import { adminRefund, adminSetOrderStatus } from "@/api/endpoints";
import type { Order, OrderStatus, Payment } from "@/api/types";
import { getTestClient } from "@/auth/session";
import { loadTokens, saveTokens } from "@/auth/storage";
import { useToast } from "@/ui/components";
import { Banner } from "@/ui/components";
import { Button } from "@/ui/components";
import { Modal } from "@/ui/components";
import { Select } from "@/ui/components";
import { TextInput } from "@/ui/components";

function client(): ApiClient {
  return (
    getTestClient() ??
    createClient({
      baseUrl: import.meta.env["VITE_API_BASE"] ?? "/v1",
      getAccess: () => loadTokens()?.access_token ?? null,
      getRefresh: () => loadTokens()?.refresh_token ?? null,
      onRefreshed: (t) => saveTokens(t),
    })
  );
}

function apiMessage(err: unknown): string {
  return friendlyError(err);
}

const STATUSES: OrderStatus[] = [
  "created",
  "payment_pending",
  "paid",
  "delivering",
  "delivered",
  "cancelled",
];

function isOrderStatus(value: string): value is OrderStatus {
  return STATUSES.some((s) => s === value);
}

export function AdminOrdersPage(): ReactNode {
  const [orderId, setOrderId] = useState("");
  const [status, setStatus] = useState<OrderStatus>("created");
  const [refundAmount, setRefundAmount] = useState("");
  const [orderResult, setOrderResult] = useState<Order | null>(null);
  const [refundResult, setRefundResult] = useState<Payment | null>(null);
  const [error, setError] = useState("");
  const [statusBusy, setStatusBusy] = useState(false);
  const [refundBusy, setRefundBusy] = useState(false);
  const [refundConfirm, setRefundConfirm] = useState(false);
  const { push } = useToast();

  async function submitStatus(): Promise<void> {
    if (!orderId.trim()) {
      setError("введите id заказа");
      return;
    }
    setError("");
    setStatusBusy(true);
    try {
      const updated = await adminSetOrderStatus(client(), orderId.trim(), {
        status,
      });
      setOrderResult(updated);
    } catch (e) {
      setError(apiMessage(e));
    } finally {
      setStatusBusy(false);
    }
  }

  async function submitRefund(): Promise<void> {
    if (!orderId.trim()) {
      setError("введите id заказа");
      return;
    }
    const raw = refundAmount.trim();
    if (raw !== "" && !/^\d+$/.test(raw)) {
      setError(
        "Введите корректную сумму в копейках (целое число) или оставьте пусто для полного возврата",
      );
      return;
    }
    setError("");
    setRefundBusy(true);
    try {
      const amount = raw === "" ? undefined : Number(raw);
      const payment = await adminRefund(
        client(),
        orderId.trim(),
        amount === undefined ? undefined : { amount_minor: amount },
      );
      setRefundResult(payment);
      setRefundConfirm(false);
      setRefundAmount("");
    } catch (e) {
      setError(apiMessage(e));
    } finally {
      setRefundBusy(false);
    }
  }

  return (
    <div data-testid="admin-order-lookup">
      <h1>Заказы</h1>
      <p>введите id заказа</p>
      <TextInput
        label="ID заказа"
        data-testid="order-id-input"
        value={orderId}
        onChange={(e) => {
          setOrderId(e.target.value);
          setRefundAmount("");
        }}
      />
      <Select
        label="Статус"
        data-testid="status-select"
        value={status}
        onChange={(e) => {
          const next = e.target.value;
          if (isOrderStatus(next)) setStatus(next);
        }}
        options={STATUSES.map((s) => ({ value: s, label: s }))}
      />
      <Button data-testid="status-submit" loading={statusBusy} onClick={() => void submitStatus()}>
        Обновить статус
      </Button>
      <form data-testid="refund-form" onSubmit={(e) => e.preventDefault()}>
        <TextInput
          label="Сумма возврата (копейки, пусто = полный)"
          data-testid="refund-amount"
          value={refundAmount}
          inputMode="numeric"
          onChange={(e) => setRefundAmount(e.target.value)}
        />
        <Button
          variant="danger"
          data-testid="refund-submit"
          onClick={() => {
            if (!orderId.trim()) {
              setError("введите id заказа");
              return;
            }
            if (refundAmount.trim() !== "" && !/^\d+$/.test(refundAmount.trim())) {
              setError(
                "Введите корректную сумму в копейках (целое число) или оставьте пусто для полного возврата",
              );
              return;
            }
            setError("");
            setRefundConfirm(true);
          }}
        >
          Вернуть деньги
        </Button>
      </form>
      {error ? <Banner tone="error" message={error} data-testid="admin-orders-error" /> : null}
      {orderResult ? (
        <div data-testid="order-result">
          <p>
            Заказ {orderResult.id}: {orderResult.status}
          </p>
          <Button variant="ghost" onClick={() => push(`Заказ ${orderResult.id}`)}>
            Скопировать
          </Button>
        </div>
      ) : null}
      {refundResult ? (
        <div data-testid="refund-result">
          <p>
            Возврат {refundResult.id}: {refundResult.status}
          </p>
        </div>
      ) : null}
      {refundConfirm ? (
        <Modal title="Подтверждение возврата" onClose={() => setRefundConfirm(false)}>
          <p>
            Вернуть деньги по заказу {orderId || "—"}
            {refundAmount.trim() ? ` (${refundAmount})` : " (полный возврат)"}?
          </p>
          <Button
            variant="danger"
            data-testid="refund-confirm"
            loading={refundBusy}
            onClick={() => void submitRefund()}
          >
            Подтвердить возврат
          </Button>
          <Button variant="ghost" onClick={() => setRefundConfirm(false)}>
            Отмена
          </Button>
        </Modal>
      ) : null}
    </div>
  );
}
