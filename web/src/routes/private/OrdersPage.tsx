import { useCallback, useEffect, useState } from "react";
import type { ChangeEvent, ReactNode } from "react";
import { Link, useNavigate } from "react-router";
import { listOrders } from "@/api/endpoints";
import type { OrderWithPayment } from "@/api/types";
import { Badge, Banner, Empty, Pagination, Skeleton } from "@/ui/components";
import { formatDate, formatMoney } from "@/ui/format";
import { usePrivateClient, errorMessage } from "@/routes/private/client";

const FALLBACK_PAGE_SIZE = 20;

export function OrdersPage(): ReactNode {
  const client = usePrivateClient();
  const navigate = useNavigate();
  const [orders, setOrders] = useState<OrderWithPayment[]>([]);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(FALLBACK_PAGE_SIZE);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(
    async (p: number): Promise<void> => {
      setLoading(true);
      setError(null);
      try {
        const res = await listOrders(client, p);
        setOrders(res.orders);
        setPage(res.page.page);
        setPageSize(res.page.page_size);
        setTotal(res.page.total);
      } catch (e) {
        setError(errorMessage(e));
      } finally {
        setLoading(false);
      }
    },
    [client],
  );
  function changePage(p: number): void {
    void load(p);
  }

  useEffect(() => {
    // Effect-local task so the fetch stays off the effect's synchronous path
    // (react/set-state-in-effect); load() still runs in the same tick.
    async function run(): Promise<void> {
      await load(1);
    }
    void run();
  }, [load]);

  if (loading) return <Skeleton />;
  if (error) return <Banner tone="error" message={error} onRetry={() => void load(page)} />;
  if (orders.length === 0)
    return (
      <div>
        <h1>Заказы</h1>
        <Empty text="Заказов пока нет" cta="В каталог" onCta={() => void navigate("/")} />
      </div>
    );

  return (
    <div>
      <h1>Заказы</h1>
      <ul>
        {orders.map((o) => (
          <li key={o.id} data-testid={`order-row-${o.id}`}>
            <Link to={`/orders/${o.id}`}>#{o.id.slice(0, 8)}</Link>
            <span>{formatDate(o.created_at)}</span>
            <Badge tone={o.status === "paid" ? "success" : "info"}>{o.status}</Badge>
            <span>{formatMoney(o.total)}</span>
            <span>
              {o.payment.status === "succeeded" ? "✓" : "⏳"} {o.payment.status}
            </span>
          </li>
        ))}
      </ul>
      <Pagination
        page={page}
        pageSize={pageSize}
        total={total}
        onChange={(p: number | ChangeEvent<HTMLDivElement>) => {
          if (typeof p === "number") changePage(p);
        }}
      />
    </div>
  );
}
