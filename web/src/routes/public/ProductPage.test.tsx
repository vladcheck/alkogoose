import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { beforeEach, describe, expect, it } from "vitest";
import { createClient } from "@/api/client";
import { setTestClient, SessionProvider } from "@/auth/session";
import { PICKED_SHOP_KEY } from "@/shop/pickedShop";
import { ShopPickProvider } from "@/shop/ShopPickContext";
import { server } from "@/test/handlers";
import { makeProductDetail, makeShop } from "@/test/factories";
import { ProductPage } from "@/routes/public/ProductPage";

function renderProduct(id = "p-1"): void {
  render(
    <MemoryRouter initialEntries={[`/product/${id}`]}>
      <SessionProvider>
        <ShopPickProvider>
          <Routes>
            <Route path="/product/:id" element={<ProductPage />} />
            <Route path="/login" element={<div data-testid="login-page" />} />
          </Routes>
        </ShopPickProvider>
      </SessionProvider>
    </MemoryRouter>,
  );
}

describe("ProductPage", () => {
  beforeEach(() => {
    localStorage.removeItem(PICKED_SHOP_KEY);
    setTestClient(
      createClient({
        baseUrl: "/v1",
        getAccess: () => "t",
        getRefresh: () => "r",
      }),
    );
  });

  it("показывает карточку товара", async () => {
    renderProduct();
    await waitFor(() => expect(screen.getByTestId("product-detail")).toBeInTheDocument());
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Виски Выдержанный");
    expect(screen.getByTestId("add-to-cart")).toBeInTheDocument();
  });

  it("теги рендерятся без запятых внутри пилюль", async () => {
    const tags = ["crisp", "lager", "party"];
    server.use(
      http.get("/v1/catalog/:id", () => HttpResponse.json({ ...makeProductDetail("p-1"), tags })),
    );
    renderProduct();
    await waitFor(() => expect(screen.getByTestId("product-tags")).toBeInTheDocument());
    const pills = screen.getByTestId("product-tags").querySelectorAll("span");
    expect(pills).toHaveLength(tags.length);
    for (const [idx, pill] of [...pills].entries()) {
      expect(pill.textContent).toBe(tags[idx]);
    }
  });

  it("404 товара показывает встроенный NotFound", async () => {
    server.use(
      http.get("/v1/catalog/:id", () =>
        HttpResponse.json({ code: "not_found", message: "нет такого" }, { status: 404 }),
      ),
    );
    renderProduct("p-nope");
    await waitFor(() => expect(screen.getByText("Страница не найдена")).toBeInTheDocument());
  });

  it("ошибка показывает баннер с повтором", async () => {
    server.use(
      http.get("/v1/catalog/:id", () =>
        HttpResponse.json({ code: "internal", message: "упало" }, { status: 500 }),
      ),
    );
    const user = userEvent.setup();
    renderProduct();
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent("Не удалось загрузить товар"),
    );
    server.resetHandlers();
    await user.click(screen.getByTestId("banner-retry"));
    await waitFor(() => expect(screen.getByTestId("product-detail")).toBeInTheDocument());
  });

  it("нет в наличии — кнопка заблокирована", async () => {
    server.use(
      http.get("/v1/catalog/:id", () =>
        HttpResponse.json({ ...makeProductDetail("p-1"), in_stock: false }),
      ),
    );
    renderProduct();
    await waitFor(() => expect(screen.getByTestId("product-detail")).toBeInTheDocument());
    expect(screen.getByTestId("add-to-cart")).toBeDisabled();
  });

  it("гость редиректится на логин при добавлении", async () => {
    setTestClient(createClient({ baseUrl: "/v1", getAccess: () => null, getRefresh: () => null }));
    const user = userEvent.setup();
    renderProduct();
    await waitFor(() => expect(screen.getByTestId("product-detail")).toBeInTheDocument());
    await user.click(screen.getByTestId("add-to-cart"));
    await waitFor(() => expect(screen.getByTestId("login-page")).toBeInTheDocument());
  });

  it("пользователь кладёт товар в корзину", async () => {
    localStorage.setItem(
      "alkogoose.session.v1",
      JSON.stringify({ access_token: "a", refresh_token: "r" }),
    );
    localStorage.setItem(PICKED_SHOP_KEY, JSON.stringify(makeShop("s-center")));
    const user = userEvent.setup();
    renderProduct();
    await waitFor(() => expect(screen.getByTestId("product-detail")).toBeInTheDocument());
    await user.click(screen.getByTestId("incr"));
    await user.click(screen.getByTestId("add-to-cart"));
    await waitFor(() => expect(screen.getByText("Добавлено")).toBeInTheDocument());
  });

  it("передаёт shop_id после выбора магазина", async () => {
    localStorage.setItem(PICKED_SHOP_KEY, JSON.stringify(makeShop("s-center")));
    const seen: string[] = [];
    server.use(
      http.get("/v1/catalog/:id", ({ request }) => {
        seen.push(request.url);
        return HttpResponse.json(makeProductDetail("p-1"));
      }),
    );
    renderProduct();
    await screen.findByTestId("product-detail");
    expect(seen.some((u) => u.includes("shop_id=s-center"))).toBe(true);
  });

  it("без выбора магазина shop_id не передаётся", async () => {
    const seen: string[] = [];
    server.use(
      http.get("/v1/catalog/:id", ({ request }) => {
        seen.push(request.url);
        return HttpResponse.json(makeProductDetail("p-1"));
      }),
    );
    renderProduct();
    await screen.findByTestId("product-detail");
    expect(seen.some((u) => u.includes("shop_id"))).toBe(false);
  });
});
