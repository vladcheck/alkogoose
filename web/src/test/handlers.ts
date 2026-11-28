import { http, HttpResponse } from "msw";
import type { HttpHandler } from "msw";
import { setupServer } from "msw/node";
import type {
  Address,
  Cart,
  MeAggregate,
  Occasion,
  Order,
  OrderWithPayment,
  Payment,
  Product,
  Profile,
  Recommendation,
  User,
} from "../api/types";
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
  makeTokens,
  makeUpload,
  makeUserPublic,
} from "./factories";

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
  };
}

export function buildHandlers(state: ServerState): HttpHandler[] {
  return [
    http.post("/v1/auth/register", async ({ request }) => {
      const body = (await request.json()) as { email: string };
      if (!body.email) {
        return HttpResponse.json(
          { code: "bad_request", message: "email required" },
          { status: 400 },
        );
      }
      return HttpResponse.json(makeTokens(makeBuyer(body.email)), { status: 201 });
    }),
    http.post("/v1/auth/login", async ({ request }) => {
      const body = (await request.json()) as { email: string; password: string };
      if (body.email === "bad@example.com") {
        return HttpResponse.json(
          { code: "unauthorized", message: "bad credentials" },
          { status: 401 },
        );
      }
      return HttpResponse.json(makeTokens(makeBuyer(body.email)));
    }),
    http.post("/v1/auth/refresh", async () => HttpResponse.json(makeTokens(state.me.user).refresh)),
    http.post("/v1/auth/logout", () => new HttpResponse(null, { status: 204 })),
    http.get("/v1/me", () => HttpResponse.json(state.me)),
    http.patch("/v1/me", async ({ request }) => {
      const body = (await request.json()) as { full_name?: string };
      return HttpResponse.json({
        ...state.me.profile,
        ...(body.full_name ? { full_name: body.full_name } : {}),
      });
    }),
    http.post("/v1/me/addresses", async ({ request }) => {
      const body = (await request.json()) as { label: string; line: string };
      const addr: Address = makeAddress("a-new", body);
      return HttpResponse.json(addr, { status: 201 });
    }),
    http.delete("/v1/me/addresses/:id", () => new HttpResponse(null, { status: 204 })),
    http.get("/v1/users/:id", ({ params }) =>
      HttpResponse.json(makeUserPublic(String(params["id"]))),
    ),
    http.post("/v1/uploads", () => HttpResponse.json(makeUpload(), { status: 201 })),
    http.delete("/v1/uploads/:id", () => new HttpResponse(null, { status: 204 })),
    http.put("/v1/uploads/:id/blob", () => new HttpResponse(null, { status: 204 })),
    http.post("/v1/uploads/:id/confirm", ({ params }) =>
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
      const body = (await request.json()) as { items: { product_id: string; qty: number }[] };
      state.cart = makeCart(body.items.map((i) => ({ ...i, card: makeProductCard(i.product_id) })));
      return HttpResponse.json(state.cart);
    }),
    http.delete("/v1/cart", () => {
      state.cart = makeCart([]);
      return HttpResponse.json(state.cart);
    }),
    http.post("/v1/vibe/recommendations", () =>
      HttpResponse.json({ items: state.recommendations, request_id: "req-1" }),
    ),
    http.post(
      "/v1/vibe/recommendations/:id/feedback",
      () => new HttpResponse(null, { status: 202 }),
    ),
    http.get("/v1/vibe/occasions", () => HttpResponse.json({ occasions: state.occasions })),
    http.post("/v1/orders", async ({ request }) => {
      const body = (await request.json()) as { address_line: string; slot: string };
      return HttpResponse.json(makeOrder("o-new", body), { status: 201 });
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
      const p = makePayment("pay-1", String(params["id"]));
      return HttpResponse.json({ payment: p, payment_url: "https://pay.example/p/pay-1" });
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
      const body = (await request.json()) as { role: "buyer" | "admin" };
      return HttpResponse.json({ ...state.adminUser.user, roles: [body.role] });
    }),
    http.post("/v1/admin/products", () => HttpResponse.json(makeProduct("p-new"), { status: 201 })),
    http.get("/v1/admin/products", () =>
      HttpResponse.json({ products: state.products, page: makePage(1, 20, state.products.length) }),
    ),
    http.get("/v1/admin/products/:id", ({ params }) =>
      HttpResponse.json(makeProduct(String(params["id"]))),
    ),
    http.patch("/v1/admin/products/:id", async ({ params, request }) => {
      const body = (await request.json()) as Partial<Product>;
      return HttpResponse.json({ ...makeProduct(String(params["id"])), ...body });
    }),
    http.patch("/v1/admin/orders/:id/status", async ({ params, request }) => {
      const body = (await request.json()) as { status: Order["status"] };
      return HttpResponse.json(makeOrder(String(params["id"]), undefined, body.status));
    }),
    http.post("/v1/admin/orders/:id/refund", ({ params }) =>
      HttpResponse.json(makePayment("pay-1", String(params["id"]), "refunded")),
    ),
  ];
}

export const serverState = defaultState();

export const server = setupServer(...buildHandlers(serverState));

export function serverWith(
  overrides: Array<ReturnType<typeof http.get>>,
): ReturnType<typeof setupServer> {
  const s = setupServer(...buildHandlers(defaultState()), ...overrides);
  return s;
}
