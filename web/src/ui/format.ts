import { format } from "date-fns";
import { ru } from "date-fns/locale/ru";
import type { Money } from "@/api/types";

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

/**
 * Human Russian account-creation date, e.g. "15 января 2026". Invalid/empty input → "" (callers
 * render nothing instead of a broken date).
 */
export function formatAccountDate(iso: string): string {
  if (!iso) return "";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "";
  return format(date, "d MMMM yyyy", { locale: ru });
}

/** Basis points → percent string, e.g. 450 → "4.5%". */
export function abv(bp: number, mode?: "unknown" | "exact" | "max"): string {
  const value = (bp / 100).toFixed(bp % 10 === 0 ? 1 : 2);
  return `${mode === "max" ? "до " : ""}${value}%`;
}
