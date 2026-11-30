import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { beforeEach, describe, expect, it } from "vitest";
import { createClient } from "@/api/client";
import { setTestClient, SessionProvider } from "@/auth/session";
import { isRecord } from "@/api/guards";
import { server } from "@/test/handlers";
import { makeCart, makeCartItem, makeProductCard, makeShop } from "@/test/factories";
import type { Shop } from "@/api/types";
import { PICKED_SHOP_KEY } from "@/shop/pickedShop";
import { SiteLayout } from "@/ui/layout";
import { CatalogPage } from "@/routes/public/CatalogPage";

function renderShopCatalog(route = "/"): void {
  render(
    <MemoryRouter initialEntries={[route]}>
      <SessionProvider>
        <Routes>
          <Route element={<SiteLayout />}>
            <Route path="/" element={<CatalogPage />} />
          </Route>
          <Route path="/login" element={<div data-testid="login-page" />} />
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

function authed(cart = makeCart([])): void {
  localStorage.setItem(
    "alkogoose.session.v1",
    JSON.stringify({ access_token: "a", refresh_token: "r" }),
  );
  server.use(
    http.get("/v1/me", () =>
      HttpResponse.json({
        user: { id: "u-1", email: "b@example.com", roles: ["buyer"], created_at: "" },
        profile: { id: "u-1", full_name: "B", age_verified: true },
        cart,
        addresses: [],
      }),
    ),
  );
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
}

describe("Shop picking (#9)", () => {
  beforeEach(() => {
    localStorage.removeItem(PICKED_SHOP_KEY);
    authed();
  });

  it("add-to-cart with no picked shop opens the picker instead of adding", async () => {
    let puts = 0;
    server.use(
      http.get("/v1/cart", () => HttpResponse.json(makeCart([]))),
      http.put("/v1/cart", () => {
        puts += 1;
        return HttpResponse.json(makeCart([]));
      }),
    );
    const user = userEvent.setup();
    renderShopCatalog();
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    await user.click(screen.getByTestId("add-to-cart-p-1"));
    expect(await screen.findByTestId("shop-picker")).toBeInTheDocument();
    expect(puts).toBe(0);
    expect(screen.queryByTestId("cart-count-p-1")).not.toBeInTheDocument();
  });

  it("picking with an empty cart applies directly and scopes the catalog", async () => {
    const seen: string[] = [];
    const putBodies: unknown[] = [];
    const shopBodies: unknown[] = [];
    server.use(
      http.get("/v1/catalog", ({ request }) => {
        seen.push(request.url);
        return HttpResponse.json({
          items: [makeProductCard("p-1")],
          page: { page: 1, page_size: 20, total: 1 },
        });
      }),
      http.get("/v1/cart", () => HttpResponse.json(makeCart([]))),
      http.put("/v1/cart/shop", async ({ request }) => {
        const body: unknown = await request.json();
        shopBodies.push(body);
        return HttpResponse.json(makeCart([], "s-center"));
      }),
      http.put("/v1/cart", async ({ request }) => {
        const body: unknown = await request.json();
        putBodies.push(body);
        return HttpResponse.json(makeCart([], "s-center"));
      }),
    );
    const user = userEvent.setup();
    renderShopCatalog();
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    await user.click(screen.getByTestId("add-to-cart-p-1"));
    expect(await screen.findByTestId("shop-picker")).toBeInTheDocument();
    await user.click(await screen.findByTestId("shop-pick-s-center"));
    await waitFor(() => expect(screen.queryByTestId("shop-picker")).not.toBeInTheDocument());
    // Single server-side bind, then the deferred add lands on top.
    expect(shopBodies).toHaveLength(1);
    expect(isRecord(shopBodies[0]) && shopBodies[0]["shop_id"]).toBe("s-center");
    // The deferred add runs after the pick (getCart → putCart round-trips),
    // so wait for it instead of asserting synchronously.
    await waitFor(() => expect(putBodies.length).toBe(1));
    expect(isRecord(putBodies[0]) && putBodies[0]["items"]).toStrictEqual([
      { product_id: "p-1", qty: 1 },
    ]);
    await waitFor(() => expect(seen.some((u) => u.includes("shop_id=s-center"))).toBe(true));
  });

  it("picking with a non-empty cart asks confirm; confirm wipes and rebinds", async () => {
    authed(makeCart([makeCartItem("p-1", 2)]));
    const seen: string[] = [];
    const shopBodies: unknown[] = [];
    const putBodies: unknown[] = [];
    // The server wipes the cart on bind: after the shop PUT the cart reads empty,
    // so the deferred add lands a single line instead of merging stale state.
    let bound = false;
    server.use(
      http.get("/v1/catalog", ({ request }) => {
        seen.push(request.url);
        return HttpResponse.json({
          items: [makeProductCard("p-1")],
          page: { page: 1, page_size: 20, total: 1 },
        });
      }),
      http.get("/v1/cart", () =>
        HttpResponse.json(bound ? makeCart([]) : makeCart([makeCartItem("p-1", 2)])),
      ),
      http.put("/v1/cart/shop", async ({ request }) => {
        const body: unknown = await request.json();
        shopBodies.push(body);
        bound = true;
        return HttpResponse.json(makeCart([], "s-north"));
      }),
      http.put("/v1/cart", async ({ request }) => {
        const body: unknown = await request.json();
        putBodies.push(body);
        return HttpResponse.json(makeCart([], "s-north"));
      }),
    );
    const user = userEvent.setup();
    renderShopCatalog();
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    await user.click(screen.getByTestId("add-to-cart-p-1"));
    expect(await screen.findByTestId("shop-picker")).toBeInTheDocument();
    await user.click(await screen.findByTestId("shop-pick-s-north"));
    // Confirm step appears; nothing bound yet.
    expect(await screen.findByTestId("shop-pick-confirm")).toBeInTheDocument();
    expect(shopBodies).toHaveLength(0);
    await user.click(screen.getByTestId("shop-pick-confirm-yes"));
    await waitFor(() => expect(screen.queryByTestId("shop-picker")).not.toBeInTheDocument());
    expect(shopBodies).toHaveLength(1);
    expect(isRecord(shopBodies[0]) && shopBodies[0]["shop_id"]).toBe("s-north");
    // The deferred add runs after the pick (getCart → putCart round-trips),
    // so wait for it instead of asserting synchronously.
    await waitFor(() => expect(putBodies.length).toBe(1));
    expect(isRecord(putBodies[0]) && putBodies[0]["items"]).toStrictEqual([
      { product_id: "p-1", qty: 1 },
    ]);
    await waitFor(() => expect(seen.some((u) => u.includes("shop_id=s-north"))).toBe(true));
  });

  it("header search suggests at most 3 shops; selecting follows the pick path", async () => {
    const extra: Shop[] = [1, 2, 3, 4, 5].map((n) => ({
      id: `s-x-${n}`,
      name: `Тестовый магазин ${n}`,
      address_line: `Тестовая улица, ${n}, Москва`,
      city: "Moscow",
    }));
    server.use(
      http.get("/v1/shops", () =>
        HttpResponse.json({
          shops: [...extra, makeShop("s-center"), makeShop("s-north"), makeShop("s-south")],
        }),
      ),
      http.get("/v1/cart", () => HttpResponse.json(makeCart([]))),
    );
    const user = userEvent.setup();
    renderShopCatalog();
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    await user.type(screen.getByTestId("shop-search-input"), "Тестовый");
    await waitFor(() => expect(screen.getByTestId("shop-suggest-list")).toBeInTheDocument());
    expect(screen.getAllByTestId(/shop-suggest-s-/).length).toBe(3);
    await user.click(screen.getByTestId("shop-suggest-s-x-1"));
    await waitFor(() =>
      expect(JSON.parse(localStorage.getItem(PICKED_SHOP_KEY) ?? "null")?.id).toBe("s-x-1"),
    );
  });
});
