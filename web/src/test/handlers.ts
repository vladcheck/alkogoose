import { isRecord } from "@/api/guards";
import { http, HttpResponse } from "msw";
import type { HttpHandler } from "msw";
import { setupServer } from "msw/node";
import type {
  Cart,
  MeAggregate,
  Occasion,
  Order,
  OrderWithPayment,
  Payment,
  Product,
  Profile,
  Recommendation,
  Shop,
  User,
} from "@/api/types";
import {
  makeAddress,
  makeAdminUser,
  makeBuyer,
  makeCart,
  makeMediaConfirm,
  makeMe,
  makeOccasions,
  makeOrder,
  makeOrderWithPayment,
  makePage,
  makePayment,
  makeProduct,
  makeProductCard,
  makeProductDetail,
  makeProfile,
  makeRecommendations,
  makeShop,
  makeTokens,
  makeUpload,
  makeUserPublic,
} from "@/test/factories";

function stringField(body: unknown, key: string): string | undefined {
  return isRecord(body) && typeof body[key] === "string" ? body[key] : undefined;
}

function isCartItem(value: unknown): value is { product_id: string; qty: number } {
  return (
    isRecord(value) && typeof value["product_id"] === "string" && typeof value["qty"] === "number"
  );
}

function isOrderStatus(value: unknown): value is Order["status"] {
  return (
    value === "created" ||
    value === "payment_pending" ||
    value === "paid" ||
    value === "delivering" ||
    value === "delivered" ||
    value === "cancelled"
  );
}

function isRole(value: unknown): value is "buyer" | "admin" {
  return value === "buyer" || value === "admin";
}

function isMoney(value: unknown): value is { amount_minor: number; currency: string } {
  return (
    isRecord(value) &&
    typeof value["amount_minor"] === "number" &&
    typeof value["currency"] === "string"
  );
}

function isStringArray(value: unknown): value is string[] {
  if (!Array.isArray(value)) return false;
  for (const item of value) {
    const entry: unknown = item;
    if (typeof entry !== "string") return false;
  }
  return true;
}

function productPatchFrom(body: Record<string, unknown>): Partial<Product> {
  const patch: Partial<Product> = {};
  if (typeof body["name"] === "string") patch.name = body["name"];
  if (typeof body["description"] === "string") patch.description = body["description"];
  if (typeof body["brand"] === "string") patch.brand = body["brand"];
  if (typeof body["abv_bp"] === "number") patch.abv_bp = body["abv_bp"];
  if (typeof body["volume_ml"] === "number") patch.volume_ml = body["volume_ml"];
  if (typeof body["vintage_year"] === "number") patch.vintage_year = body["vintage_year"];
  if (typeof body["in_stock"] === "boolean") patch.in_stock = body["in_stock"];
  if (isMoney(body["price"])) patch.price = body["price"];
  if (isStringArray(body["tags"])) patch.tags = body["tags"];
  if (isStringArray(body["photo_urls"])) patch.photo_urls = body["photo_urls"];
  return patch;
}

export interface ServerState {
  me: MeAggregate;
  adminUser: { user: User; profile: Profile };
  orders: OrderWithPayment[];
  products: Product[];
  users: User[];
  cart: Cart;
  recommendations: Recommendation[];
  occasions: Occasion[];
  payment: Payment;
  shops: Shop[];
}

export function defaultState(): ServerState {
  const buyer = makeBuyer();
  const me = { ...makeMe(buyer), addresses: [makeAddress("a-1")] };
  return {
    me,
    adminUser: { user: makeAdminUser(), profile: makeProfile("u-admin") },
    orders: [makeOrderWithPayment("o-1")],
    products: [makeProduct("p-1")],
    users: [buyer, makeAdminUser()],
    cart: me.cart,
    recommendations: makeRecommendations(),
    occasions: makeOccasions(),
    payment: makePayment("pay-1", "o-1"),
    shops: [makeShop("s-center"), makeShop("s-north"), makeShop("s-south")],
  };
}

