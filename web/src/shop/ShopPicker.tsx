import { useCallback, useEffect, useState } from "react";
import type { ReactNode } from "react";
import type { Shop } from "@/api/types";
import { ApiError } from "@/api/client";
import { listShops } from "@/api/endpoints";
import { usePrivateClient } from "@/routes/private/client";
import { Button, Modal, Skeleton } from "@/ui/components";

/**
 * Buyer-facing shop picker modal. Lists shops from `GET /v1/shops` (query filters server-side).
 * Choosing a shop while the cart is non-empty asks for confirm first — the parent wipes and rebinds
 * on `onPick`.
 */
export function ShopPicker({
  cartNonEmpty,
  busy,
  confirmShop,
  onClose,
  onPick,
}: {
  cartNonEmpty: boolean;
  busy: boolean;
  confirmShop?: Shop | null;
  onClose: () => void;
  onPick: (shop: Shop) => void;
}): ReactNode {
  const client = usePrivateClient();
  const [q, setQ] = useState("");
  const [shops, setShops] = useState<Shop[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  // Mount-only snapshot: the parent remounts the modal per open (keyed by
  // open count), so the prop is fresh on every mount.
  const [pending, setPending] = useState<Shop | null>(confirmShop ?? null);

  const fetchShops = useCallback(
    async (query: string): Promise<void> => {
      try {
        const res = await listShops(client, query ? { q: query } : {});
        setShops(res.shops);
        setError(null);
      } catch (e) {
        setError(e instanceof ApiError ? e.message : "Не удалось загрузить магазины");
      }
    },
    [client],
  );

  useEffect(() => {
    const timer = setTimeout(() => {
      void fetchShops(q);
    }, 150);
    return (): void => {
      clearTimeout(timer);
    };
  }, [fetchShops, q]);

  function choose(shop: Shop): void {
    if (cartNonEmpty) {
      setPending(shop);
      return;
    }
    onPick(shop);
  }

  return (
    <Modal title="Выберите магазин" onClose={onClose} data-testid="shop-picker">
      <label>
        Поиск магазина
        <input
          aria-label="Поиск магазина"
          data-testid="shop-picker-search"
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder="Название или адрес"
        />
      </label>
      {error ? <p role="alert">{error}</p> : null}
      {shops === null && !error ? <Skeleton /> : null}
      {shops !== null && shops.length === 0 ? <p>Ничего не нашлось</p> : null}
      <ul data-testid="shop-picker-list">
        {(shops ?? []).map((shop) => (
          <li key={shop.id} data-testid={`shop-option-${shop.id}`}>
            <span data-testid={`shop-name-${shop.id}`}>{shop.name}</span>
            <span>{shop.address_line}</span>
            <Button
              type="button"
              data-testid={`shop-pick-${shop.id}`}
              disabled={busy}
              onClick={() => choose(shop)}
            >
              Выбрать
            </Button>
          </li>
        ))}
      </ul>
      {pending ? (
        <div data-testid="shop-pick-confirm" role="alertdialog" aria-label="Подтвердите смену">
          <p>Смена магазина очистит корзину. Продолжить?</p>
          <Button
            type="button"
            variant="danger"
            data-testid="shop-pick-confirm-yes"
            loading={busy}
            onClick={() => onPick(pending)}
          >
            Очистить и перейти
          </Button>
          <Button type="button" variant="ghost" onClick={() => setPending(null)}>
            Отмена
          </Button>
        </div>
      ) : null}
    </Modal>
  );
}
