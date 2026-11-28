import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it } from "vitest";
import { createClient } from "@/api/client";
import { RequireAuth } from "@/auth/guards";
import { setTestClient, SessionProvider } from "@/auth/session";
import { server } from "@/test/handlers";
import {
  makeAddress,
  makeBuyer,
  makeCart,
  makeCartItem,
  makeMe,
  makeOrder,
  makeOrderWithPayment,
} from "@/test/factories";
import { CheckoutPage } from "@/routes/private/CheckoutPage";

function renderAt(path = "/checkout"): void {
  render(
    <MemoryRouter initialEntries={[path]}>
      <SessionProvider>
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
      </SessionProvider>
    </MemoryRouter>,
  );
}

function authed(): void {
  localStorage.setItem(
    "alkogoose.session.v1",
    JSON.stringify({ access_token: "a", refresh_token: "r" }),
  );
  server.use(http.get("/v1/me", () => HttpResponse.json(makeMe(makeBuyer()))));
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
}

describe("CheckoutPage", () => {
  it("renders form with slots and summary", async () => {
    authed();
    server.use(http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)]))));
    renderAt();
    expect(await screen.findByTestId("checkout-form")).toBeInTheDocument();
    expect(screen.getByText("18:00–20:00")).toBeInTheDocument();
    expect(screen.getByTestId("checkout-summary")).toBeInTheDocument();
  });

  it("uses centered container, hides the form after order creation, shows summary card", async () => {
    const user = userEvent.setup();
    authed();
    server.use(
      http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)]))),
      http.post("/v1/me/addresses", () => HttpResponse.json(makeAddress("a-1"))),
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
    await user.click(screen.getByText("Новый адрес"));
    await user.type(screen.getByLabelText("Название"), "Дом");
    await user.type(screen.getByLabelText("Адрес"), "ул. Ленина, 1");
    await user.click(screen.getByText("Добавить адрес"));
    await waitFor(() =>
      expect(screen.queryByTestId("checkout-new-address")).not.toBeInTheDocument(),
    );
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
      http.post("/v1/me/addresses", () => HttpResponse.json(makeAddress("a-1"))),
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
    await user.click(screen.getByText("Новый адрес"));
    await user.type(screen.getByLabelText("Название"), "Дом");
    await user.type(screen.getByLabelText("Адрес"), "ул. Ленина, 1");
    await user.click(screen.getByText("Добавить адрес"));
    await waitFor(() =>
      expect(screen.queryByTestId("checkout-new-address")).not.toBeInTheDocument(),
    );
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
      http.post("/v1/me/addresses", () => HttpResponse.json(makeAddress("a-1"))),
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
    await user.click(screen.getByText("Новый адрес"));
    await user.type(screen.getByLabelText("Название"), "Дом");
    await user.type(screen.getByLabelText("Адрес"), "ул. Ленина, 1");
    await user.click(screen.getByText("Добавить адрес"));
    await waitFor(() =>
      expect(screen.queryByTestId("checkout-new-address")).not.toBeInTheDocument(),
    );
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
      http.post("/v1/me/addresses", () => HttpResponse.json(makeAddress("a-1"))),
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
    await user.click(screen.getByText("Новый адрес"));
    await user.type(screen.getByLabelText("Название"), "Дом");
    await user.type(screen.getByLabelText("Адрес"), "ул. Ленина, 1");
    await user.click(screen.getByText("Добавить адрес"));
    await waitFor(() =>
      expect(screen.queryByTestId("checkout-new-address")).not.toBeInTheDocument(),
    );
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
      http.post("/v1/me/addresses", () => HttpResponse.json(makeAddress("a-1"))),
      http.post("/v1/orders", () =>
        HttpResponse.json({ code: "unprocessable", message: "пустая корзина" }, { status: 422 }),
      ),
    );
    renderAt();
    await screen.findByTestId("checkout-form");
    await user.click(screen.getByText("Новый адрес"));
    await user.type(screen.getByLabelText("Название"), "Дом");
    await user.type(screen.getByLabelText("Адрес"), "ул. Ленина, 1");
    await user.click(screen.getByText("Добавить адрес"));
    await user.click(screen.getByText("Создать заказ"));
    expect(await screen.findByRole("alert")).toBeInTheDocument();
  });

  it("slot busy shows banner and uses suggested slot", async () => {
    const user = userEvent.setup();
    authed();
    let calls = 0;
    server.use(
      http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)]))),
      http.post("/v1/me/addresses", () => HttpResponse.json(makeAddress("a-1"))),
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
    await user.click(screen.getByText("Новый адрес"));
    await user.type(screen.getByLabelText("Название"), "Дом");
    await user.type(screen.getByLabelText("Адрес"), "ул. Ленина, 1");
    await user.click(screen.getByText("Добавить адрес"));
    await user.click(screen.getByText("Создать заказ"));
    expect(await screen.findByTestId("slot-busy-banner")).toHaveTextContent("12:00–14:00");
    await user.click(screen.getByTestId("use-suggested-slot"));
    await user.click(screen.getByText("Создать заказ"));
    expect(await screen.findByTestId("checkout-pay")).toBeInTheDocument();
    expect(calls).toBe(2);
  });

  it("redirects guests to login", async () => {
    localStorage.clear();
    renderAt();
    expect(await screen.findByTestId("login-page")).toBeInTheDocument();
  });
});
