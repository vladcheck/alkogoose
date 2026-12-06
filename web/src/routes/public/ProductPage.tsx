import { useCallback, useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import type { ReactNode } from "react";
import type { ApiClient } from "@/api/client";
import { ApiError, createClient } from "@/api/client";
import { friendlyError } from "@/api/errors";
import { getCart, getProduct, putCart } from "@/api/endpoints";
import type { ProductDetail } from "@/api/types";
import { getTestClient, useSession } from "@/auth/session";
import { loadTokens, saveTokens } from "@/auth/storage";
import { useShopPick } from "@/shop/ShopPickContext";
import { loadPickedShop } from "@/shop/pickedShop";
import { abv } from "@/ui/format";
import {
  Badge,
  Banner,
  Button,
  IconButton,
  PriceTag,
  ProductPhoto,
  Skeleton,
} from "@/ui/components";
import { NotFoundPage } from "@/routes/public/NotFoundPage";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies page-scoped product styles
import "./ProductPage.css";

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

export function ProductPage(): ReactNode {
  const { id = "" } = useParams();
  const navigate = useNavigate();
  const client = useApi();
  const { status, refreshMe } = useSession();
  const { picked, openPicker } = useShopPick();
  const [product, setProduct] = useState<ProductDetail | null>(null);
  const [notFound, setNotFound] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [qty, setQty] = useState(1);
  const [toast, setToast] = useState<string | null>(null);
  const [cartError, setCartError] = useState<string | null>(null);

  const load = useCallback(async (): Promise<void> => {
    setProduct(null);
    setNotFound(false);
    setError(null);
    try {
      // Shop-scoped hints only post-pick: pre-pick the teaser rule holds and
      // no shop_id travels at all.
      const shopId = picked?.id;
      setProduct(await getProduct(client, id, shopId ? { shop_id: shopId } : undefined));
    } catch (err: unknown) {
      if (err instanceof ApiError && err.status === 404) setNotFound(true);
      else setError(friendlyError(err, "Не удалось загрузить товар"));
    }
  }, [client, id, picked?.id]);

  useEffect(() => {
    // Effect-local task so the fetch stays off the effect's synchronous path
    // (react/set-state-in-effect); load() still runs in the same tick.
    async function run(): Promise<void> {
      await load();
    }
    void run();
  }, [load]);

  async function addToCart(): Promise<void> {
    if (status === "guest" || status === "loading") {
      await navigate(`/login?next=${encodeURIComponent(`/product/${id}`)}`);
      return;
    }
    // Storage is the source of truth (see CatalogPage): the after-pick
    // callback runs before the next render refreshes `picked`.
    if (!loadPickedShop()) {
      openPicker(() => void addToCart());
      return;
    }
    setCartError(null);
    try {
      const cart = await getCart(client);
      const existing = cart.items.find((i) => i.product_id === id);
      const merged = [
        ...cart.items
          .filter((i) => i.product_id !== id)
          .map((i) => ({ product_id: i.product_id, qty: i.qty })),
        { product_id: id, qty: (existing?.qty ?? 0) + qty },
      ];
      await putCart(client, { items: merged });
      await refreshMe();
      setToast("Добавлено");
    } catch (err: unknown) {
      // Cart-write failures (409 StockConflict, 401, …) must surface (R1 C4),
      // never vanish as unhandled rejections with a dead click.
      setCartError(friendlyError(err, "Не удалось добавить в корзину"));
    }
  }

  if (notFound) return <NotFoundPage />;
  if (error)
    return (
      <div>
        <Banner tone="error" message={error} onRetry={() => void load()} />
        <Link to="/">Назад в каталог</Link>
      </div>
    );
  if (!product)
    return (
      <div>
        <Skeleton data-testid="skeleton-loading" />
      </div>
    );

  return (
    <div data-testid="product-detail">
      <div data-testid="product-layout">
        <Link to="/">← Назад в каталог</Link>
        <div>
          <div data-testid="product-gallery">
            <ProductPhoto kind={product.kind} name={product.name} url={product.photo_urls?.[0]} />
            {/* Reserved for future product images; intentionally empty. */}
            <div data-testid="product-thumbs" />
          </div>
          <div>
            <h1>{product.name}</h1>
            <p data-testid="product-meta">
              {[
                product.kind,
                product.brand,
                product.vintage_year ? String(product.vintage_year) : "",
                product.volume_ml ? `${product.volume_ml} мл` : "",
                product.abv_bp ? abv(product.abv_bp) : "",
              ]
                .filter(Boolean)
                .join(" · ")}
            </p>
            {product.tags?.length ? (
              <p data-testid="product-tags">
                {product.tags.map((tag) => (
                  <Badge key={tag} tone="info">
                    {tag}
                  </Badge>
                ))}
              </p>
            ) : null}
            <div data-testid="product-price-block">
              <PriceTag money={product.price} data-testid="product-price" />
              {/* No availability signals pre-pick (teaser rule); the badge
                  appears only once a shop scopes the detail. */}
              {picked ? (
                product.in_stock ? (
                  <Badge tone="success">В наличии</Badge>
                ) : (
                  <Badge tone="warning">Нет в наличии</Badge>
                )
              ) : null}
            </div>
            <div data-testid="product-purchase">
              <div data-testid="qty-stepper">
                <IconButton
                  label="Уменьшить количество"
                  data-testid="decr"
                  disabled={qty <= 1}
                  onClick={() => setQty((q) => Math.max(1, q - 1))}
                >
                  <span aria-hidden="true">−</span>
                </IconButton>
                <span data-testid="qty">{qty}</span>
                <IconButton
                  label="Увеличить количество"
                  data-testid="incr"
                  onClick={() => setQty((q) => q + 1)}
                >
                  <span aria-hidden="true">+</span>
                </IconButton>
              </div>
              <Button
                data-testid="add-to-cart"
                disabled={!product.in_stock}
                onClick={() => void addToCart()}
              >
                В корзину
              </Button>
              {cartError ? (
                <p data-testid="product-cart-error" role="alert">
                  {cartError}
                </p>
              ) : null}
            </div>
          </div>
        </div>
        <div data-testid="product-divider" />
        <div data-testid="product-details">
          {product.description ? (
            <div data-testid="product-description-full">{product.description}</div>
          ) : null}
          <div data-testid="product-specs">
            <div>
              <span>Тип</span>
              <span>{product.kind}</span>
            </div>
            {product.brand ? (
              <div>
                <span>Бренд</span>
                <span>{product.brand}</span>
              </div>
            ) : null}
            {product.volume_ml ? (
              <div>
                <span>Объём</span>
                <span>{`${product.volume_ml} мл`}</span>
              </div>
            ) : null}
            {product.abv_bp ? (
              <div>
                <span>Крепость</span>
                <span>{abv(product.abv_bp)}</span>
              </div>
            ) : null}
            {product.vintage_year ? (
              <div>
                <span>Винтаж</span>
                <span>{String(product.vintage_year)}</span>
              </div>
            ) : null}
          </div>
        </div>
        {toast ? <p role="status">{toast}</p> : null}
      </div>
    </div>
  );
}
