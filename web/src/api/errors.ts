import { ApiError } from "@/api/client";

/** Shown whenever the failure carries no user-facing contract (5xx, DB leaks, unknown codes). */
export const GENERIC_ERROR = "Что-то пошло не так. Попробуйте ещё раз.";
export const NETWORK_ERROR = "Нет соединения. Проверьте интернет и попробуйте ещё раз.";

/** Server codes with a stable user-facing meaning → Russian text (never the raw message). */
const FRIENDLY_BY_CODE: Record<string, string> = {
  slot_busy: "Слот занят — выберите другое время",
  stock_conflict: "Часть товаров уже разобрали — проверьте корзину",
  insufficient_stock: "Не хватает остатка для части позиций",
  out_of_stock: "Товар закончился",
  no_shop: "Сначала выберите магазин",
  shop_conflict: "Корзина принадлежит другому магазину — выберите его или очистите корзину",
  underage: "Регистрация доступна только с 18 лет",
  invalid_credentials: "Неверный email или пароль",
  unauthorized: "Неверный email или пароль",
  email_taken: "Такой email уже зарегистрирован",
  forbidden: "Нет доступа",
  not_found: "Не найдено",
  validation: "Проверьте введённые данные",
};

/** Fragments that mark a message as server/DB internals, never shown verbatim. */
const LEAK_RE =
  /ERROR:|SQLSTATE|does not exist|relation "|column "|pg_attribute|postgres|syntax error|ECONNREFUSED|ENOTFOUND|panic:|goroutine|\bnull\b.*constraint/i;

/** Bare transport fallback (`HTTP 400`) carries no user-facing meaning. */
const BARE_HTTP_RE = /^HTTP \d{3}$/;

/**
 * User-facing text for any failure. Unknown codes and leaked internals map to
 * {@link GENERIC_ERROR}; only mapped contract codes produce specific text.
 */
export function friendlyError(e: unknown, fallback: string = GENERIC_ERROR): string {
  if (e instanceof ApiError) {
    const mapped = FRIENDLY_BY_CODE[e.code];
    if (mapped) return mapped;
    // R3-N1: `bad_request` (e.g. admin negative price) carries a clear
    // server reason — surface it verbatim unless it is empty, a bare
    // transport fallback, or leaked internals (those stay generic).
    if (e.code === "bad_request") {
      const msg = typeof e.message === "string" ? e.message.trim() : "";
      if (msg && !BARE_HTTP_RE.test(msg) && !LEAK_RE.test(msg)) return e.message;
      return fallback;
    }
    if (e.status === 401) return "Сессия истекла. Войдите снова.";
    if (e.status === 403) return FRIENDLY_BY_CODE["forbidden"] ?? fallback;
    if (e.status === 404) return FRIENDLY_BY_CODE["not_found"] ?? fallback;
    if (typeof e.message === "string" && LEAK_RE.test(e.message)) return fallback;
    return fallback;
  }
  if (e instanceof TypeError) return NETWORK_ERROR;
  if (e instanceof Error) {
    if (!e.message) return fallback;
    if (LEAK_RE.test(e.message)) return fallback;
    return e.message;
  }
  return fallback;
}
