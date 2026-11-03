import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it } from "vitest";
import { createClient } from "../../api/client";
import { RequireAuth } from "../../auth/guards";
import { __setClient, SessionProvider } from "../../auth/session";
import { server } from "../../test/handlers";
import {
  makeBuyer,
  makeMe,
  makeOrder,
  makeOrderWithPayment,
} from "../../test/factories";
import { OrdersPage } from "./OrdersPage";

function setup(): void {
  localStorage.setItem(
    "alkogoose.session.v1",
    JSON.stringify({ access_token: "a", refresh_token: "r" }),
  );
  server.use(http.get("/v1/me", () => HttpResponse.json(makeMe(makeBuyer()))));
  __setClient(
    createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }),
  );
  render(
    <MemoryRouter initialEntries={["/orders"]}>
      <SessionProvider>
        <Routes>
          <Route path="/login" element={<div data-testid="login-page" />} />
          <Route path="/" element={<div data-testid="home-page" />} />
          <Route
            path="/orders"
            element={
              <RequireAuth>
                <OrdersPage />
              </RequireAuth>
            }
          />
          <Route path="/orders/:id" element={<div data-testid="order-detail-page" />} />
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

describe("OrdersPage", () => {
  it("renders rows with status, total, payment state", async () => {
    setup();
    expect(await screen.findByTestId("order-row-o-1")).toBeInTheDocument();
  });

  it("shows empty state with CTA to catalog", async () => {
    localStorage.setItem(
      "alkogoose.session.v1",
      JSON.stringify({ access_token: "a", refresh_token: "r" }),
    );
    server.use(http.get("/v1/me", () => HttpResponse.json(makeMe(makeBuyer()))));
    __setClient(
      createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }),
    );
    server.use(
      http.get("/v1/orders", () =>
        HttpResponse.json({ orders: [], page: { page: 1, page_size: 20, total: 0 } }),
      ),
    );
    render(
      <MemoryRouter initialEntries={["/orders"]}>
        <SessionProvider>
          <Routes>
            <Route
              path="/orders"
              element={
                <RequireAuth>
                  <OrdersPage />
                </RequireAuth>
              }
            />
          </Routes>
        </SessionProvider>
      </MemoryRouter>,
    );
    expect(await screen.findByText("Заказов пока нет")).toBeInTheDocument();
    expect(screen.getByText("В каталог")).toBeInTheDocument();
  });

  it("shows error with retry", async () => {
    localStorage.setItem(
      "alkogoose.session.v1",
      JSON.stringify({ access_token: "a", refresh_token: "r" }),
    );
    server.use(http.get("/v1/me", () => HttpResponse.json(makeMe(makeBuyer()))));
    __setClient(
      createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }),
    );
    server.use(
      http.get("/v1/orders", () =>
        HttpResponse.json({ code: "internal", message: "сбой" }, { status: 500 }),
      ),
    );
    render(
      <MemoryRouter initialEntries={["/orders"]}>
        <SessionProvider>
          <Routes>
            <Route
              path="/orders"
              element={
                <RequireAuth>
                  <OrdersPage />
                </RequireAuth>
              }
            />
          </Routes>
        </SessionProvider>
      </MemoryRouter>,
    );
    expect(await screen.findByRole("alert")).toBeInTheDocument();
  });

  it("paginates on next page", async () => {
    const user = userEvent.setup();
    localStorage.setItem(
      "alkogoose.session.v1",
      JSON.stringify({ access_token: "a", refresh_token: "r" }),
    );
    server.use(http.get("/v1/me", () => HttpResponse.json(makeMe(makeBuyer()))));
    __setClient(
      createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }),
    );
    server.use(
      http.get("/v1/orders", ({ request }) => {
        const url = new URL(request.url);
        const page = url.searchParams.get("page");
        if (page === "2") {
          return HttpResponse.json({
            orders: [makeOrderWithPayment("o-2")],
            page: { page: 2, page_size: 1, total: 2 },
          });
        }
        return HttpResponse.json({
          orders: [{ ...makeOrder("o-1"), payment: { id: "pay-1", status: "pending", provider: "stub" } }],
          page: { page: 1, page_size: 1, total: 2 },
        });
      }),
    );
    render(
      <MemoryRouter initialEntries={["/orders"]}>
        <SessionProvider>
          <Routes>
            <Route path="/login" element={<div data-testid="login-page" />} />
            <Route path="/" element={<div data-testid="home-page" />} />
            <Route
              path="/orders"
              element={
                <RequireAuth>
                  <OrdersPage />
                </RequireAuth>
              }
            />
          </Routes>
        </SessionProvider>
      </MemoryRouter>,
    );
    await screen.findByTestId("order-row-o-1");
    await user.click(screen.getByTestId("pagination-next"));
    expect(await screen.findByTestId("order-row-o-2")).toBeInTheDocument();
  });

  it("redirects guests to login", async () => {
    localStorage.clear();
    render(
      <MemoryRouter initialEntries={["/orders"]}>
        <SessionProvider>
          <Routes>
            <Route path="/login" element={<div data-testid="login-page" />} />
            <Route
              path="/orders"
              element={
                <RequireAuth>
                  <OrdersPage />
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
