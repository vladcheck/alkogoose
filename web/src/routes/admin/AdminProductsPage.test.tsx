import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it } from "vitest";
import { createClient } from "@/api/client";
import { isRecord } from "@/api/guards";
import { RequireAdmin } from "@/auth/guards";
import { setTestClient, SessionProvider } from "@/auth/session";
import { server } from "@/test/handlers";
import { makeAdminUser, makeBuyer, makeMe, makePage, makeProduct } from "@/test/factories";
import { AdminProductsPage } from "@/routes/admin/AdminProductsPage";

function renderPage(me = makeMe(makeAdminUser())): void {
  localStorage.setItem(
    "alkogoose.session.v1",
    JSON.stringify({ access_token: "a", refresh_token: "r" }),
  );
  server.use(http.get("/v1/me", () => HttpResponse.json(me)));
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
  render(
    <MemoryRouter initialEntries={["/admin/products"]}>
      <SessionProvider>
        <Routes>
          <Route path="/" element={<div data-testid="home-page" />} />
          <Route
            path="/admin/products"
            element={
              <RequireAdmin>
                <AdminProductsPage />
              </RequireAdmin>
            }
          />
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

describe("AdminProductsPage", () => {
  it("сохраняет фото при правке и удаляет только по явному действию", async () => {
    const user = userEvent.setup();
    const product = { ...makeProduct(), photo_urls: ["/v1/uploads/photo-1/blob"] };
    const bodies: Record<string, unknown>[] = [];
    server.use(
      http.get("/v1/admin/products", () =>
        HttpResponse.json({ products: [product], page: makePage(1, 20, 1) }),
      ),
      http.patch("/v1/admin/products/:id", async ({ request }) => {
        const body: unknown = await request.json();
        if (isRecord(body)) bodies.push(body);
        return HttpResponse.json(product);
      }),
    );
    renderPage();
    await screen.findByTestId("admin-products-table");
    await user.click(screen.getByTestId("product-edit"));
    expect(screen.getByAltText("Фото товара 1")).toBeInTheDocument();
    await user.click(screen.getByTestId("product-submit"));
    expect(bodies[0]).not.toHaveProperty("photo_media_ids");
    await user.click(screen.getByTestId("product-edit"));
    await user.click(screen.getByRole("button", { name: "Удалить фото" }));
    await user.click(screen.getByTestId("product-submit"));
    expect(bodies[1]).toHaveProperty("photo_media_ids", []);
  });
  it("показывает таблицу товаров", async () => {
    renderPage();
    expect(await screen.findByTestId("admin-products-table")).toBeInTheDocument();
    expect(screen.getByText("SKU-p-1")).toBeInTheDocument();
    expect(screen.getByText("Виски Выдержанный")).toBeInTheDocument();
  });

  it("создаёт товар через форму", async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByTestId("admin-products-table");
    await user.click(screen.getByTestId("product-new"));
    expect(await screen.findByTestId("product-form")).toBeInTheDocument();
    await user.type(screen.getByTestId("product-sku"), "SKU-NEW");
    await user.type(screen.getByTestId("product-name"), "Новый товар");
    await user.type(screen.getByTestId("product-price"), "299900");
    await user.click(screen.getByTestId("product-submit"));
    expect(await screen.findByTestId("admin-products-table")).toBeInTheDocument();
    expect(screen.queryByTestId("product-form")).not.toBeInTheDocument();
  });

  it("переключает наличие и открывает редактирование", async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByTestId("admin-products-table");
    await user.click(screen.getByTestId("product-stock"));
    expect(await screen.findByTestId("admin-products-table")).toBeInTheDocument();
    await user.click(screen.getByTestId("product-edit"));
    expect(await screen.findByTestId("product-form")).toBeInTheDocument();
  });

  it("показывает загрузку", async () => {
    server.use(http.get("/v1/admin/products", async () => new Promise<Response>(() => undefined)));
    renderPage();
    expect(await screen.findByTestId("admin-products-loading")).toBeInTheDocument();
  });

  it("показывает пустое состояние", async () => {
    server.use(
      http.get("/v1/admin/products", () =>
        HttpResponse.json({ products: [], page: makePage(1, 20, 0) }),
      ),
    );
    renderPage();
    expect(await screen.findByText("Нет товаров")).toBeInTheDocument();
  });

  it("показывает ошибку бэкенда общим сообщением", async () => {
    server.use(
      http.get("/v1/admin/products", () =>
        HttpResponse.json({ code: "internal", message: "boom-products" }, { status: 500 }),
      ),
    );
    renderPage();
    // Unknown server failures map to the generic message (R1 B1), never raw text.
    expect(await screen.findByText("Что-то пошло не так. Попробуйте ещё раз.")).toBeInTheDocument();
  });

  it("редиректит покупателя на главную", async () => {
    renderPage(makeMe(makeBuyer()));
    expect(await screen.findByTestId("home-page")).toBeInTheDocument();
    expect(screen.queryByTestId("admin-products-table")).not.toBeInTheDocument();
  });
});
