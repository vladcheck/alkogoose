import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate, useSearchParams } from "react-router";
import type { ReactNode } from "react";
import type { ApiClient } from "@/api/client";
import { ApiError, createClient } from "@/api/client";
import { getCart, listCatalog, putCart } from "@/api/endpoints";
import type { Cart, ProductCard } from "@/api/types";
import { getTestClient, useSession } from "@/auth/session";
import { loadTokens } from "@/auth/storage";
import { Banner, Pagination, Skeleton } from "@/ui/components";
import type { CatalogFilterValues } from "@/ui/catalog";
import { CatalogFilters, ProductCardGrid } from "@/ui/catalog";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies page-scoped catalog styles
import "./CatalogPage.css";
const PAGE_SIZE = 20;

/** Stable keys for the loading skeletons (static placeholders, never reorder). */
const SKELETON_KEYS = [
  "catalog-skeleton-1",
  "catalog-skeleton-2",
  "catalog-skeleton-3",
  "catalog-skeleton-4",
  "catalog-skeleton-5",
  "catalog-skeleton-6",
];

/** Catalog live-refresh interval (mid-range of 15–30s: fresh enough without hammering the API). */
export const CATALOG_POLL_MS = 20_000;

function useApi(): ApiClient {
  return useMemo(
    () =>
      getTestClient() ??
      createClient({
        baseUrl: "/v1",
        getAccess: () => loadTokens()?.access_token ?? null,
        getRefresh: () => loadTokens()?.refresh_token ?? null,
      }),
    [],
  );
}

