import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate, useSearchParams } from "react-router";
import type { ReactNode } from "react";
import { SlidersHorizontal, X } from "lucide-react";
import type { ApiClient } from "@/api/client";
import { createClient } from "@/api/client";
import { friendlyError } from "@/api/errors";
import { getCart, listCatalog, putCart } from "@/api/endpoints";
import type { Cart, Page, ProductCard } from "@/api/types";
import { getTestClient, useSession } from "@/auth/session";
import { loadTokens, saveTokens } from "@/auth/storage";
import { Banner, Pagination, Skeleton } from "@/ui/components";
import type { CatalogFilterValues } from "@/ui/catalog";
import { CatalogFilters, KIND_OPTIONS, ProductCardGrid } from "@/ui/catalog";
import { useShopPick } from "@/shop/ShopPickContext";
import { loadPickedShop } from "@/shop/pickedShop";
import "./CatalogPage.css";
const PAGE_SIZE = 20;

/** Pre-pick teaser: at most this many cards per kind, in stable id order. */
const TEASER_PER_KIND = 6;
const TEASER_PAGE_SIZE = 100;
/** The API caps page_size at 100, so the teaser walks that many pages max. */
const TEASER_MAX_PAGES = 6;

/** Unfiltered teaser: page through the catalog so late kinds get showcased. */
async function fetchTeaser(
  client: ApiClient,
  baseQuery: Record<string, string | number | undefined>,
): Promise<{ items: ProductCard[]; page: Page }> {
  const first = await listCatalog(client, { ...baseQuery, page: 1 });
  const total = first.page.total;
  const pages = Math.min(Math.max(Math.ceil(total / TEASER_PAGE_SIZE), 1), TEASER_MAX_PAGES);
  if (pages === 1) return { items: first.items, page: first.page };
  const rest = await Promise.all(
    Array.from({ length: pages - 1 }, (_, i) => listCatalog(client, { ...baseQuery, page: i + 2 })),
  );
  const items = [...first.items, ...rest.flatMap((r) => r.items)];
  return { items, page: { page: 1, page_size: TEASER_PAGE_SIZE, total } };
}

function teaserSlice(all: ProductCard[]): ProductCard[] {
  const order = KIND_OPTIONS.map((o) => o.value).filter((v) => v !== "");
  const byKind = new Map<string, ProductCard[]>();
  const sorted = all.toSorted((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
  for (const p of sorted) {
    const list = byKind.get(p.kind) ?? [];
    if (list.length >= TEASER_PER_KIND) continue;
    list.push(p);
    byKind.set(p.kind, list);
  }
  const out: ProductCard[] = [];
  for (const kind of order) {
    const list = byKind.get(kind);
    if (list) out.push(...list);
  }
  for (const [kind, list] of byKind) {
    if (!order.includes(kind)) out.push(...list);
  }
  return out;
}

/** Stable keys for the loading skeletons (static placeholders, never reorder). */
const SKELETON_KEYS = [
  "catalog-skeleton-1",
  "catalog-skeleton-2",
  "catalog-skeleton-3",
  "catalog-skeleton-4",
  "catalog-skeleton-5",
  "catalog-skeleton-6",
];

/** Non-numeric filter input never reaches the wire (R1 C9): NaN would 400 the query. */
function finiteNumber(raw: string): number | undefined {
  if (!raw) return undefined;
  const n = Number(raw);
  return Number.isFinite(n) ? n : undefined;
}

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
        onRefreshed: (t) => saveTokens(t),
      }),
    [],
  );
}

/**
 * Phone-only slide-in filter drawer (rendered only while open; the desktop sidebar stays
 * untouched). Reuses the same CatalogFilters — the URL stays the single source of truth, so drawer
 * and sidebar drafts resync via values.
 */
