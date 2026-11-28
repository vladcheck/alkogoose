import { useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router";
import type { ReactNode } from "react";
import { SquarePlus } from "lucide-react";
import type { ApiClient } from "../../api/client";
import { ApiError, createClient } from "../../api/client";
import { getCart, listCatalog, putCart } from "../../api/endpoints";
import type { ProductCard } from "../../api/types";
import { __getClient, useSession } from "../../auth/session";
import { loadTokens } from "../../auth/storage";
import {
  Badge,
  Banner,
  Button,
  Card,
  Empty,
  Pagination,
  PriceTag,
  ProductPhoto,
  Skeleton,
} from "../../ui/components";
const PAGE_SIZE = 20;

const KIND_OPTIONS = [
  { value: "", label: "Все" },
  { value: "whiskey", label: "Виски" },
  { value: "wine", label: "Вино" },
  { value: "beer", label: "Пиво" },
  { value: "vodka", label: "Водка" },
  { value: "cognac", label: "Коньяк" },
  { value: "rum", label: "Ром" },
];

function useApi(): ApiClient {
  return useMemo(
    () =>
      __getClient() ??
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
  const [attempt, setAttempt] = useState(0);
  const [quantities, setQuantities] = useState<Record<string, number>>({});
  const [pendingIds, setPendingIds] = useState<Record<string, boolean>>({});
  const queryKey = params.toString();

  const filters = useMemo(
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

  useEffect(() => {
    let alive = true;
    setItems(null);
    setError(null);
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
    listCatalog(client, query)
      .then((res) => {
        if (!alive) return;
        setItems(res.items);
        setTotal(res.page.total);
      })
      .catch((err: unknown) => {
        if (!alive) return;
        setError(err instanceof ApiError ? err.message : "Не удалось загрузить каталог");
      });
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [client, queryKey, attempt]);
  useEffect(() => {
    if (status !== "user" && status !== "admin") return;
    let alive = true;
    getCart(client)
      .then((cart) => {
        if (!alive) return;
        const next: Record<string, number> = {};
        for (const item of cart.items) next[item.product_id] = item.qty;
        setQuantities(next);
      })
      .catch(() => {
        // quantities stay at last known values
      });
    return () => {
      alive = false;
    };
  }, [client, status]);

  async function addOne(productId: string): Promise<void> {
    if (status === "guest" || status === "loading") {
      navigate("/login?next=/");
      return;
    }
    setPendingIds((prev) => ({ ...prev, [productId]: true }));
    try {
      const cart = await getCart(client);
      const existing = cart.items.find((i) => i.product_id === productId);
      const merged = [
        ...cart.items
          .filter((i) => i.product_id !== productId)
          .map((i) => ({ product_id: i.product_id, qty: i.qty })),
        { product_id: productId, qty: (existing?.qty ?? 0) + 1 },
      ];
      const updated = await putCart(client, { items: merged });
      const next: Record<string, number> = {};
      for (const item of updated.items) next[item.product_id] = item.qty;
      setQuantities(next);
      await refreshMe();
    } catch {
      // failed add keeps the old count
    } finally {
      setPendingIds((prev) => ({ ...prev, [productId]: false }));
    }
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
        <aside
          data-testid="catalog-filters"
          style={{
            width: 240,
            flexShrink: 0,
            minWidth: 0,
            position: "sticky",
            top: 16,
            alignSelf: "start",
          }}
        >
          <div>
            <label htmlFor="filter-kind">Вид</label>
            <select
              id="filter-kind"
              data-testid="filter-kind"
              value={filters.kind}
              onChange={(e) => setFilter({ kind: e.target.value })}
            >
              {KIND_OPTIONS.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label htmlFor="filter-brand">Бренд</label>
            <input
              id="filter-brand"
              data-testid="filter-brand"
              value={filters.brand}
              onChange={(e) => setFilter({ brand: e.target.value })}
            />
          </div>
          <div>
            <label htmlFor="filter-min-price">Цена от (коп.)</label>
            <input
              id="filter-min-price"
              data-testid="filter-min-price"
              inputMode="numeric"
              value={filters.min_price}
              onChange={(e) => setFilter({ min_price: e.target.value })}
            />
          </div>
          <div>
            <label htmlFor="filter-max-price">Цена до (коп.)</label>
            <input
              id="filter-max-price"
              data-testid="filter-max-price"
              inputMode="numeric"
              value={filters.max_price}
              onChange={(e) => setFilter({ max_price: e.target.value })}
            />
          </div>
          <div>
            <label htmlFor="filter-min-abv">Крепость от</label>
            <input
              id="filter-min-abv"
              data-testid="filter-min-abv"
              inputMode="numeric"
              value={filters.min_abv}
              onChange={(e) => setFilter({ min_abv: e.target.value })}
            />
          </div>
          <div>
            <label htmlFor="filter-max-abv">Крепость до</label>
            <input
              id="filter-max-abv"
              data-testid="filter-max-abv"
              inputMode="numeric"
              value={filters.max_abv}
              onChange={(e) => setFilter({ max_abv: e.target.value })}
            />
          </div>
          <div>
            <label htmlFor="filter-min-vintage">Год от</label>
            <input
              id="filter-min-vintage"
              data-testid="filter-min-vintage"
              inputMode="numeric"
              value={filters.min_vintage}
              onChange={(e) => setFilter({ min_vintage: e.target.value })}
            />
          </div>
          <div>
            <label htmlFor="filter-max-vintage">Год до</label>
            <input
              id="filter-max-vintage"
              data-testid="filter-max-vintage"
              inputMode="numeric"
              value={filters.max_vintage}
              onChange={(e) => setFilter({ max_vintage: e.target.value })}
            />
          </div>
          <div>
            <label htmlFor="filter-q">Поиск</label>
            <input
              id="filter-q"
              data-testid="filter-q"
              value={filters.q}
              onChange={(e) => setFilter({ q: e.target.value })}
            />
          </div>
          <Button variant="secondary" data-testid="filter-reset" onClick={resetFilters}>
            Сбросить
          </Button>
        </aside>
        <section style={{ flex: "1 1 0", minWidth: 0 }}>
          {error ? (
            <Banner tone="error" message={error} onRetry={() => setAttempt((n) => n + 1)} />
          ) : items === null ? (
            <div>
              {Array.from({ length: 6 }).map((_, i) => (
                <Skeleton key={i} data-testid="skeleton-loading" />
              ))}
            </div>
          ) : items.length === 0 ? (
            <Empty
              data-testid="catalog-empty"
              text="Ничего не нашлось"
              cta="Сбросить фильтры"
              onCta={resetFilters}
            />
          ) : (
            <>
              <div data-testid="catalog-grid">
                {items.map((p) => (
                  <Card key={p.id} data-testid="product-card">
                    <Link
                      to={`/product/${p.id}`}
                      data-testid="product-card-link"
                      aria-label={`${p.name}, ${p.kind}`}
                    >
                      <ProductPhoto kind={p.kind} name={p.name} url={p.photo_url} />
                      <h3>{p.name}</h3>
                    </Link>
                    <div data-testid="product-card-actions">
                      <div>
                        <PriceTag money={p.price} />
                        <Badge tone="success">В наличии</Badge>
                      </div>
                      <div data-testid={`cart-controls-${p.id}`}>
                        {(quantities[p.id] ?? 0) > 0 && (
                          <span data-testid={`cart-count-${p.id}`}>{quantities[p.id]}</span>
                        )}
                        <button
                          type="button"
                          data-testid={`add-to-cart-${p.id}`}
                          aria-label={`Добавить ${p.name} в корзину`}
                          disabled={pendingIds[p.id] === true}
                          onClick={() => void addOne(p.id)}
                        >
                          <SquarePlus size={20} aria-hidden="true" />
                        </button>
                      </div>
                    </div>
                  </Card>
                ))}
              </div>
              <Pagination
                page={filters.page}
                pageSize={PAGE_SIZE}
                total={total}
                onChange={(page) => {
                  const next = new URLSearchParams(params);
                  next.set("page", String(page));
                  setParams(next);
                }}
              />
            </>
          )}
        </section>
      </div>
    </div>
  );
}