export function buildHandlers(state: ServerState): HttpHandler[] {
  return [
    http.post("/v1/auth/register", async ({ request }) => {
      const body: unknown = await request.json();
      const email = stringField(body, "email");
      if (!email) {
        return HttpResponse.json(
          { code: "bad_request", message: "email required" },
          { status: 400 },
        );
      }
      return HttpResponse.json(makeTokens(makeBuyer(email)), { status: 201 });
    }),
    http.post("/v1/auth/login", async ({ request }) => {
      const body: unknown = await request.json();
      const email = stringField(body, "email");
      if (email === "bad@example.com") {
        return HttpResponse.json(
          { code: "unauthorized", message: "bad credentials" },
          { status: 401 },
        );
      }
      return HttpResponse.json(makeTokens(makeBuyer(email)));
    }),
    http.post("/v1/auth/refresh", async () => HttpResponse.json(makeTokens(state.me.user).refresh)),
    http.post("/v1/auth/logout", () => new HttpResponse(null, { status: 204 })),
    http.get("/v1/me", () => HttpResponse.json(state.me)),
    http.patch("/v1/me", async ({ request }) => {
      const body: unknown = await request.json();
      const fullName = stringField(body, "full_name");
      return HttpResponse.json({
        ...state.me.profile,
        ...(fullName ? { full_name: fullName } : {}),
      });
    }),
    http.delete("/v1/me/addresses/:id", () => new HttpResponse(null, { status: 204 })),
    http.get("/v1/users/:id", ({ params }) =>
      HttpResponse.json(makeUserPublic(String(params["id"]))),
    ),
    http.post("/v1/uploads", () => HttpResponse.json(makeUpload(), { status: 201 })),
    http.delete("/v1/uploads/:id", () => new HttpResponse(null, { status: 204 })),
    http.put("/v1/uploads/:id/blob", ({ params }) =>
      HttpResponse.json(makeMediaConfirm(String(params["id"]))),
    ),
    http.get("/v1/catalog", () =>
      HttpResponse.json({
        items: [makeProductCard("p-1")],
        page: makePage(1, 20, 1),
      }),
    ),
    http.get("/v1/catalog/:id", ({ params }) =>
      HttpResponse.json(makeProductDetail(String(params["id"]))),
    ),
    http.get("/v1/cart", () => HttpResponse.json(state.cart)),
    http.put("/v1/cart", async ({ request }) => {
      const body: unknown = await request.json();
      if (!isRecord(body) || !Array.isArray(body["items"])) {
        return HttpResponse.json(
          { code: "bad_request", message: "items must be an array" },
          { status: 400 },
        );
      }
      const rawItems: unknown = body["items"];
      const items: { product_id: string; qty: number }[] = [];
      if (Array.isArray(rawItems)) {
        for (const rawItem of rawItems) {
          const item: unknown = rawItem;
          // Live rejects malformed lines and unknown products with 400
          // instead of silently dropping them.
          if (!isCartItem(item)) {
            return HttpResponse.json(
              { code: "bad_request", message: "invalid cart line" },
              { status: 400 },
            );
          }
          if (item.product_id.startsWith("unknown-")) {
            return HttpResponse.json(
              { code: "unknown_product", message: `unknown product: ${item.product_id}` },
              { status: 400 },
            );
          }
          items.push(item);
        }
      }
      const shopId = typeof body["shop_id"] === "string" ? body["shop_id"] : undefined;
      state.cart = makeCart(
        items.map((i) => ({ ...i, card: makeProductCard(i.product_id) })),
        shopId ?? state.cart.shop_id ?? undefined,
      );
      return HttpResponse.json(state.cart);
    }),
    http.delete("/v1/cart", () => {
      state.cart = makeCart([]);
      return HttpResponse.json(state.cart);
    }),
    http.post("/v1/cart/sync", () =>
      HttpResponse.json({
        shop_id: state.cart.shop_id ?? null,
        before: [],
        after: [],
        changes: [],
        cart: state.cart,
      }),
    ),
    http.put("/v1/cart/shop", async ({ request }) => {
      const body: unknown = await request.json();
      const shopId = isRecord(body) && typeof body["shop_id"] === "string" ? body["shop_id"] : "";
      state.cart = makeCart([], shopId || undefined);
      return HttpResponse.json(state.cart);
    }),
    http.get("/v1/shops", ({ request }) => {
      const q = new URL(request.url).searchParams.get("q")?.toLowerCase() ?? "";
      const limit = Number(new URL(request.url).searchParams.get("limit") ?? "20") || 20;
      const matched = state.shops.filter(
        (s) => !q || s.name.toLowerCase().includes(q) || s.address_line.toLowerCase().includes(q),
      );
      return HttpResponse.json({ shops: matched.slice(0, limit) });
    }),
    http.post("/v1/vibe/recommendations", () =>
      HttpResponse.json({
        items: state.recommendations,
        request_id: "req-1",
        status: "matched",
        summary: ["Уютный вечер"],
      }),
    ),
    http.post(
      "/v1/vibe/recommendations/:id/feedback",
      () => new HttpResponse(null, { status: 202 }),
    ),
    http.get("/v1/vibe/occasions", () => HttpResponse.json({ occasions: state.occasions })),
    http.post("/v1/orders", async ({ request }) => {
      const body: unknown = await request.json();
      const slot = stringField(body, "slot");
      // Conflict sentinels mirror the live 409 shapes so the create-path
      // conflict UI has default-MSW coverage (no per-test server.use needed).
      if (slot === "slot-busy-sentinel") {
        return HttpResponse.json(
          {
            code: "slot_busy",
            message: "slot is busy",
            suggested_slot: "18:00–20:00",
          },
          { status: 409 },
        );
      }
      if (slot === "stock-conflict-sentinel") {
        return HttpResponse.json(
          {
            code: "stock_conflict",
            message: "insufficient stock",
            dead_lines: [{ product_id: "p-1", name: "Виски", want: 2, have: 0 }],
          },
          { status: 409 },
        );
      }
      return HttpResponse.json(
        makeOrder("o-new", {
          address_line: stringField(body, "address_line"),
          slot,
        }),
        { status: 201 },
      );
    }),
    http.get("/v1/orders", () =>
      HttpResponse.json({ orders: state.orders, page: makePage(1, 20, state.orders.length) }),
    ),
    http.get("/v1/orders/:id", ({ params }) =>
      HttpResponse.json(makeOrderWithPayment(String(params["id"]))),
    ),
    http.post("/v1/orders/:id/cancel", ({ params }) =>
      HttpResponse.json(makeOrder(String(params["id"]), undefined, "cancelled")),
    ),
    http.post("/v1/orders/:id/pay", ({ params }) => {
      if (params["id"] === "o-pay-stock") {
        return HttpResponse.json(
          {
            code: "stock_conflict",
            message: "insufficient stock",
            dead_lines: [{ product_id: "p-1", name: "Виски", want: 2, have: 0 }],
          },
          { status: 409 },
        );
      }
      const p = makePayment("pay-1", String(params["id"]));
      return HttpResponse.json({ payment: p, payment_url: "https://pay.example/p/pay-1" });
    }),
    http.post("/v1/orders/:id/recreate", ({ params }) => {
      if (params["id"] === "o-recreate-busy") {
        return HttpResponse.json(
          { code: "slot_busy", message: "slot is busy", suggested_slot: "18:00–20:00" },
          { status: 409 },
        );
      }
      if (params["id"] === "o-recreate-stock") {
        return HttpResponse.json(
          {
            code: "stock_conflict",
            message: "insufficient stock",
            dead_lines: [{ product_id: "p-9", name: "Коньяк", want: 2, have: 0 }],
          },
          { status: 409 },
        );
      }
      return HttpResponse.json(makeOrder("o-recreated"), { status: 201 });
    }),
    http.get("/v1/admin/users", () =>
      HttpResponse.json({ users: state.users, page: makePage(1, 20, state.users.length) }),
    ),
    http.get("/v1/admin/users/:id", ({ params }) => {
      const id = String(params["id"]);
      return HttpResponse.json({
        user: state.adminUser.user,
        profile: { ...state.adminUser.profile, id },
      });
    }),
    http.post("/v1/admin/users/:id/roles", async ({ request }) => {
      const body: unknown = await request.json();
      const role = isRecord(body) && isRole(body["role"]) ? body["role"] : "buyer";
      return HttpResponse.json({ ...state.adminUser.user, roles: [role] });
    }),
    http.post("/v1/admin/products", () => HttpResponse.json(makeProduct("p-new"), { status: 201 })),
    http.get("/v1/admin/products", () =>
      HttpResponse.json({ products: state.products, page: makePage(1, 20, state.products.length) }),
    ),
    http.get("/v1/admin/products/:id", ({ params }) =>
      HttpResponse.json(makeProduct(String(params["id"]))),
    ),
    http.patch("/v1/admin/products/:id", async ({ params, request }) => {
      const body: unknown = await request.json();
      const patch = isRecord(body) ? productPatchFrom(body) : {};
      return HttpResponse.json({ ...makeProduct(String(params["id"])), ...patch });
    }),
    http.patch("/v1/admin/orders/:id/status", async ({ params, request }) => {
      const body: unknown = await request.json();
      const status = isRecord(body) && isOrderStatus(body["status"]) ? body["status"] : "created";
      return HttpResponse.json(makeOrder(String(params["id"]), undefined, status));
    }),
    http.post("/v1/admin/orders/:id/refund", ({ params }) =>
      HttpResponse.json(makePayment("pay-1", String(params["id"]), "refunded")),
    ),
  ];
}

export const serverState = defaultState();

export const server = setupServer(...buildHandlers(serverState));

export function resetServerState(): void {
  Object.assign(serverState, defaultState());
}

export function serverWith(
  overrides: Array<ReturnType<typeof http.get>>,
): ReturnType<typeof setupServer> {
  const s = setupServer(...buildHandlers(defaultState()), ...overrides);
  return s;
}
