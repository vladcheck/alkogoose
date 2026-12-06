import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { beforeEach, describe, expect, it } from "vitest";
import { createClient } from "@/api/client";
import { RequireAuth } from "@/auth/guards";
import { isRecord } from "@/api/guards";
import { setTestClient, SessionProvider } from "@/auth/session";
import { server } from "@/test/handlers";
import {
  makeBuyer,
  makeCart,
  makeCartItem,
  makeMe,
  makeOrder,
  makeOrderWithPayment,
  makeShop,
} from "@/test/factories";
import { PICKED_SHOP_KEY } from "@/shop/pickedShop";
import { ShopPickProvider } from "@/shop/ShopPickContext";
import { CheckoutPage } from "@/routes/private/CheckoutPage";

function renderAt(path = "/checkout"): void {
  render(
    <MemoryRouter initialEntries={[path]}>
      <SessionProvider>
        <ShopPickProvider>
          <Routes>
            <Route path="/login" element={<div data-testid="login-page" />} />
            <Route path="/cart" element={<div data-testid="cart-page" />} />
            <Route path="/orders/:id" element={<div data-testid="order-page" />} />
            <Route
              path="/checkout"
              element={
                <RequireAuth>
                  <CheckoutPage />
                </RequireAuth>
              }
            />
          </Routes>
        </ShopPickProvider>
      </SessionProvider>
    </MemoryRouter>,
  );
}

function authed(): void {
  localStorage.setItem(
    "alkogoose.session.v1",
    JSON.stringify({ access_token: "a", refresh_token: "r" }),
  );
  localStorage.setItem(PICKED_SHOP_KEY, JSON.stringify(makeShop("s-center")));
  server.use(http.get("/v1/me", () => HttpResponse.json(makeMe(makeBuyer()))));
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
}

beforeEach(() => {
  sessionStorage.clear();
  localStorage.removeItem(PICKED_SHOP_KEY);
});