export function CatalogPage(): ReactNode {
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const client = useApi();
  const { status, refreshMe } = useSession();
  const [items, setItems] = useState<ProductCard[] | null>(null);
  const [total, setTotal] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [quantities, setQuantities] = useState<Record<string, number>>({});
  const [pendingIds, setPendingIds] = useState<Record<string, boolean>>({});

  const filters: CatalogFilterValues & { page: number } = useMemo(
    () => ({
      kind: params.get("kind") ?? "",
      brand: params.get("brand") ?? "",
      min_price: params.get("min_price") ?? "",
      max_price: params.get("max_price") ?? "",
      min_abv: params.get("min_abv") ?? "",
      max_abv: params.get("max_abv") ?? "",
      min_vintage: params.get("min_vintage") ?? "",
      max_vintage: params.get("max_vintage") ?? "",
      q: params.get("q") ?? "",
      page: Number(params.get("page") ?? "1") || 1,
    }),
    [params],
  );

  const fetchIdRef = useRef(0);

  const load = useCallback(
    async (silent: boolean): Promise<void> => {
      const fetchId = fetchIdRef.current + 1;
      fetchIdRef.current = fetchId;
      if (!silent) {
        setItems(null);
        setError(null);
      }
      const query: Record<string, string | number | undefined> = {
        page: filters.page,
        page_size: PAGE_SIZE,
      };
      if (filters.kind) query["kind"] = filters.kind;
      if (filters.brand) query["brand"] = filters.brand;
      if (filters.min_price) query["min_price"] = Number(filters.min_price);
      if (filters.max_price) query["max_price"] = Number(filters.max_price);
      if (filters.min_abv) query["min_abv"] = Number(filters.min_abv);
      if (filters.max_abv) query["max_abv"] = Number(filters.max_abv);
      if (filters.min_vintage) query["min_vintage"] = Number(filters.min_vintage);
      if (filters.max_vintage) query["max_vintage"] = Number(filters.max_vintage);
      if (filters.q) query["q"] = filters.q;
      try {
        const res = await listCatalog(client, query);
        if (fetchIdRef.current !== fetchId) return;
        setItems(res.items);
        setTotal(res.page.total);
        setError(null);
      } catch (err: unknown) {
        if (fetchIdRef.current !== fetchId) return;
        // Background refetches must not wipe good data with an error banner.
        if (silent) return;
        setError(err instanceof ApiError ? err.message : "Не удалось загрузить каталог");
      }
    },
    [client, filters],
  );

  useEffect(() => {
    // Effect-local task so the fetch stays off the effect's synchronous path
    // (react/set-state-in-effect); load() still runs in the same tick.
    async function run(): Promise<void> {
      await load(false);
    }
    void run();
    const timer = setInterval(() => {
      if (document.hidden) return;
      void load(true);
    }, CATALOG_POLL_MS);
    function refetchWhenVisible(): void {
      if (document.hidden) return;
      void load(true);
    }
    document.addEventListener("visibilitychange", refetchWhenVisible);
    window.addEventListener("focus", refetchWhenVisible);
    return (): void => {
      fetchIdRef.current += 1;
      clearInterval(timer);
      document.removeEventListener("visibilitychange", refetchWhenVisible);
      window.removeEventListener("focus", refetchWhenVisible);
    };
  }, [load]);
  useEffect(() => {
    if (status !== "user" && status !== "admin") return undefined;
    let alive = true;
    async function loadQuantities(): Promise<void> {
      try {
        const cart = await getCart(client);
        if (!alive) return;
        const next: Record<string, number> = {};
        for (const item of cart.items) next[item.product_id] = item.qty;
        setQuantities(next);
      } catch {
        // quantities stay at last known values
      }
    }
    void loadQuantities();
    return (): void => {
      alive = false;
    };
  }, [client, status]);

  async function writeCart(
    productId: string,
    compute: (items: Cart["items"]) => { product_id: string; qty: number }[],
  ): Promise<void> {
    if (status === "guest" || status === "loading") {
      await navigate("/login?next=/");
      return;
    }
    setPendingIds((prev) => ({ ...prev, [productId]: true }));
    try {
      const cart = await getCart(client);
      const updated = await putCart(client, { items: compute(cart.items) });
      const next: Record<string, number> = {};
      for (const item of updated.items) next[item.product_id] = item.qty;
      setQuantities(next);
      await refreshMe();
    } catch {
      // failed write keeps the old count
    } finally {
      setPendingIds((prev) => ({ ...prev, [productId]: false }));
    }
  }

  async function addOne(productId: string): Promise<void> {
    await writeCart(productId, (lines) => {
      const existing = lines.find((i) => i.product_id === productId);
      return [
        ...lines
          .filter((i) => i.product_id !== productId)
          .map((i) => ({ product_id: i.product_id, qty: i.qty })),
        { product_id: productId, qty: (existing?.qty ?? 0) + 1 },
      ];
    });
  }

  function changeQty(productId: string, delta: number): void {
    void writeCart(productId, (lines) =>
      lines
        .map((i) => ({
          product_id: i.product_id,
          qty: i.qty + (i.product_id === productId ? delta : 0),
        }))
        .filter((i) => i.qty >= 1),
    );
  }

  function removeLine(productId: string): void {
    void writeCart(productId, (lines) =>
      lines
        .filter((i) => i.product_id !== productId)
        .map((i) => ({ product_id: i.product_id, qty: i.qty })),
    );
  }

  function goToPage(page: number): void {
    const next = new URLSearchParams(params);
    next.set("page", String(page));
    setParams(next);
  }

  function setFilter(patch: Record<string, string>): void {
    const next = new URLSearchParams(params);
    for (const [k, v] of Object.entries(patch)) {
      if (v) next.set(k, v);
      else next.delete(k);
    }
    next.delete("page");
    setParams(next);
  }

  function resetFilters(): void {
    setParams({});
  }

  return (
    <div data-testid="catalog-page">
      <h1>Каталог</h1>
      <div style={{ display: "flex", gap: "var(--sp-6)", flexWrap: "wrap" }}>
        <CatalogFilters values={filters} onChange={setFilter} onReset={resetFilters} />
        <section style={{ flex: "1 1 0", minWidth: 0 }}>
          {error ? (
            <Banner tone="error" message={error} onRetry={() => void load(false)} />
          ) : items === null ? (
            <div>
              {SKELETON_KEYS.map((key) => (
                <Skeleton key={key} data-testid="skeleton-loading" />
              ))}
            </div>
          ) : items.length === 0 ? (
            <ProductCardGrid
              items={[]}
              onAdd={(id) => void addOne(id)}
              onDecrement={(id) => changeQty(id, -1)}
              onRemove={(id) => removeLine(id)}
              onResetFilters={resetFilters}
            />
          ) : (
            <>
              <Pagination
                data-testid="pagination-top"
                page={filters.page}
                pageSize={PAGE_SIZE}
                total={total}
                onChange={goToPage}
              />
              <ProductCardGrid
                items={items}
                quantities={quantities}
                pendingIds={pendingIds}
                onAdd={(id) => void addOne(id)}
                onDecrement={(id) => changeQty(id, -1)}
                onRemove={(id) => removeLine(id)}
                onResetFilters={resetFilters}
              />
              <Pagination
                page={filters.page}
                pageSize={PAGE_SIZE}
                total={total}
                onChange={goToPage}
              />
            </>
          )}
        </section>
      </div>
    </div>
  );
}
