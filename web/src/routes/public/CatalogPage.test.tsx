import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { beforeEach, describe, expect, it } from "vitest";
import { createClient } from "../../api/client";
import { makeCart } from "../../test/factories";
import { __setClient, SessionProvider } from "../../auth/session";
import { server } from "../../test/handlers";
import { CatalogPage } from "./CatalogPage";

function renderCatalog(route = "/"): void {
  render(
    <MemoryRouter initialEntries={[route]}>
      <SessionProvider>
        <Routes>
          <Route path="/" element={<CatalogPage />} />
          <Route path="/login" element={<div data-testid="login-page" />} />
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

describe("CatalogPage", () => {
  beforeEach(() => {
    __setClient(createClient({ baseUrl: "/v1", getAccess: () => null, getRefresh: () => null }));
  });

  it("показывает карточки товара", async () => {
    renderCatalog();
    expect(screen.getAllByTestId("skeleton-loading").length).toBeGreaterThan(0);
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    expect(screen.getAllByTestId("product-card").length).toBeGreaterThan(0);
    expect(screen.getByText("Виски Выдержанный")).toBeInTheDocument();
  });

  it("ссылка ведёт на товар, кнопка корзины вне ссылки", async () => {
    renderCatalog();
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    expect(screen.queryByText("К карточке")).not.toBeInTheDocument();
    expect(screen.getByTestId("product-card-link")).toHaveAttribute("href", "/product/p-1");
    expect(screen.getByTestId("product-card-link").querySelector("button")).toBeNull();
    expect(screen.getByTestId("add-to-cart-p-1")).toBeInTheDocument();
  });

  it("без kind·brand в разметке, kind остаётся в aria-label", async () => {
    renderCatalog();
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    expect(screen.queryByText("whiskey · Гусь")).not.toBeInTheDocument();
    expect(screen.getByTestId("product-card-link").getAttribute("aria-label")).toContain("whiskey");
  });

  it("гость редиректится на логин при добавлении", async () => {
    const user = userEvent.setup();
    renderCatalog();
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    await user.click(screen.getByTestId("add-to-cart-p-1"));
    await waitFor(() => expect(screen.getByTestId("login-page")).toBeInTheDocument());
  });

  it("пользователь кладёт товар в корзину, счётчик растёт", async () => {
    localStorage.setItem(
      "alkogoose.session.v1",
      JSON.stringify({ access_token: "a", refresh_token: "r" }),
    );
    __setClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
    server.use(http.get("/v1/cart", () => HttpResponse.json(makeCart([]))));
    const user = userEvent.setup();
    renderCatalog();
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    expect(screen.queryByTestId("cart-count-p-1")).not.toBeInTheDocument();
    await user.click(screen.getByTestId("add-to-cart-p-1"));
    await waitFor(() => expect(screen.getByTestId("cart-count-p-1")).toHaveTextContent("1"));
  });

  it("пустая выдача показывает CTA сброса", async () => {
    server.use(
      http.get("/v1/catalog", () =>
        HttpResponse.json({ items: [], page: { page: 1, page_size: 20, total: 0 } }),
      ),
    );
    const user = userEvent.setup();
    renderCatalog("/?q=zzz-no-such");
    await waitFor(() => expect(screen.getByTestId("catalog-empty")).toBeInTheDocument());
    server.resetHandlers();
    await user.click(screen.getByTestId("empty-cta"));
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
  });

  it("ошибка показывает баннер с повтором", async () => {
    server.use(
      http.get("/v1/catalog", () =>
        HttpResponse.json({ code: "internal", message: "упало" }, { status: 500 }),
      ),
    );
    const user = userEvent.setup();
    renderCatalog();
    await waitFor(() => expect(screen.getByRole("alert")).toHaveTextContent("упало"));
    server.resetHandlers();
    await user.click(screen.getByTestId("banner-retry"));
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
  });

  it("фильтры читаются из URL и меняют URL", async () => {
    const user = userEvent.setup();
    renderCatalog("/?kind=whiskey&q=виски");
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    expect(screen.getByTestId("filter-kind")).toHaveValue("whiskey");
    expect(screen.getByTestId("filter-q")).toHaveValue("виски");
    await user.clear(screen.getByTestId("filter-q"));
    await user.type(screen.getByTestId("filter-q"), "ром");
    await waitFor(() => expect(screen.getByTestId("filter-q")).toHaveValue("ром"));
  });

  it("винтажные фильтры попадают в запрос и сбрасываются", async () => {
    const seen: string[] = [];
    server.use(
      http.get("/v1/catalog", ({ request }) => {
        seen.push(request.url);
        return HttpResponse.json({ items: [], page: { page: 1, page_size: 20, total: 0 } });
      }),
    );
    const user = userEvent.setup();
    renderCatalog("/?min_vintage=2020&max_vintage=2022");
    await waitFor(() => expect(seen.length).toBeGreaterThan(0));
    expect(seen[seen.length - 1]).toContain("min_vintage=2020");
    expect(seen[seen.length - 1]).toContain("max_vintage=2022");
    expect(screen.getByTestId("filter-min-vintage")).toHaveValue("2020");
    expect(screen.getByTestId("filter-max-vintage")).toHaveValue("2022");
    await user.click(screen.getByTestId("filter-reset"));
    await waitFor(() => expect(screen.getByTestId("filter-min-vintage")).toHaveValue(""));
  });
});
