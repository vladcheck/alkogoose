import type { Shop } from "@/api/types";
import { isRecord } from "@/api/guards";

/** LocalStorage key for the buyer's picked shop snapshot. */
export const PICKED_SHOP_KEY = "alkogoose.picked-shop.v1";

export function loadPickedShop(): Shop | null {
  try {
    const raw = localStorage.getItem(PICKED_SHOP_KEY);
    if (!raw) return null;
    const parsed: unknown = JSON.parse(raw);
    if (!isRecord(parsed)) return null;
    const shop = parsed;
    if (typeof shop["id"] !== "string" || typeof shop["name"] !== "string") return null;
    if (typeof shop["address_line"] !== "string") return null;
    return {
      id: shop["id"],
      name: shop["name"],
      address_line: shop["address_line"],
      ...(typeof shop["city"] === "string" ? { city: shop["city"] } : {}),
    };
  } catch {
    return null;
  }
}

export function savePickedShop(shop: Shop): void {
  localStorage.setItem(PICKED_SHOP_KEY, JSON.stringify(shop));
}

export function clearPickedShop(): void {
  localStorage.removeItem(PICKED_SHOP_KEY);
}
