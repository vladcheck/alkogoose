import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it } from "vitest";
import { createClient } from "@/api/client";
import { setTestClient, SessionProvider } from "@/auth/session";
import { RequireAuth } from "@/auth/guards";
import { server } from "@/test/handlers";
import { makeBuyer, makeCart, makeCartItem, makeMe, makeProductCard } from "@/test/factories";
import { CartPage } from "@/routes/private/CartPage";

function setup(cart = makeCart([makeCartItem("p-1", 2)])): void {
  localStorage.setItem(
    "alkogoose.session.v1",
    JSON.stringify({ access_token: "a", refresh_token: "r" }),
  );
  server.use(http.get("/v1/me", () => HttpResponse.json(makeMe(makeBuyer()))));
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
  server.use(http.get("/v1/cart", () => HttpResponse.json(cart)));
  server.use(
    http.post("/v1/cart/sync", () =>
      HttpResponse.json({ shop_id: null, before: [], after: [], changes: [], cart }),
    ),
  );
  render(
    <MemoryRouter initialEntries={["/cart"]}>
      <SessionProvider>
        <Routes>
          <Route path="/login" element={<div data-testid="login-page" />} />
          <Route path="/" element={<div data-testid="home-page" />} />
          <Route
            path="/cart"
            element={
              <RequireAuth>
                <CartPage />
              </RequireAuth>
            }
          />
          <Route path="/checkout" element={<div data-testid="checkout-page" />} />
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

describe("CartPage", () => {
  it("renders lines, total and checkout link", async () => {
    setup();
    expect(await screen.findByTestId("cart-lines")).toBeInTheDocument();
    expect(screen.getByTestId("cart-total")).toBeInTheDocument();
    expect(screen.getByTestId("cart-clear")).toBeInTheDocument();
    expect(screen.getByTestId("cart-checkout")).toBeInTheDocument();
  });

  it("shows loading then empty state", async () => {
    setup(makeCart([]));
    expect(await screen.findByText("Корзина пуста")).toBeInTheDocument();
    expect(screen.queryByTestId("cart-checkout")).not.toBeInTheDocument();
  });

  it("shows error with retry", async () => {
    setup();
    server.use(
      http.post("/v1/cart/sync", () =>
        HttpResponse.json({ code: "internal", message: "boom" }, { status: 500 }),
      ),
    );
    localStorage.setItem(
      "alkogoose.session.v1",
      JSON.stringify({ access_token: "a", refresh_token: "r" }),
    );
    server.use(http.get("/v1/me", () => HttpResponse.json(makeMe(makeBuyer()))));
    setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
    render(
      <MemoryRouter initialEntries={["/cart"]}>
        <SessionProvider>
          <Routes>
            <Route
              path="/cart"
              element={
                <RequireAuth>
                  <CartPage />
                </RequireAuth>
              }
            />
          </Routes>
        </SessionProvider>
      </MemoryRouter>,
    );
    expect(await screen.findByRole("alert")).toBeInTheDocument();
  });

  it("increments qty via PUT full list", async () => {
    const user = userEvent.setup();
    const updated = makeCart([{ product_id: "p-1", qty: 3, card: makeProductCard("p-1") }]);
    setup();
    await screen.findByTestId("cart-lines");
    server.use(http.put("/v1/cart", () => HttpResponse.json(updated)));
    await user.click(screen.getByLabelText("Увеличить Виски Выдержанный"));
    await waitFor(() => expect(screen.getByTestId("cart-qty-p-1")).toHaveTextContent("3"));
  });

  it("clears cart after confirm", async () => {
    const user = userEvent.setup();
    setup();
    await screen.findByTestId("cart-lines");
    await user.click(screen.getByTestId("cart-clear"));
    server.use(http.delete("/v1/cart", () => HttpResponse.json(makeCart([]))));
    await user.click(screen.getByText("Подтвердить"));
    expect(await screen.findByText("Корзина пуста")).toBeInTheDocument();
  });

  it("redirects guests to login", async () => {
    localStorage.clear();
    render(
      <MemoryRouter initialEntries={["/cart"]}>
        <SessionProvider>
          <Routes>
            <Route path="/login" element={<div data-testid="login-page" />} />
            <Route
              path="/cart"
              element={
                <RequireAuth>
                  <CartPage />
                </RequireAuth>
              }
            />
          </Routes>
        </SessionProvider>
      </MemoryRouter>,
    );
    expect(await screen.findByTestId("login-page")).toBeInTheDocument();
  });
  it("groups rows, stepper pill and summary card in a centered container", async () => {
    setup();
    const page = await screen.findByTestId("cart-page");
    expect(page).toBeInTheDocument();
    const stepper = screen.getByTestId("cart-stepper-p-1");
    expect(stepper).toBeInTheDocument();
    expect(within(stepper).getByTestId("cart-qty-p-1")).toBeInTheDocument();
    expect(within(stepper).getByTestId("cart-decr-p-1")).toBeInTheDocument();
    expect(within(stepper).getByTestId("cart-incr-p-1")).toBeInTheDocument();
    const summary = screen.getByTestId("cart-summary");
    expect(summary).toBeInTheDocument();
    expect(within(summary).getByTestId("cart-total")).toBeInTheDocument();
    expect(within(summary).getByTestId("cart-clear")).toBeInTheDocument();
    expect(within(summary).getByTestId("cart-checkout")).toBeInTheDocument();
  });
});
describe("CartPage stock revalidation (#11)", () => {
  it("shows before→after preview popup on visit", async () => {
    const user = userEvent.setup();
    const fresh = makeCart([makeCartItem("p-1", 1)]);
    setup(makeCart([makeCartItem("p-1", 2)]));
    server.use(
      http.post("/v1/cart/sync", () =>
        HttpResponse.json({
          shop_id: null,
          before: [{ product_id: "p-1", qty: 2 }],
          after: [{ product_id: "p-1", qty: 1 }],
          changes: [{ product_id: "p-1", before_qty: 2, after_qty: 1 }],
          cart: fresh,
        }),
      ),
    );
    await screen.findByTestId("cart-page");
    expect(await screen.findByTestId("cart-sync-preview")).toBeInTheDocument();
    expect(screen.getByTestId("sync-line-p-1")).toHaveTextContent("2 → 1");
    await user.click(screen.getByTestId("cart-sync-ok"));
    await waitFor(() => expect(screen.queryByTestId("cart-sync-preview")).not.toBeInTheDocument());
    expect(screen.getByTestId("cart-qty-p-1")).toHaveTextContent("1");
  });

  it("dropped lines need no action; adjusted lines show before→after", async () => {
    const user = userEvent.setup();
    const fresh = makeCart([makeCartItem("p-1", 1)]);
    setup(makeCart([makeCartItem("p-1", 2), makeCartItem("p-9", 1)]));
    server.use(
      http.post("/v1/cart/sync", () =>
        HttpResponse.json({
          shop_id: null,
          before: [
            { product_id: "p-9", qty: 1 },
            { product_id: "p-1", qty: 2 },
          ],
          after: [{ product_id: "p-1", qty: 1 }],
          changes: [
            { product_id: "p-9", before_qty: 1, after_qty: 0 },
            { product_id: "p-1", before_qty: 2, after_qty: 1 },
          ],
          cart: fresh,
        }),
      ),
      http.put("/v1/cart", () => HttpResponse.json(makeCart([]))),
    );
    await screen.findByTestId("cart-page");
    expect(await screen.findByTestId("cart-sync-preview")).toBeInTheDocument();
    expect(screen.getByTestId("sync-dropped-p-9")).toHaveTextContent("действий не нужно");
    expect(screen.getByTestId("sync-line-p-1")).toHaveTextContent("2 → 1");
    await user.click(screen.getByTestId("cart-sync-ok"));
    await waitFor(() => expect(screen.queryByTestId("cart-sync-preview")).not.toBeInTheDocument());
  });

  it("adjusted line keeps stepper enabled and removal works", async () => {
    const user = userEvent.setup();
    const synced = makeCart([makeCartItem("p-1", 2)]);
    setup(makeCart([makeCartItem("p-1", 3)]));
    server.use(
      http.post("/v1/cart/sync", () =>
        HttpResponse.json({
          shop_id: null,
          before: [{ product_id: "p-1", qty: 3 }],
          after: [{ product_id: "p-1", qty: 2 }],
          changes: [{ product_id: "p-1", before_qty: 3, after_qty: 2 }],
          cart: synced,
        }),
      ),
      http.put("/v1/cart", () => HttpResponse.json(makeCart([]))),
    );
    await screen.findByTestId("cart-page");
    expect(await screen.findByTestId("cart-sync-preview")).toBeInTheDocument();
    await user.click(screen.getByTestId("cart-sync-ok"));
    expect(screen.getByTestId("cart-decr-p-1")).toBeEnabled();
    expect(screen.getByTestId("cart-incr-p-1")).toBeEnabled();
    await user.click(screen.getByRole("button", { name: "Удалить Виски Выдержанный" }));
    expect(await screen.findByText("Корзина пуста")).toBeInTheDocument();
  });

  it("falls back to plain cart load when revalidation is unavailable", async () => {
    setup(makeCart([makeCartItem("p-1", 2)]));
    server.use(http.post("/v1/cart/sync", () => HttpResponse.json({}, { status: 404 })));
    await screen.findByTestId("cart-lines");
    expect(screen.getByTestId("cart-qty-p-1")).toHaveTextContent("2");
    expect(screen.queryByTestId("cart-sync-preview")).not.toBeInTheDocument();
  });
});
