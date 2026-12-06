import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it } from "vitest";
import { createClient } from "@/api/client";
import { RequireAdmin } from "@/auth/guards";
import { setTestClient, SessionProvider } from "@/auth/session";
import { RequireAuth } from "@/auth/guards";
import { server } from "@/test/handlers";
import { makeAdminUser, makeBuyer, makeMe, makeOrderWithPayment } from "@/test/factories";
import { AdminOrdersPage } from "@/routes/admin/AdminOrdersPage";
import { OrderPage } from "@/routes/private/OrderPage";

function renderAdmin(): void {
  localStorage.setItem(
    "alkogoose.session.v1",
    JSON.stringify({ access_token: "a", refresh_token: "r" }),
  );
  server.use(http.get("/v1/me", () => HttpResponse.json(makeMe(makeAdminUser()))));
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
  render(
    <MemoryRouter initialEntries={["/admin/orders"]}>
      <SessionProvider>
        <Routes>
          <Route path="/" element={<div data-testid="home-page" />} />
          <Route
            path="/admin/orders"
            element={
              <RequireAdmin>
                <AdminOrdersPage />
              </RequireAdmin>
            }
          />
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

function renderOrder(orderId = "o-1"): void {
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

describe("R2 admin refund garbage (contracts N3)", () => {
  it("non-numeric amount is a form error, never a full-refund call", async () => {
    const user = userEvent.setup();
    let calls = 0;
    server.use(
      http.get("/v1/admin/orders", () =>
        HttpResponse.json({ orders: [], page: { page: 1, page_size: 20, total: 0 } }),
      ),
      http.get("/v1/admin/orders/:id", () =>
        HttpResponse.json({
          ...makeOrderWithPayment(),
          status: "paid",
          payment: { id: "pay-1", status: "succeeded", provider: "stub" },
        }),
      ),
      http.post("/v1/admin/orders/:id/refund", () => {
        calls += 1;
        return HttpResponse.json({});
      }),
    );
    renderAdmin();
    await user.type(await screen.findByTestId("order-id-input"), "o-1");
    await user.click(screen.getByRole("button", { name: "Открыть" }));
    await user.type(
      await screen.findByLabelText("Сумма возврата в копейках (пусто — полный)"),
      "abc",
    );
    await user.click(screen.getByRole("button", { name: "Вернуть деньги" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(/корректную сумму/i);
    expect(calls).toBe(0);
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
});

describe("R2 order recreate conflicts (contracts N6)", () => {
  it("recreate slot_busy surfaces the suggested slot", async () => {
    const user = userEvent.setup();
    server.use(
      http.get("/v1/orders/o-1", () =>
        HttpResponse.json({ ...makeOrderWithPayment("o-1"), status: "unpayable" }),
      ),
      http.post("/v1/orders/o-1/recreate", () =>
        HttpResponse.json(
          { code: "slot_busy", message: "busy", suggested_slot: "18:00–20:00" },
          { status: 409 },
        ),
      ),
    );
    renderOrder("o-1");
    expect(await screen.findByTestId("stock-conflict")).toBeInTheDocument();
    await user.click(screen.getByTestId("order-recreate"));
    expect(await screen.findByTestId("recreate-slot-busy")).toBeInTheDocument();
    expect(screen.getByTestId("recreate-slot-busy")).toHaveTextContent("18:00–20:00");
  });

  it("recreate stock_conflict names the dead lines", async () => {
    const user = userEvent.setup();
    server.use(
      http.get("/v1/orders/o-1", () =>
        HttpResponse.json({ ...makeOrderWithPayment("o-1"), status: "unpayable" }),
      ),
      http.post("/v1/orders/o-1/recreate", () =>
        HttpResponse.json(
          {
            code: "stock_conflict",
            message: "gone",
            dead_lines: [{ product_id: "p-9", name: "Коньяк", want: 2, have: 0 }],
          },
          { status: 409 },
        ),
      ),
    );
    renderOrder("o-1");
    expect(await screen.findByTestId("stock-conflict")).toBeInTheDocument();
    await user.click(screen.getByTestId("order-recreate"));
    expect(await screen.findByTestId("dead-line-p-9")).toBeInTheDocument();
  });
});
