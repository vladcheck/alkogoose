import { createContext, useCallback, useContext, useMemo, useRef, useState } from "react";
import type { ReactNode } from "react";
import type { Shop } from "@/api/types";
import { setCartShop } from "@/api/endpoints";
import { friendlyError, GENERIC_ERROR } from "@/api/errors";
import { usePrivateClient } from "@/routes/private/client";
import { useSession } from "@/auth/session";
import { Banner } from "@/ui/components";
import { loadPickedShop, savePickedShop } from "@/shop/pickedShop";
import { ShopPicker } from "@/shop/ShopPicker";

interface ShopPickValue {
  picked: Shop | null;
  /** Open the picker; `afterPick` runs once a shop is applied. */
  openPicker: (afterPick?: () => void) => void;
  /** Pick through the shared path (confirm when the cart is non-empty). */
  requestPick: (shop: Shop, afterPick?: () => void) => void;
}

const ShopPickContext = createContext<ShopPickValue | null>(null);

/**
 * Owns the buyer's picked shop (localStorage snapshot) and the single shared pick path: empty cart
 * applies immediately, non-empty cart opens the picker on the confirm screen, confirming wipes the
 * cart and rebinds it.
 */
export function ShopPickProvider({ children }: { children: ReactNode }): ReactNode {
  const client = usePrivateClient();
  const { cart, refreshMe } = useSession();
  const [picked, setPicked] = useState<Shop | null>(() => loadPickedShop());
  const [open, setOpen] = useState(false);
  const [openCount, setOpenCount] = useState(0);
  const [confirmShop, setConfirmShop] = useState<Shop | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const afterPickRef = useRef<(() => void) | null>(null);

  const applyPick = useCallback(
    async (shop: Shop): Promise<void> => {
      setBusy(true);
      setError(null);
      try {
        await setCartShop(client, shop.id);
        savePickedShop(shop);
        setPicked(shop);
        try {
          await refreshMe();
        } catch {
          // Session cart refresh is best-effort; the pick already applied.
        }
        setOpen(false);
        setConfirmShop(null);
        const after = afterPickRef.current;
        afterPickRef.current = null;
        after?.();
      } catch (e) {
        // Never render raw server/DB text (R1 B1): unknown failures map to generic.
        setError(friendlyError(e, GENERIC_ERROR));
      } finally {
        setBusy(false);
      }
    },
    [client, refreshMe],
  );

  const openPicker = useCallback((afterPick?: () => void) => {
    afterPickRef.current = afterPick ?? null;
    setConfirmShop(null);
    setError(null);
    setOpen(true);
    setOpenCount((c) => c + 1);
  }, []);

  const requestPick = useCallback(
    (shop: Shop, afterPick?: () => void) => {
      if (afterPick) afterPickRef.current = afterPick;
      const nonEmpty = (cart?.items.length ?? 0) > 0;
      if (nonEmpty && picked?.id !== shop.id) {
        setConfirmShop(shop);
        setError(null);
        setOpen(true);
        setOpenCount((c) => c + 1);
        return;
      }
      void applyPick(shop);
    },
    [applyPick, cart?.items.length, picked?.id],
  );

  const close = useCallback(() => {
    setOpen(false);
    setConfirmShop(null);
    afterPickRef.current = null;
  }, []);

  const value = useMemo<ShopPickValue>(
    () => ({ picked, openPicker, requestPick }),
    [picked, openPicker, requestPick],
  );

  return (
    <ShopPickContext.Provider value={value}>
      {children}
      {error ? <Banner tone="error" message={error} /> : null}
      {open ? (
        <ShopPicker
          key={openCount}
          cartNonEmpty={(cart?.items.length ?? 0) > 0}
          busy={busy}
          confirmShop={confirmShop}
          onClose={close}
          onPick={(shop) => void applyPick(shop)}
        />
      ) : null}
    </ShopPickContext.Provider>
  );
}

export function useShopPick(): ShopPickValue {
  const ctx = useContext(ShopPickContext);
  if (!ctx) throw new Error("useShopPick must be used within ShopPickProvider");
  return ctx;
}
