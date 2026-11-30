import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { beforeEach, describe, expect, it } from "vitest";
import { createClient } from "@/api/client";
import { setTestClient, SessionProvider } from "@/auth/session";
import { server } from "@/test/handlers";
import { makeCart, makeProductCard, makeShop } from "@/test/factories";
import { PICKED_SHOP_KEY } from "@/shop/pickedShop";
import { ShopPickProvider } from "@/shop/ShopPickContext";
import { CatalogPage } from "@/routes/public/CatalogPage";

function renderCatalog(): void {
  render(
    <MemoryRouter initialEntries={["/"]}>
      <SessionProvider>
        <ShopPickProvider>
          <Routes>
            <Route path="/" element={<CatalogPage />} />
            <Route path="/login" element={<div data-testid="login-page" />} />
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
  server.use(http.get("/v1/cart", () => HttpResponse.json(makeCart([]))));
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
}

describe("Mock and stock-hinted catalog (#10)", () => {
  beforeEach(() => {
    localStorage.removeItem(PICKED_SHOP_KEY);
    authed();
  });

  it("pre-pick teaser shows a stable first-6-per-kind slice with no availability signals", async () => {
    const kinds = ["wine", "beer", "spirits", "liqueur", "champagne", "cider"];
    const items = kinds.flatMap((kind, ki) =>
      Array.from({ length: 8 }, (_, n) =>
        makeProductCard(`${kind}-${n + 1}`, {
          name: `Товар ${kind} ${n + 1}`,
          kind,
          brand: `Бренд ${ki}`,
        }),
      ),
    );
    const seen: string[] = [];
    server.use(
      http.get("/v1/catalog", ({ request }) => {
        seen.push(request.url);
        return HttpResponse.json({
          items,
          page: { page: 1, page_size: 100, total: items.length },
        });
      }),
    );
    const user = userEvent.setup();
    renderCatalog();
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    // Six per kind, stable across reloads.
    expect(screen.getAllByTestId("product-card")).toHaveLength(6 * kinds.length);
    expect(screen.getByTestId("product-card-content-wine-6")).toBeInTheDocument();
    expect(screen.queryByTestId("product-card-content-wine-7")).not.toBeInTheDocument();
    // Teaser: no availability signals, no pagination.
    expect(screen.queryByText("В наличии")).not.toBeInTheDocument();
    expect(screen.queryByText("Нет в наличии")).not.toBeInTheDocument();
    expect(screen.queryByTestId("pagination-top")).not.toBeInTheDocument();
    expect(screen.queryByTestId("pagination")).not.toBeInTheDocument();
    expect(seen.some((u) => u.includes("shop_id"))).toBe(false);
    // Every add still opens the picker.
    await user.click(screen.getByTestId("add-to-cart-wine-1"));
    expect(await screen.findByTestId("shop-picker")).toBeInTheDocument();
  });

  it("post-pick listing shows stock hints and disables out-of-stock adds inline", async () => {
    localStorage.setItem(PICKED_SHOP_KEY, JSON.stringify(makeShop("s-center")));
    let puts = 0;
    server.use(
      http.get("/v1/catalog", () =>
        HttpResponse.json({
          items: [
            makeProductCard("p-1", { in_stock: true, stock_qty: 5 }),
            makeProductCard("p-2", { name: "Пустой товар", in_stock: false, stock_qty: 0 }),
          ],
          page: { page: 1, page_size: 20, total: 2 },
        }),
      ),
      http.put("/v1/cart", () => {
        puts += 1;
        return HttpResponse.json(makeCart([]));
      }),
    );
    const user = userEvent.setup();
    renderCatalog();
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    expect(screen.getByTestId("stock-in-p-1")).toHaveTextContent("В наличии · 5");
    expect(screen.getByTestId("stock-out-p-2")).toHaveTextContent("Нет в наличии");
    expect(screen.getByTestId("add-to-cart-p-2")).toBeDisabled();
    // Disabled add: no request, no popup, no picker.
    await user.click(screen.getByTestId("add-to-cart-p-2"));
    expect(puts).toBe(0);
    expect(screen.queryByTestId("shop-picker")).not.toBeInTheDocument();
  });
});
