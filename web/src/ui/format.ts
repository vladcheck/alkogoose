import type { Money } from "../api/types";

export function formatMoney(m: Money): string {
  const major = Math.trunc(m.amount_minor) / 100;
  return new Intl.NumberFormat("ru-RU", {
    style: "currency",
    currency: m.currency,
  }).format(major);
}

export function formatDate(iso: string): string {
  return new Intl.DateTimeFormat("ru-RU").format(new Date(iso));
}

/** Basis points → percent string, e.g. 450 → "4.5%". */
export function abv(bp: number): string {
  return `${(bp / 100).toFixed(1)}%`;
}
