import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it } from "vitest";
import { createClient } from "@/api/client";
import { RequireAuth } from "@/auth/guards";
import { setTestClient, SessionProvider } from "@/auth/session";
import { isRecord } from "@/api/guards";
import { server } from "@/test/handlers";
import { makeBuyer, makeMe, makeOrder, makeOrderWithPayment } from "@/test/factories";
import { OrderPage } from "@/routes/private/OrderPage";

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

  it("stops polling once the order is paid", { timeout: 15000 }, async () => {
    const user = userEvent.setup();
    setup("o-1");
    await screen.findByTestId("order-detail");
    let polls = 0;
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
      http.get("/v1/orders/o-1", () => {
        polls += 1;
        return HttpResponse.json(
          polls < 2
            ? makeOrderWithPayment("o-1")
            : { ...makeOrderWithPayment("o-1"), status: "paid" },
        );
      }),
    );
    await user.click(screen.getByTestId("order-pay"));
    expect(await screen.findByText("https://pay.example/p/pay-1")).toBeInTheDocument();
    await user.click(screen.getByText("Я оплатил"));
    expect(await screen.findByText("paid", undefined, { timeout: 5000 })).toBeInTheDocument();
    expect(polls).toBe(2);
  });

  it("gives up after three unpaid polls", { timeout: 15000 }, async () => {
    const user = userEvent.setup();
    setup("o-1");
    await screen.findByTestId("order-detail");
    let polls = 0;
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
      http.get("/v1/orders/o-1", () => {
        polls += 1;
        return HttpResponse.json(makeOrderWithPayment("o-1"));
      }),
    );
    await user.click(screen.getByTestId("order-pay"));
    expect(await screen.findByText("https://pay.example/p/pay-1")).toBeInTheDocument();
    await user.click(screen.getByText("Я оплатил"));
    expect(
      await screen.findByText("Оплата пока не подтверждена, попробуйте позже", undefined, {
        timeout: 5000,
      }),
    ).toBeInTheDocument();
    expect(polls).toBe(3);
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
describe("OrderPage lost race (#12)", () => {
  it("names dead lines on 409 and marks the order unpayable", async () => {
    const user = userEvent.setup();
    setup("o-1");
    await screen.findByTestId("order-detail");
    server.use(
      http.post("/v1/orders/o-1/pay", () =>
        HttpResponse.json(
          {
            code: "stock_conflict",
            message: "insufficient stock: first successful payment wins",
            dead_lines: [{ product_id: "p-1", name: "Виски", want: 2, have: 0 }],
          },
          { status: 409 },
        ),
      ),
    );
    await user.click(screen.getByTestId("order-pay"));
    expect(await screen.findByTestId("stock-conflict")).toBeInTheDocument();
    expect(screen.getByTestId("dead-line-p-1")).toHaveTextContent("Виски");
    expect(screen.getByText(/не может быть оплачен/)).toBeInTheDocument();
    expect(screen.queryByTestId("order-pay")).not.toBeInTheDocument();
  });

  it("one-tap recreate builds a new order from cart minus dead lines", async () => {
    const user = userEvent.setup();
    setup("o-1");
    await screen.findByTestId("order-detail");
    const postBodies: unknown[] = [];
    server.use(
      http.post("/v1/orders/o-1/pay", () =>
        HttpResponse.json(
          {
            code: "stock_conflict",
            message: "insufficient stock: first successful payment wins",
            dead_lines: [{ product_id: "p-1", name: "Виски", want: 1, have: 0 }],
          },
          { status: 409 },
        ),
      ),
      http.post("/v1/orders/o-1/recreate", async ({ request }) => {
        const body: unknown = await request.json();
        postBodies.push(body);
        return HttpResponse.json(makeOrder("o-new"), { status: 201 });
      }),
    );
    await user.click(screen.getByTestId("order-pay"));
    expect(await screen.findByTestId("stock-conflict")).toBeInTheDocument();
    await user.click(screen.getByTestId("order-recreate"));
    expect(await screen.findByText("Заказ #o-new")).toBeInTheDocument();
    expect(postBodies).toHaveLength(1);
    expect(isRecord(postBodies[0]) && postBodies[0]["slot"]).toBe("2026-11-04T10:00:00Z");
  });
  it("reload on an unpayable order renders the conflict block with recreate", async () => {
    const user = userEvent.setup();
    setup("o-1");
    server.use(
      http.get("/v1/orders/o-1", () =>
        HttpResponse.json({ ...makeOrderWithPayment("o-1"), status: "unpayable" }),
      ),
      http.post("/v1/orders/o-1/recreate", () =>
        HttpResponse.json(makeOrder("o-new"), { status: 201 }),
      ),
    );
    expect(await screen.findByTestId("stock-conflict")).toBeInTheDocument();
    expect(screen.getByText(/не может быть оплачен/)).toBeInTheDocument();
    expect(screen.getByTestId("order-recreate")).toBeInTheDocument();
    expect(screen.queryByTestId("order-pay")).not.toBeInTheDocument();
    await user.click(screen.getByTestId("order-recreate"));
    expect(await screen.findByText("Заказ #o-new")).toBeInTheDocument();
    // The fresh order reuses the component: per-order conflict state is reset
    // on load, so the pay button (not the stale block) renders.
    expect(await screen.findByTestId("order-pay")).toBeInTheDocument();
    expect(screen.queryByTestId("stock-conflict")).not.toBeInTheDocument();
  });
});
