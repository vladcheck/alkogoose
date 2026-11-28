import { useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import type { ReactNode } from "react";
import type { ApiClient } from "../../api/client";
import { ApiError, createClient } from "../../api/client";
import { getCart, getProduct, putCart } from "../../api/endpoints";
import type { ProductDetail } from "../../api/types";
import { __getClient, useSession } from "../../auth/session";
import { loadTokens } from "../../auth/storage";
import { abv } from "../../ui/format";
import {
  Badge,
  Banner,
  Button,
  IconButton,
  PriceTag,
  ProductPhoto,
  Skeleton,
} from "../../ui/components";
import { NotFoundPage } from "./NotFoundPage";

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

export function ProductPage(): ReactNode {
  const { id = "" } = useParams();
  const navigate = useNavigate();
  const client = useApi();
  const { status, refreshMe } = useSession();
  const [product, setProduct] = useState<ProductDetail | null>(null);
  const [notFound, setNotFound] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [qty, setQty] = useState(1);
  const [toast, setToast] = useState<string | null>(null);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    let alive = true;
    setProduct(null);
    setNotFound(false);
    setError(null);
    getProduct(client, id)
      .then((p) => {
        if (alive) setProduct(p);
      })
      .catch((err: unknown) => {
        if (!alive) return;
        if (err instanceof ApiError && err.status === 404) setNotFound(true);
        else setError(err instanceof ApiError ? err.message : "Не удалось загрузить товар");
      });
    return () => {
      alive = false;
    };
  }, [client, id, attempt]);

  async function addToCart(): Promise<void> {
    if (status === "guest" || status === "loading") {
      navigate(`/login?next=${encodeURIComponent(`/product/${id}`)}`);
      return;
    }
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
  }

  if (notFound) return <NotFoundPage />;
  if (error)
    return (
      <div>
        <Banner tone="error" message={error} onRetry={() => setAttempt((n) => n + 1)} />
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
      <Link to="/">← Назад в каталог</Link>
      <ProductPhoto kind={product.kind} name={product.name} url={product.photo_urls?.[0]} />
      <h1>{product.name}</h1>
      <p>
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
      {product.tags?.length ? <p>{product.tags.join(", ")}</p> : null}
      {product.description ? <p>{product.description}</p> : null}
      <PriceTag money={product.price} data-testid="product-price" />
      {product.in_stock ? (
        <Badge tone="success">В наличии</Badge>
      ) : (
        <Badge tone="warning">Нет в наличии</Badge>
      )}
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
      {toast ? <p role="status">{toast}</p> : null}
    </div>
  );
}
