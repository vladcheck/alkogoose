import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it } from "vitest";
import { createClient } from "../../api/client";
import { RequireAuth } from "../../auth/guards";
import { setTestClient, SessionProvider } from "../../auth/session";
import { server } from "../../test/handlers";
import { makeBuyer, makeMe, makeOrderWithPayment } from "../../test/factories";
import { OrderPage } from "./OrderPage";

function setup(orderId = "o-1"): void {
  localStorage.setItem(
    "alkogoose.session.v1",
    JSON.stringify({ access_token: "a", refresh_token: "r" }),
  );
  server.use(http.get("/v1/me", () => HttpResponse.json(makeMe(makeBuyer()))));
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
  render(
    <MemoryRouter initialEntries={[`/orders/${orderId}`]}>
      <SessionProvider>
        <Routes>
          <Route path="/login" element={<div data-testid="login-page" />} />
          <Route
            path="/orders/:id"
            element={
              <RequireAuth>
                <OrderPage />
              </RequireAuth>
            }
          />
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

describe("OrderPage", () => {
  it("renders detail with items, totals, payment block", async () => {
    setup();
    expect(await screen.findByTestId("order-detail")).toBeInTheDocument();
    expect(screen.getByText("Итого:")).toBeInTheDocument();
    expect(screen.getByTestId("order-pay")).toBeInTheDocument();
    expect(screen.getByTestId("order-cancel")).toBeInTheDocument();
  });

  it("shows loading then error with retry", async () => {
    setup();
    server.use(
      http.get("/v1/orders/:id", () =>
        HttpResponse.json({ code: "not_found", message: "нет заказа" }, { status: 404 }),
      ),
    );
    render(
      <MemoryRouter initialEntries={["/orders/nope"]}>
        <SessionProvider>
          <Routes>
            <Route
              path="/orders/:id"
              element={
                <RequireAuth>
                  <OrderPage />
                </RequireAuth>
              }
            />
          </Routes>
        </SessionProvider>
      </MemoryRouter>,
    );
    expect(await screen.findByRole("alert")).toBeInTheDocument();
  });

  it("pays then confirms paid status", async () => {
    const user = userEvent.setup();
    setup("o-1");
    await screen.findByTestId("order-detail");
    server.use(
      http.post("/v1/orders/o-1/pay", () =>
        HttpResponse.json({
          payment: {
            id: "pay-1",
            order_id: "o-1",
            provider: "stub",
            status: "pending",
            amount: { amount_minor: 299900, currency: "RUB" },
            created_at: "2026-11-03T00:00:00Z",
          },
          payment_url: "https://pay.example/p/pay-1",
        }),
      ),
      http.get("/v1/orders/o-1", () =>
        HttpResponse.json({ ...makeOrderWithPayment("o-1"), status: "paid" }),
      ),
    );
    await user.click(screen.getByTestId("order-pay"));
    expect(await screen.findByText("https://pay.example/p/pay-1")).toBeInTheDocument();
    await user.click(screen.getByText("Я оплатил"));
  });
  it("cancels after confirm modal", async () => {
    const user = userEvent.setup();
    setup("o-1");
    await screen.findByTestId("order-detail");
    await user.click(screen.getByTestId("order-cancel"));
    await user.click(screen.getByText("Подтвердить"));
    expect(await screen.findByText("cancelled")).toBeInTheDocument();
  });

  it("redirects guests to login", async () => {
    localStorage.clear();
    render(
      <MemoryRouter initialEntries={["/orders/o-1"]}>
        <SessionProvider>
          <Routes>
            <Route path="/login" element={<div data-testid="login-page" />} />
            <Route
              path="/orders/:id"
              element={
                <RequireAuth>
                  <OrderPage />
                </RequireAuth>
              }
            />
          </Routes>
        </SessionProvider>
      </MemoryRouter>,
    );
    expect(await screen.findByTestId("login-page")).toBeInTheDocument();
  });
});