function CatalogFilterDrawer({
  values,
  onApply,
  onReset,
  onClose,
}: {
  values: CatalogFilterValues;
  onApply: (patch: Record<string, string>) => void;
  onReset: () => void;
  onClose: () => void;
}): ReactNode {
  const [shown, setShown] = useState(false);
  const closeRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    // Next frame so the panel mounts off-canvas (translateX(-100%)) and the
    // is-open flip runs the CSS slide transition instead of jumping.
    const frame = requestAnimationFrame(() => setShown(true));
    closeRef.current?.focus();
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    function onKey(event: KeyboardEvent): void {
      if (event.key === "Escape") onClose();
    }
    document.addEventListener("keydown", onKey);
    return (): void => {
      cancelAnimationFrame(frame);
      document.removeEventListener("keydown", onKey);
      document.body.style.overflow = prevOverflow;
    };
  }, [onClose]);

  return (
    <div
      data-testid="catalog-filter-drawer"
      className={shown ? "catalog-filter-drawer is-open" : "catalog-filter-drawer"}
      role="dialog"
      aria-modal="true"
      aria-label="Фильтры"
    >
      <div
        data-testid="catalog-filter-backdrop"
        className="catalog-filter-backdrop"
        onClick={onClose}
      />
      <div className="catalog-filter-panel">
        <div className="catalog-filter-head">
          <span>Фильтры</span>
          <button
            ref={closeRef}
            type="button"
            data-testid="catalog-filter-close"
            className="catalog-filter-close"
            aria-label="Закрыть фильтры"
            onClick={onClose}
          >
            <X size={20} aria-hidden="true" />
          </button>
        </div>
        <CatalogFilters values={values} onChange={onApply} onReset={onReset} />
      </div>
    </div>
  );
}

