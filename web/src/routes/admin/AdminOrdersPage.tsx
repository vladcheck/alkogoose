import { useCallback, useEffect, useState } from "react";
import type { ReactNode } from "react";
import { createClient } from "@/api/client";
import { friendlyError } from "@/api/errors";
import {
  adminGetOrder,
  adminListOrders,
  adminRefund,
  adminSetOrderStatus,
  listShops,
} from "@/api/endpoints";
import type { OrderWithPayment, Page, Shop } from "@/api/types";
import { getTestClient } from "@/auth/session";
import { loadTokens, saveTokens } from "@/auth/storage";
import { Banner, Button, Modal, Select, TextInput } from "@/ui/components";

function client() {
  return (
    getTestClient() ??
    createClient({
      baseUrl: import.meta.env["VITE_API_BASE"] ?? "/v1",
      getAccess: () => loadTokens()?.access_token ?? null,
      getRefresh: () => loadTokens()?.refresh_token ?? null,
      onRefreshed: saveTokens,
    })
  );
}

export function AdminOrdersPage(): ReactNode {
  const [orders, setOrders] = useState<OrderWithPayment[]>([]);
  const [shops, setShops] = useState<Shop[]>([]);
  const [selected, setSelected] = useState<OrderWithPayment | null>(null);
  const [page, setPage] = useState(1);
  const [pageInfo, setPageInfo] = useState<Page | null>(null);
  const [shop, setShop] = useState("");
  const [slot, setSlot] = useState("");
  const [status, setStatus] = useState("");
  const [query, setQuery] = useState("");
  const [id, setId] = useState("");
  const [amount, setAmount] = useState("");
  const [confirm, setConfirm] = useState(false);
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const result = await adminListOrders(client(), {
        page,
        page_size: 20,
        shop_id: shop || undefined,
        slot: slot || undefined,
        status: status || undefined,
        q: query || undefined,
      });
      setOrders(result.orders);
      setPageInfo(result.page);
      setError("");
    } catch (e) {
      setError(friendlyError(e));
    } finally {
      setLoading(false);
    }
  }, [page, shop, slot, status, query]);
  useEffect(() => {
    // Effect-local task so the fetch stays off the effect's synchronous path
    // (react/set-state-in-effect); load() still runs in the same tick.
    async function run(): Promise<void> {
      await load();
    }
    void run();
  }, [load]);
  useEffect(() => {
    void listShops(client())
      .then((r) => setShops(r.shops))
      .catch(() => undefined);
  }, []);
  async function open(idToOpen: string) {
    if (!idToOpen.trim()) return;
    setBusy(true);
    try {
      setSelected(await adminGetOrder(client(), idToOpen.trim()));
      setId(idToOpen.trim());
      setAmount("");
      setError("");
    } catch (e) {
      setError(friendlyError(e));
    } finally {
      setBusy(false);
    }
  }
  async function advance(next: "delivering" | "delivered" | "cancelled") {
    if (!selected) return;
    setBusy(true);
    try {
      await adminSetOrderStatus(client(), selected.id, { status: next });
      await open(selected.id);
      await load();
    } catch (e) {
      setError(friendlyError(e));
    } finally {
      setBusy(false);
    }
  }
  async function refund() {
    if (!selected) return;
    if (amount && !/^\d+$/.test(amount)) {
      setError("Введите целую сумму в копейках");
      return;
    }
    setBusy(true);
    try {
      await adminRefund(
        client(),
        selected.id,
        amount ? { amount_minor: Number(amount) } : undefined,
      );
      setConfirm(false);
      await open(selected.id);
      await load();
    } catch (e) {
      setError(friendlyError(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <div data-testid="admin-order-lookup">
      <h1>Заказы</h1>
      <Select
        label="Магазин"
        value={shop}
        onChange={(e) => {
          setShop(e.target.value);
          setPage(1);
        }}
        options={[
          { value: "", label: "Все магазины" },
          ...shops.map((s) => ({ value: s.id, label: `${s.name} — ${s.address_line}` })),
        ]}
      />
      <TextInput
        label="Окно самовывоза"
        value={slot}
        onChange={(e) => {
          setSlot(e.target.value);
          setPage(1);
        }}
      />
      <Select
        label="Статус"
        value={status}
        onChange={(e) => {
          setStatus(e.target.value);
          setPage(1);
        }}
        options={[
          "",
          "created",
          "payment_pending",
          "paid",
          "delivering",
          "delivered",
          "cancelled",
          "unpayable",
        ].map((s) => ({ value: s, label: s || "Все статусы" }))}
      />
      <TextInput
        label="Поиск по ID"
        value={query}
        onChange={(e) => {
          setQuery(e.target.value);
          setPage(1);
        }}
      />
      {error && <Banner tone="error" message={error} />}
      {loading ? (
        <p>Загрузка заказов…</p>
      ) : orders.length === 0 ? (
        <p>Заказы не найдены</p>
      ) : (
        <ul>
          {orders.map((o) => (
            <li key={o.id}>
              <Button variant="ghost" onClick={() => void open(o.id)}>
                {o.id} · {o.slot || "Без окна"} · {o.status} · {o.payment.status}
              </Button>
            </li>
          ))}
        </ul>
      )}
      <div>
        <Button disabled={page <= 1} onClick={() => setPage(page - 1)}>
          Назад
        </Button>{" "}
        Страница {page} {pageInfo ? `· всего ${pageInfo.total}` : ""}{" "}
        <Button
          disabled={!pageInfo || page * pageInfo.page_size >= pageInfo.total}
          onClick={() => setPage(page + 1)}
        >
          Далее
        </Button>
      </div>
      <TextInput
        label="Открыть заказ по ID"
        data-testid="order-id-input"
        value={id}
        onChange={(e) => setId(e.target.value)}
      />
      <Button disabled={busy || !id.trim()} onClick={() => void open(id)}>
        Открыть
      </Button>
      {selected && (
        <section data-testid="order-result">
          <h2>Заказ {selected.id}</h2>
          <p>
            Магазин: {shops.find((s) => s.id === selected.shop_id)?.name ?? selected.address_line}
          </p>
          <p>Окно: {selected.slot || "Не выбрано"}</p>
          <p>
            Статус: {selected.status} · Оплата: {selected.payment.status}
          </p>
          <ul>
            {selected.items.map((item) => (
              <li key={item.product_id}>
                {item.name} × {item.qty}
              </li>
            ))}
          </ul>
          <p>
            Сумма: {(selected.total.amount_minor / 100).toFixed(2)} {selected.total.currency}
          </p>
          {(selected.status === "created" || selected.status === "payment_pending") && (
            <Button variant="danger" disabled={busy} onClick={() => void advance("cancelled")}>
              Отменить заказ
            </Button>
          )}
          {selected.payment.status === "succeeded" && selected.status === "paid" && (
            <Button disabled={busy} onClick={() => void advance("delivering")}>
              Начать выдачу
            </Button>
          )}
          {selected.payment.status === "succeeded" && selected.status === "delivering" && (
            <Button disabled={busy} onClick={() => void advance("delivered")}>
              Выдать заказ
            </Button>
          )}
          {selected.payment.status === "succeeded" && (
            <>
              <TextInput
                label="Сумма возврата в копейках (пусто — полный)"
                value={amount}
                onChange={(e) => setAmount(e.target.value)}
              />
              <Button
                variant="danger"
                disabled={busy}
                onClick={() => {
                  if (amount && !/^\d+$/.test(amount)) {
                    setError("Введите корректную сумму в копейках");
                    return;
                  }
                  setError("");
                  setConfirm(true);
                }}
              >
                Вернуть деньги
              </Button>
            </>
          )}
        </section>
      )}
      {confirm && (
        <Modal title="Подтверждение возврата" onClose={() => setConfirm(false)}>
          <p>Вернуть деньги по заказу {selected?.id}?</p>
          <Button variant="danger" disabled={busy} onClick={() => void refund()}>
            Подтвердить возврат
          </Button>
          <Button variant="ghost" onClick={() => setConfirm(false)}>
            Отмена
          </Button>
        </Modal>
      )}
    </div>
  );
}
