import { render, screen } from "@testing-library/react";
import type { RenderResult } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { beforeEach, describe, expect, it } from "vitest";
import { createClient } from "@/api/client";
import { RequireAuth } from "@/auth/guards";
import { setTestClient, SessionProvider } from "@/auth/session";
import { server } from "@/test/handlers";
import { makeBuyer, makeCart, makeCartItem, makeMe, makeOrder, makeShop } from "@/test/factories";
import { PICKED_SHOP_KEY } from "@/shop/pickedShop";
import { ShopPickProvider } from "@/shop/ShopPickContext";
import { CheckoutPage } from "@/routes/private/CheckoutPage";

const PENDING_KEY = "checkout:pending-order-id";

function renderCheckout(path = "/checkout"): RenderResult {
  return render(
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

describe("R2 checkout pending-order recovery (flows N1)", () => {
  it("persists created orderId and recovers the pay block on remount", async () => {
    const user = userEvent.setup();
    authed();
    server.use(
      http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)]))),
      http.post("/v1/orders", () => HttpResponse.json(makeOrder("o-pending"))),
      http.get("/v1/orders/o-pending", () =>
        HttpResponse.json({
          ...makeOrder("o-pending"),
          payment: {
            id: "pay-1",
            order_id: "o-pending",
            provider: "stub",
            status: "pending",
            amount: { amount_minor: 100, currency: "RUB" },
            created_at: "2026-11-03T00:00:00Z",
          },
        }),
      ),
    );
    const { unmount } = renderCheckout();
    await screen.findByTestId("checkout-form");
    await user.click(screen.getByText("Создать заказ"));
    expect(await screen.findByTestId("checkout-pay")).toBeInTheDocument();
    expect(sessionStorage.getItem(PENDING_KEY)).toBe("o-pending");
    unmount();
    // Remount = reload: pay block must come back without a submittable form.
    renderCheckout();
    expect(await screen.findByTestId("checkout-pay")).toBeInTheDocument();
    expect(screen.queryByTestId("checkout-form")).not.toBeInTheDocument();
  });

  it("disables submit while a create is in flight", async () => {
    const user = userEvent.setup();
    authed();
    const { promise: gated, resolve: resolveCreate } = Promise.withResolvers<Response>();
    server.use(
      http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)]))),
      http.post("/v1/orders", () => gated),
    );
    renderCheckout();
    await screen.findByTestId("checkout-form");
    const submit = screen.getByText("Создать заказ").closest("button")!;
    await user.click(screen.getByText("Создать заказ"));
    expect(submit.disabled).toBe(true);
    resolveCreate(HttpResponse.json(makeOrder("o-1")));
    expect(await screen.findByTestId("checkout-pay")).toBeInTheDocument();
  });

  it("slot_busy shows a single banner (no stacked generic error)", async () => {
    const user = userEvent.setup();
    authed();
    server.use(
      http.get("/v1/cart", () => HttpResponse.json(makeCart([makeCartItem("p-1", 1)]))),
      http.post("/v1/orders", () =>
        HttpResponse.json(
          { code: "slot_busy", message: "busy", suggested_slot: "14:00–16:00" },
          { status: 409 },
        ),
      ),
    );
    renderCheckout();
    await screen.findByTestId("checkout-form");
    await user.click(screen.getByText("Создать заказ"));
    expect(await screen.findByTestId("slot-busy-banner")).toBeInTheDocument();
    const alerts = screen.getAllByRole("alert");
    expect(alerts).toHaveLength(1);
  });
});