export function CatalogPage(): ReactNode {
  const [drawerOpen, setDrawerOpen] = useState(false);
  const filterButtonRef = useRef<HTMLButtonElement>(null);
  const wasDrawerOpenRef = useRef(false);
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const client = useApi();
  const { status, refreshMe } = useSession();
  const { picked, openPicker } = useShopPick();
  const [items, setItems] = useState<ProductCard[] | null>(null);
  const [total, setTotal] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [quantities, setQuantities] = useState<Record<string, number>>({});
  const [loading, setLoading] = useState(false);
  const [writeError, setWriteError] = useState<string | null>(null);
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
        // Keep stale items on screen with an indicator (R1 B7) instead of
        // blanking the grid: skeleton shows only before the first payload.
        setLoading(true);
        setError(null);
      }
      const teaser = !picked?.id;
      const query: Record<string, string | number | undefined> = {
        page: teaser ? 1 : filters.page,
        page_size: teaser ? TEASER_PAGE_SIZE : PAGE_SIZE,
      };
      if (filters.kind) query["kind"] = filters.kind;
      if (filters.brand) query["brand"] = filters.brand;
      if (finiteNumber(filters.min_price) !== undefined)
        query["min_price"] = finiteNumber(filters.min_price);
      if (finiteNumber(filters.max_price) !== undefined)
        query["max_price"] = finiteNumber(filters.max_price);
      if (finiteNumber(filters.min_abv) !== undefined)
        query["min_abv"] = finiteNumber(filters.min_abv);
      if (finiteNumber(filters.max_abv) !== undefined)
        query["max_abv"] = finiteNumber(filters.max_abv);
      if (finiteNumber(filters.min_vintage) !== undefined)
        query["min_vintage"] = finiteNumber(filters.min_vintage);
      if (finiteNumber(filters.max_vintage) !== undefined)
        query["max_vintage"] = finiteNumber(filters.max_vintage);
      if (filters.q) query["q"] = filters.q;
      if (picked?.id) query["shop_id"] = picked.id;
      try {
        // Unfiltered teaser walks pages so late kinds still get showcased;
        // any filter narrows to a single page like before.
        const unfiltered = teaser && Object.keys(query).length === 2;
        const res = unfiltered
          ? await fetchTeaser(client, query)
          : await listCatalog(client, query);
        if (fetchIdRef.current !== fetchId) return;
        setItems(res.items);
        setTotal(res.page.total);
        setError(null);
      } catch (err: unknown) {
        if (fetchIdRef.current !== fetchId) return;
        // Background refetches must not wipe good data with an error banner.
        if (silent) return;
        setError(friendlyError(err, "Не удалось загрузить каталог"));
      } finally {
        if (!silent && fetchIdRef.current === fetchId) setLoading(false);
      }
    },
    [client, filters, picked?.id],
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
  // Quantities are shop-scoped server-side: reload them when the pick changes.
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
  }, [client, status, picked?.id]);
  async function writeCart(
    productId: string,
    compute: (items: Cart["items"]) => { product_id: string; qty: number }[],
  ): Promise<void> {
    if (status === "guest" || status === "loading") {
      await navigate("/login?next=/");
      return;
    }
    // Storage (not the `picked` render snapshot) is the source of truth here:
    // the after-pick callback runs in the same tick as the pick, before the
    // next render refreshes `picked`.
    if (!loadPickedShop()) {
      openPicker(() => void addOne(productId));
      return;
    }
    setPendingIds((prev) => ({ ...prev, [productId]: true }));
    setWriteError(null);
    try {
      const cart = await getCart(client);
      const updated = await putCart(client, { items: compute(cart.items) });
      const next: Record<string, number> = {};
      for (const item of updated.items) next[item.product_id] = item.qty;
      setQuantities(next);
      await refreshMe();
    } catch (err: unknown) {
      // Failed write keeps the old count, but the failure is now visible (R1 C5).
      setWriteError(friendlyError(err, "Не удалось обновить корзину"));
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
      lines.map((i) => ({
        product_id: i.product_id,
        // Decrement at qty 1 stays at 1: removal is removeLine's explicit job (R1 C11).
        qty: Math.max(1, i.qty + (i.product_id === productId ? delta : 0)),
      })),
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

  const closeDrawer = useCallback(() => setDrawerOpen(false), []);

  // Any commit from the drawer (Apply or Reset) closes it: the committed
  // result is visible immediately on the small screen.
  function applyAndClose(patch: Record<string, string>): void {
    setFilter(patch);
    setDrawerOpen(false);
  }

  function resetAndClose(): void {
    resetFilters();
    setDrawerOpen(false);
  }

  // Focus returns to the opener when the drawer unmounts (initial mount excluded).
  useEffect(() => {
    if (wasDrawerOpenRef.current && !drawerOpen) filterButtonRef.current?.focus();
    wasDrawerOpenRef.current = drawerOpen;
  }, [drawerOpen]);
  const teaser = !picked?.id;
  const displayItems = useMemo(
    () => (items && teaser ? teaserSlice(items) : items),
    [items, teaser],
  );

  return (
    <div data-testid="catalog-page">
      <h1>Каталог</h1>
      <div style={{ display: "flex", gap: "var(--sp-6)", flexWrap: "wrap" }}>
        <CatalogFilters values={filters} onChange={setFilter} onReset={resetFilters} />
        <section style={{ flex: "1 1 0", minWidth: 0 }}>
          <button
            hidden
            ref={filterButtonRef}
            type="button"
            data-testid="catalog-filter-button"
            className="catalog-filter-button"
            aria-haspopup="dialog"
            onClick={() => setDrawerOpen(true)}
          >
            <SlidersHorizontal size={16} aria-hidden="true" />
            Фильтры
          </button>
          {writeError ? <Banner tone="error" message={writeError} /> : null}
          {error ? (
            <Banner tone="error" message={error} onRetry={() => void load(false)} />
          ) : displayItems === null ? (
            <div>
              {SKELETON_KEYS.map((key) => (
                <Skeleton key={key} data-testid="skeleton-loading" />
              ))}
            </div>
          ) : loading ? (
            <>
              <p data-testid="catalog-refreshing" role="status">
                Обновление…
              </p>
              <div aria-busy="true">
                {SKELETON_KEYS.map((key) => (
                  <Skeleton key={key} data-testid="skeleton-loading" />
                ))}
              </div>
            </>
          ) : displayItems.length === 0 ? (
            <ProductCardGrid
              items={[]}
              availability={teaser ? "hidden" : "hinted"}
              onAdd={(id) => void addOne(id)}
              onDecrement={(id) => changeQty(id, -1)}
              onRemove={(id) => removeLine(id)}
              onResetFilters={resetFilters}
            />
          ) : teaser ? (
            <ProductCardGrid
              items={displayItems}
              quantities={quantities}
              pendingIds={pendingIds}
              availability="hidden"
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
                items={displayItems}
                quantities={quantities}
                pendingIds={pendingIds}
                availability="hinted"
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
      {drawerOpen ? (
        <CatalogFilterDrawer
          values={filters}
          onApply={applyAndClose}
          onReset={resetAndClose}
          onClose={closeDrawer}
        />
      ) : null}
    </div>
  );
}