describe("CheckoutPage", () => {
  it("renders form with slots and summary", async () => {
    authed();
    server.use(http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)]))));
    renderAt();
    expect(await screen.findByTestId("checkout-form")).toBeInTheDocument();
    expect(screen.getByText("18:00–20:00")).toBeInTheDocument();
    expect(screen.getByTestId("checkout-summary")).toBeInTheDocument();
  });

  it("shows picked shop address read-only and pickup window, no address form", async () => {
    authed();
    server.use(http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)]))));
    renderAt();
    expect(await screen.findByTestId("checkout-form")).toBeInTheDocument();
    expect(screen.getByTestId("checkout-shop-address")).toHaveTextContent("Tverskaya");
    expect(screen.getByTestId("checkout-shop-address")).toHaveTextContent(
      "ул. Тверская, 12, Москва",
    );
    expect(screen.getByLabelText("Окно самовывоза")).toBeInTheDocument();
    expect(screen.queryByText("Новый адрес")).not.toBeInTheDocument();
    expect(screen.queryByLabelText("Название")).not.toBeInTheDocument();
  });

  it("prompts to pick a shop when none is picked", async () => {
    authed();
    localStorage.removeItem(PICKED_SHOP_KEY);
    server.use(http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)]))));
    const user = userEvent.setup();
    renderAt();
    expect(await screen.findByTestId("checkout-pick-shop")).toBeInTheDocument();
    expect(screen.queryByTestId("checkout-form")).not.toBeInTheDocument();
    await user.click(screen.getByText("Выбрать магазин"));
    expect(await screen.findByTestId("shop-picker")).toBeInTheDocument();
  });

  it("creates the order with the pickup slot only (address comes from the shop)", async () => {
    const user = userEvent.setup();
    authed();
    const postBodies: unknown[] = [];
    server.use(
      http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)]))),
      http.post("/v1/orders", async ({ request }) => {
        const body: unknown = await request.json();
        postBodies.push(body);
        return HttpResponse.json(makeOrder("o-new"));
      }),
    );
    renderAt();
    await screen.findByTestId("checkout-form");
    await user.click(screen.getByText("Создать заказ"));
    expect(await screen.findByTestId("checkout-pay")).toBeInTheDocument();
    expect(postBodies).toHaveLength(1);
    // No address travels on the order path; the snapshot comes from the shop.
    expect(isRecord(postBodies[0]) && postBodies[0]["slot"]).toBe("10:00–12:00");
    expect(isRecord(postBodies[0]) && "address_line" in postBodies[0]).toBe(false);
  });

  it("uses centered container, hides the form after order creation, shows summary card", async () => {
    const user = userEvent.setup();
    authed();
    server.use(
      http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)]))),
      http.post("/v1/orders", () => HttpResponse.json(makeOrder("o-new"))),
      http.post("/v1/orders/o-new/pay", () =>
        HttpResponse.json({
          payment: {
            id: "pay-1",
            order_id: "o-new",
            provider: "stub",
            status: "pending",
            amount: { amount_minor: 299900, currency: "RUB" },
            created_at: "2026-11-03T00:00:00Z",
          },
          payment_url: "https://pay.example/p/pay-1",
        }),
      ),
    );
    renderAt();
    await screen.findByTestId("checkout-form");
    expect(document.querySelector(".checkout-page")).not.toBeNull();
    expect(document.querySelector("form.checkout-form")).not.toBeNull();
    expect(document.querySelector(".checkout-address-row")).not.toBeNull();
    expect(document.querySelector(".checkout-total")).not.toBeNull();
    await user.click(screen.getByText("Создать заказ"));
    expect(await screen.findByTestId("checkout-pay")).toBeInTheDocument();
    expect(screen.queryByTestId("checkout-form")).not.toBeInTheDocument();
    const summary = document.querySelector(".order-summary");
    expect(summary).not.toBeNull();
    expect(summary).toHaveTextContent("Номер заказа:");
    expect(summary?.querySelector(".checkout-order-id")).toHaveTextContent("o-new");
    expect(summary?.querySelector(".checkout-pay-row")).not.toBeNull();
    expect(summary?.querySelector(".checkout-total")).not.toBeNull();
    await user.click(screen.getByText("Оплатить (stub)"));
    expect(await screen.findByText("Я оплатил")).toBeInTheDocument();
    expect(screen.queryByText("https://pay.example/p/pay-1")).not.toBeInTheDocument();
  });

  it("redirects to cart when cart is empty", async () => {
    authed();
    server.use(http.get("/v1/cart", () => HttpResponse.json(makeCart([]))));
    renderAt();
    expect(await screen.findByTestId("cart-page")).toBeInTheDocument();
  });

  it("explains an emptied cart between checkout and order creation", async () => {
    authed();
    const user = userEvent.setup();
    server.use(
      http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)]))),
      http.post("/v1/orders", () =>
        HttpResponse.json({ code: "unprocessable", message: "cart is empty" }, { status: 422 }),
      ),
    );
    renderAt();
    const submit = await screen.findByRole("button", { name: "Создать заказ" });
    await user.click(submit);
    expect(await screen.findByRole("alert")).toHaveTextContent("Наличие изменилось");
    expect(submit).toBeDisabled();
    await user.click(screen.getByRole("link", { name: "Вернуться в корзину" }));
    expect(await screen.findByTestId("cart-page")).toBeInTheDocument();
  });

  it("shows error when cart load fails", async () => {
    authed();
    server.use(
      http.get("/v1/cart", () =>
        HttpResponse.json({ code: "internal", message: "сбой" }, { status: 500 }),
      ),
    );
    renderAt();
    expect(await screen.findByRole("alert")).toBeInTheDocument();
  });

  it("creates order then pays and confirms redirect", async () => {
    const user = userEvent.setup();
    authed();
    server.use(
      http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)]))),
      http.post("/v1/orders", () => HttpResponse.json(makeOrder("o-new"))),
      http.post("/v1/orders/o-new/pay", () =>
        HttpResponse.json({
          payment: {
            id: "pay-1",
            order_id: "o-new",
            provider: "stub",
            status: "pending",
            amount: { amount_minor: 299900, currency: "RUB" },
            created_at: "2026-11-03T00:00:00Z",
          },
          payment_url: "https://pay.example/p/pay-1",
        }),
      ),
      http.get("/v1/orders/o-new", () =>
        HttpResponse.json({
          ...makeOrder("o-new"),
          payment: { id: "pay-1", status: "succeeded", provider: "stub" },
          status: "paid",
        }),
      ),
    );
    renderAt();
    await screen.findByTestId("checkout-form");
    await user.click(screen.getByText("Создать заказ"));
    expect(await screen.findByTestId("checkout-pay")).toBeInTheDocument();
    await user.click(screen.getByText("Оплатить (stub)"));
    expect(await screen.findByText("Я оплатил")).toBeInTheDocument();
    expect(screen.queryByText("https://pay.example/p/pay-1")).not.toBeInTheDocument();
    await user.click(screen.getByText("Я оплатил"));
    expect(await screen.findByTestId("order-page")).toBeInTheDocument();
  });

  it("stops polling once the order is paid", { timeout: 20000 }, async () => {
    const user = userEvent.setup();
    authed();
    let polls = 0;
    server.use(
      http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)]))),
      http.post("/v1/orders", () => HttpResponse.json(makeOrder("o-new"))),
      http.post("/v1/orders/o-new/pay", () =>
        HttpResponse.json({
          payment: {
            id: "pay-1",
            order_id: "o-new",
            provider: "stub",
            status: "pending",
            amount: { amount_minor: 299900, currency: "RUB" },
            created_at: "2026-11-03T00:00:00Z",
          },
          payment_url: "https://pay.example/p/pay-1",
        }),
      ),
      http.get("/v1/orders/o-new", () => {
        polls += 1;
        return polls < 2
          ? HttpResponse.json(makeOrderWithPayment("o-new"))
          : HttpResponse.json({
              ...makeOrder("o-new"),
              payment: { id: "pay-1", status: "succeeded", provider: "stub" },
              status: "paid",
            });
      }),
    );
    renderAt();
    await screen.findByTestId("checkout-form");
    await user.click(screen.getByText("Создать заказ"));
    expect(await screen.findByTestId("checkout-pay")).toBeInTheDocument();
    await user.click(screen.getByText("Оплатить (stub)"));
    expect(await screen.findByText("Я оплатил")).toBeInTheDocument();
    expect(screen.queryByText("https://pay.example/p/pay-1")).not.toBeInTheDocument();
    await user.click(screen.getByText("Я оплатил"));
    expect(
      await screen.findByTestId("order-page", undefined, { timeout: 5000 }),
    ).toBeInTheDocument();
    expect(polls).toBe(2);
  });

  it("shows error after three unpaid polls", { timeout: 20000 }, async () => {
    const user = userEvent.setup();
    authed();
    let polls = 0;
    server.use(
      http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)]))),
      http.post("/v1/orders", () => HttpResponse.json(makeOrder("o-new"))),
      http.post("/v1/orders/o-new/pay", () =>
        HttpResponse.json({
          payment: {
            id: "pay-1",
            order_id: "o-new",
            provider: "stub",
            status: "pending",
            amount: { amount_minor: 299900, currency: "RUB" },
            created_at: "2026-11-03T00:00:00Z",
          },
          payment_url: "https://pay.example/p/pay-1",
        }),
      ),
      http.get("/v1/orders/o-new", () => {
        polls += 1;
        return HttpResponse.json(makeOrderWithPayment("o-new"));
      }),
    );
    renderAt();
    await screen.findByTestId("checkout-form");
    await user.click(screen.getByText("Создать заказ"));
    expect(await screen.findByTestId("checkout-pay")).toBeInTheDocument();
    await user.click(screen.getByText("Оплатить (stub)"));
    expect(await screen.findByText("Я оплатил")).toBeInTheDocument();
    expect(screen.queryByText("https://pay.example/p/pay-1")).not.toBeInTheDocument();
    await user.click(screen.getByText("Я оплатил"));
    expect(
      await screen.findByText("Оплата пока не подтверждена, попробуйте позже", undefined, {
        timeout: 5000,
      }),
    ).toBeInTheDocument();
    expect(polls).toBe(3);
  });

  it("shows inline error when creating order fails", async () => {
    const user = userEvent.setup();
    authed();
    server.use(
      http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)]))),
      http.post("/v1/orders", () =>
        HttpResponse.json({ code: "unprocessable", message: "пустая корзина" }, { status: 422 }),
      ),
    );
    renderAt();
    await screen.findByTestId("checkout-form");
    await user.click(screen.getByText("Создать заказ"));
    expect(await screen.findByRole("alert")).toBeInTheDocument();
  });

  it("slot busy shows banner and uses suggested slot", async () => {
    const user = userEvent.setup();
    authed();
    let calls = 0;
    server.use(
      http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)]))),
      http.post("/v1/orders", () => {
        calls += 1;
        if (calls === 1) {
          return HttpResponse.json(
            { code: "slot_busy", message: "slot is busy", suggested_slot: "12:00–14:00" },
            { status: 409 },
          );
        }
        return HttpResponse.json(makeOrder("o-new"));
      }),
    );
    renderAt();
    await screen.findByTestId("checkout-form");
    await user.click(screen.getByText("Создать заказ"));
    expect(await screen.findByTestId("slot-busy-banner")).toHaveTextContent("12:00–14:00");
    await user.click(screen.getByTestId("use-suggested-slot"));
    await user.click(screen.getByText("Создать заказ"));
    expect(await screen.findByTestId("checkout-pay")).toBeInTheDocument();
    expect(calls).toBe(2);
  });

  it("refuses to create when the cart belongs to another shop", async () => {
    const user = userEvent.setup();
    authed();
    let orders = 0;
    let shopPuts = 0;
    server.use(
      http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)], "s-north"))),
      http.put("/v1/cart/shop", () => {
        shopPuts += 1;
        return HttpResponse.json(makeCart([], "s-center"));
      }),
      http.post("/v1/orders", () => {
        orders += 1;
        return HttpResponse.json(makeOrder("o-new"));
      }),
    );
    renderAt();
    await screen.findByTestId("checkout-form");
    await user.click(screen.getByText("Создать заказ"));
    expect(await screen.findByRole("alert")).toHaveTextContent("принадлежит другому магазину");
    expect(orders).toBe(0);
    expect(shopPuts).toBe(0);
    expect(screen.queryByTestId("checkout-pay")).not.toBeInTheDocument();
  });

  it("skips rebind when the cart is already bound to the picked shop", async () => {
    const user = userEvent.setup();
    authed();
    let shopPuts = 0;
    server.use(
      http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)], "s-center"))),
      http.put("/v1/cart/shop", () => {
        shopPuts += 1;
        return HttpResponse.json(makeCart([], "s-center"));
      }),
      http.post("/v1/orders", () => HttpResponse.json(makeOrder("o-new"))),
    );
    renderAt();
    await screen.findByTestId("checkout-form");
    await user.click(screen.getByText("Создать заказ"));
    expect(await screen.findByTestId("checkout-pay")).toBeInTheDocument();
    expect(shopPuts).toBe(0);
  });

  it("pay-time stock conflict names lines and links to the order", async () => {
    const user = userEvent.setup();
    authed();
    server.use(
      http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)]))),
      http.post("/v1/orders", () => HttpResponse.json(makeOrder("o-new"))),
      http.post("/v1/orders/o-new/pay", () =>
        HttpResponse.json(
          {
            code: "stock_conflict",
            message: "insufficient stock: first successful payment wins",
            dead_lines: [{ product_id: "p-1", name: "Виски" }],
          },
          { status: 409 },
        ),
      ),
    );
    renderAt();
    await screen.findByTestId("checkout-form");
    await user.click(screen.getByText("Создать заказ"));
    expect(await screen.findByTestId("checkout-pay")).toBeInTheDocument();
    await user.click(screen.getByText("Оплатить (stub)"));
    expect(await screen.findByTestId("checkout-stock-conflict")).toBeInTheDocument();
    expect(screen.getByTestId("checkout-stock-conflict")).toHaveTextContent("Виски");
    expect(screen.getByTestId("checkout-conflict-order-link")).toHaveAttribute(
      "href",
      "/orders/o-new",
    );
  });

  it("redirects guests to login", async () => {
    localStorage.clear();
    renderAt();
    expect(await screen.findByTestId("login-page")).toBeInTheDocument();
  });
});
