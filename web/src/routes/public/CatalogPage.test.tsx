import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { RenderResult } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createClient } from "@/api/client";
import { isRecord } from "@/api/guards";
import { makeCart, makeCartItem, makePage, makeProductCard, makeShop } from "@/test/factories";
import { PICKED_SHOP_KEY } from "@/shop/pickedShop";
import { ShopPickProvider } from "@/shop/ShopPickContext";
import { server } from "@/test/handlers";
import { setTestClient, SessionProvider } from "@/auth/session";
import { CATALOG_POLL_MS, CatalogPage } from "@/routes/public/CatalogPage";
import { KIND_OPTIONS } from "@/ui/catalog";
import { readFileSync } from "node:fs";
import { join } from "node:path";

/** Stateful /v1/cart overrides: GET serves the local cart, PUT replaces it (mirrors handlers). */
function seedCart(qty: number): void {
  localStorage.setItem(
    "alkogoose.session.v1",
    JSON.stringify({ access_token: "a", refresh_token: "r" }),
  );
  localStorage.setItem(PICKED_SHOP_KEY, JSON.stringify(makeShop("s-center")));
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
  let cart = makeCart([makeCartItem("p-1", qty)]);
  server.use(http.get("/v1/cart", () => HttpResponse.json(cart)));
  server.use(
    http.put("/v1/cart", async ({ request }) => {
      const body: unknown = await request.json();
      const rawItems: unknown = isRecord(body) ? body["items"] : undefined;
      const items = Array.isArray(rawItems)
        ? rawItems.filter(
            (item): item is { product_id: string; qty: number } =>
              isRecord(item) &&
              typeof item["product_id"] === "string" &&
              typeof item["qty"] === "number",
          )
        : [];
      cart = makeCart(items.map((i) => makeCartItem(i.product_id, i.qty)));
      return HttpResponse.json(cart);
    }),
  );
}
function renderCatalog(route = "/"): RenderResult {
  return render(
    <MemoryRouter initialEntries={[route]}>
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

describe("CatalogPage", () => {
  beforeEach(() => {
    localStorage.removeItem(PICKED_SHOP_KEY);
    setTestClient(createClient({ baseUrl: "/v1", getAccess: () => null, getRefresh: () => null }));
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
    expect(screen.queryByText("spirits · Гусь")).not.toBeInTheDocument();
    expect(screen.getByTestId("product-card-link").getAttribute("aria-label")).toContain("spirits");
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
    localStorage.setItem(PICKED_SHOP_KEY, JSON.stringify(makeShop("s-center")));
    setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
    server.use(http.get("/v1/cart", () => HttpResponse.json(makeCart([]))));
    const user = userEvent.setup();
    renderCatalog();
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    expect(screen.queryByTestId("cart-count-p-1")).not.toBeInTheDocument();
    await user.click(screen.getByTestId("add-to-cart-p-1"));
    await waitFor(() => expect(screen.getByTestId("cart-count-p-1")).toHaveTextContent("1"));
  });
  it("карточка товара в корзине показывает уменьшение и удаление", async () => {
    seedCart(2);
    const user = userEvent.setup();
    renderCatalog();
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    expect(await screen.findByTestId("cart-count-p-1")).toHaveTextContent("2");
    await user.click(screen.getByTestId("card-decr-p-1"));
    await waitFor(() => expect(screen.getByTestId("cart-count-p-1")).toHaveTextContent("1"));
    // Decrement at qty 1 clamps (R1 C11): removal is the explicit remove button.
    await user.click(screen.getByTestId("card-decr-p-1"));
    expect(screen.getByTestId("cart-count-p-1")).toHaveTextContent("1");
    await user.click(screen.getByTestId("card-remove-p-1"));
    await waitFor(() => expect(screen.queryByTestId("cart-count-p-1")).not.toBeInTheDocument());
    expect(screen.getByTestId("add-to-cart-p-1")).toBeInTheDocument();
  });

  it("карточка удаляет линию кнопкой удаления", async () => {
    seedCart(1);
    const user = userEvent.setup();
    renderCatalog();
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    expect(await screen.findByTestId("cart-count-p-1")).toHaveTextContent("1");
    await user.click(screen.getByTestId("card-remove-p-1"));
    await waitFor(() => expect(screen.queryByTestId("cart-count-p-1")).not.toBeInTheDocument());
  });

  it("карточка упорядочивает контролы: минус, счётчик, плюс, корзина", async () => {
    seedCart(5);
    renderCatalog();
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    // cart-controls renders before cart data loads; wait for the data-driven count.
    await screen.findByTestId("cart-count-p-1");
    const controls = screen.getByTestId("cart-controls-p-1");
    const order = ["card-decr-p-1", "cart-count-p-1", "add-to-cart-p-1", "card-remove-p-1"].map(
      (id) => controls.querySelector(`[data-testid="${id}"]`),
    );
    for (const el of order) expect(el).not.toBeNull();
    for (let i = 0; i < order.length - 1; i += 1) {
      expect(order[i]!.compareDocumentPosition(order[i + 1]!)).toBe(
        Node.DOCUMENT_POSITION_FOLLOWING,
      );
    }
  });

  it("плюс карточки — плоский glyph без рамки-бокса", async () => {
    seedCart(5);
    renderCatalog();
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    const plus = await screen.findByTestId("add-to-cart-p-1");
    expect(plus.querySelector("svg")).toHaveClass("lucide-plus");
    expect(plus.querySelector("svg")).not.toHaveClass("lucide-square-plus");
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
    // Unknown server failures map to the generic message (R1 B1), never raw text.
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent("Не удалось загрузить каталог"),
    );
    server.resetHandlers();
    await user.click(screen.getByTestId("banner-retry"));
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
  });

  it("фильтры читаются из URL и меняют URL по «Применить»", async () => {
    const seen: string[] = [];
    server.use(
      http.get("/v1/catalog", ({ request }) => {
        seen.push(request.url);
        return HttpResponse.json({
          items: [makeProductCard("p-1")],
          page: { page: 1, page_size: 20, total: 1 },
        });
      }),
    );
    const user = userEvent.setup();
    renderCatalog("/?kind=spirits&q=виски");
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    expect(screen.getByTestId("filter-kind")).toHaveValue("spirits");
    expect(screen.getByTestId("filter-q")).toHaveValue("виски");
    const baseline = seen.length;
    await user.clear(screen.getByTestId("filter-q"));
    await user.type(screen.getByTestId("filter-q"), "ром");
    await waitFor(() => expect(screen.getByTestId("filter-q")).toHaveValue("ром"));
    // Черновик: ввод не должен вызывать новый запрос, пока не нажат «Применить».
    expect(seen.length).toBe(baseline);
    await user.click(screen.getByTestId("filter-apply"));
    await waitFor(() => expect(seen.length).toBeGreaterThan(baseline));
    expect(decodeURIComponent(seen[seen.length - 1])).toContain("q=ром");
  });

  it("пары «от/до» пусты по умолчанию и коммитят обе границы по «Применить»", async () => {
    const seen: string[] = [];
    server.use(
      http.get("/v1/catalog", ({ request }) => {
        seen.push(request.url);
        return HttpResponse.json({
          items: [makeProductCard("p-1")],
          page: { page: 1, page_size: 20, total: 1 },
        });
      }),
    );
    const user = userEvent.setup();
    renderCatalog("/");
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    // Empty draft ⇔ all pair inputs blank; slider groups are gone.
    expect(screen.queryByTestId("filter-range-price")).not.toBeInTheDocument();
    expect(screen.queryByTestId("filter-price")).not.toBeInTheDocument();
    expect(screen.getByTestId("filter-group-price")).toBeInTheDocument();
    expect(screen.getByTestId("filter-group-abv")).toBeInTheDocument();
    expect(screen.getByTestId("filter-group-vintage")).toBeInTheDocument();
    expect(screen.getByTestId("filter-min-price")).toHaveValue("");
    expect(screen.getByTestId("filter-max-price")).toHaveValue("");
    expect(screen.getByTestId("filter-min-abv")).toHaveValue("");
    expect(screen.getByTestId("filter-max-abv")).toHaveValue("");
    expect(screen.getByTestId("filter-min-vintage")).toHaveValue("");
    expect(screen.getByTestId("filter-max-vintage")).toHaveValue("");
    const baseline = seen.length;
    fireEvent.change(screen.getByTestId("filter-min-price"), { target: { value: "1000" } });
    fireEvent.change(screen.getByTestId("filter-max-price"), { target: { value: "20000" } });
    expect(screen.getByTestId("filter-min-price")).toHaveValue("1000");
    expect(screen.getByTestId("filter-max-price")).toHaveValue("20000");
    fireEvent.change(screen.getByTestId("filter-min-abv"), { target: { value: "5" } });
    fireEvent.change(screen.getByTestId("filter-max-abv"), { target: { value: "12" } });
    expect(screen.getByTestId("filter-max-abv")).toHaveValue("12");
    // Черновик: ввод не должен вызывать новый запрос, пока не нажат «Применить».
    expect(seen.length).toBe(baseline);
    await user.click(screen.getByTestId("filter-apply"));
    await waitFor(() => expect(seen.length).toBeGreaterThan(baseline));
    expect(decodeURIComponent(seen[seen.length - 1])).toContain("min_price=1000");
    expect(decodeURIComponent(seen[seen.length - 1])).toContain("max_price=20000");
    expect(decodeURIComponent(seen[seen.length - 1])).toContain("min_abv=5");
    expect(decodeURIComponent(seen[seen.length - 1])).toContain("max_abv=12");
  });

  it("пары «от/до»: один общий заголовок и один ряд с обоими полями; поиск — первое поле", async () => {
    renderCatalog("/");
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    const pairs = [
      {
        group: "filter-group-price",
        row: "filter-row-price",
        min: "filter-min-price",
        max: "filter-max-price",
        title: "Цена (₽)",
      },
      {
        group: "filter-group-abv",
        row: "filter-row-abv",
        min: "filter-min-abv",
        max: "filter-max-abv",
        title: "Крепость",
      },
      {
        group: "filter-group-vintage",
        row: "filter-row-vintage",
        min: "filter-min-vintage",
        max: "filter-max-vintage",
        title: "Год",
      },
    ];
    for (const p of pairs) {
      const groupEl = screen.getByTestId(p.group);
      // Ряд — единственный flex-контейнер группы, оба поля живут внутри него.
      expect(groupEl.querySelectorAll(".filter-row")).toHaveLength(1);
      const rowEl = screen.getByTestId(p.row);
      expect(rowEl).toContainElement(screen.getByTestId(p.min));
      expect(rowEl).toContainElement(screen.getByTestId(p.max));
      // Один видимый заголовок на группу.
      expect(within(groupEl).getByText(p.title)).toBeInTheDocument();
    }
    // Старые подписи «от/до» убраны из видимой разметки (остались только aria-labels).
    expect(screen.queryByText("Крепость от")).not.toBeInTheDocument();
    expect(screen.queryByText("Крепость до")).not.toBeInTheDocument();
    expect(screen.queryByText("Цена от (₽)")).not.toBeInTheDocument();
    expect(screen.queryByText("Цена до (₽)")).not.toBeInTheDocument();
    expect(screen.queryByText("Год от")).not.toBeInTheDocument();
    expect(screen.queryByText("Год до")).not.toBeInTheDocument();
    // Поиск — первое поле сайдбара.
    const q = screen.getByTestId("filter-q");
    for (const id of [
      "filter-kind",
      "filter-brand",
      "filter-group-price",
      "filter-group-abv",
      "filter-group-vintage",
    ]) {
      expect(
        q.compareDocumentPosition(screen.getByTestId(id)) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    }
  });

  it("пара года читается из URL, попадает в запрос по «Применить» и сбрасывается", async () => {
    const seen: string[] = [];
    server.use(
      http.get("/v1/catalog", ({ request }) => {
        seen.push(request.url);
        return HttpResponse.json({ items: [], page: { page: 1, page_size: 20, total: 0 } });
      }),
    );
    const user = userEvent.setup();
    renderCatalog("/?min_vintage=1990&max_vintage=2022");
    await waitFor(() => expect(seen.length).toBeGreaterThan(0));
    expect(seen[seen.length - 1]).toContain("min_vintage=1990");
    expect(seen[seen.length - 1]).toContain("max_vintage=2022");
    expect(screen.getByTestId("filter-min-vintage")).toHaveValue("1990");
    expect(screen.getByTestId("filter-max-vintage")).toHaveValue("2022");
    const baseline = seen.length;
    fireEvent.change(screen.getByTestId("filter-max-vintage"), { target: { value: "2019" } });
    expect(screen.getByTestId("filter-max-vintage")).toHaveValue("2019");
    expect(screen.getByTestId("filter-min-vintage")).toHaveValue("1990");
    expect(seen.length).toBe(baseline);
    await user.click(screen.getByTestId("filter-apply"));
    await waitFor(() => expect(seen.length).toBeGreaterThan(baseline));
    expect(seen[seen.length - 1]).toContain("max_vintage=2019");
    expect(seen[seen.length - 1]).toContain("min_vintage=1990");
    await user.click(screen.getByTestId("filter-reset"));
    await waitFor(() => expect(screen.getByTestId("filter-max-vintage")).toHaveValue(""));
    expect(screen.getByTestId("filter-min-vintage")).toHaveValue("");
    expect(screen.getByTestId("filter-min-price")).toHaveValue("");
    expect(screen.getByTestId("filter-max-price")).toHaveValue("");
  });

  it("каждый вид из фильтра возвращает результаты", async () => {
    // Sequential on purpose: each iteration reconfigures the shared MSW
    // handlers and mounts/unmounts the page, so iterations must not overlap.
    // A promise chain keeps the order without `await` in a loop body.
    await KIND_OPTIONS.filter((opt) => opt.value !== "").reduce<Promise<void>>(
      async (prev, opt) => {
        await prev;
        const seen: string[] = [];
        server.use(
          http.get("/v1/catalog", ({ request }) => {
            seen.push(request.url);
            return HttpResponse.json({
              items: [{ ...makeProductCard("p-1"), kind: opt.value }],
              page: { page: 1, page_size: 20, total: 1 },
            });
          }),
        );
        const view = renderCatalog(`/?kind=${opt.value}`);
        await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
        expect(seen[seen.length - 1]).toContain(`kind=${opt.value}`);
        expect(screen.getAllByTestId("product-card").length).toBeGreaterThan(0);
        view.unmount();
        server.resetHandlers();
      },
      Promise.resolve(),
    );
  });
});

function threePageCatalog(): void {
  server.use(
    http.get("/v1/catalog", () =>
      HttpResponse.json({
        items: [makeProductCard("p-1")],
        page: makePage(1, 20, 60),
      }),
    ),
  );
}

describe("CatalogPage top pagination", () => {
  beforeEach(() => {
    localStorage.setItem(PICKED_SHOP_KEY, JSON.stringify(makeShop("s-center")));
    setTestClient(createClient({ baseUrl: "/v1", getAccess: () => null, getRefresh: () => null }));
  });

  it("both navs show page 3 on direct URL access", async () => {
    threePageCatalog();
    renderCatalog("/?page=3");
    const top = await screen.findByTestId("pagination-top");
    const bottom = await screen.findByTestId("pagination");
    expect(within(top).getByTestId("pagination-info")).toHaveTextContent("3 / 3");
    expect(within(bottom).getByTestId("pagination-info")).toHaveTextContent("3 / 3");
  });

  it("clicking the top nav updates the URL and both navs follow", async () => {
    const user = userEvent.setup();
    threePageCatalog();
    renderCatalog("/?page=1");
    const top = await screen.findByTestId("pagination-top");
    await user.click(within(top).getByTestId("pagination-next"));
    const updatedTop = await screen.findByTestId("pagination-top");
    const updatedBottom = await screen.findByTestId("pagination");
    expect(within(updatedTop).getByTestId("pagination-info")).toHaveTextContent("2 / 3");
    expect(within(updatedBottom).getByTestId("pagination-info")).toHaveTextContent("2 / 3");
  });
});

function catalogBody(): {
  items: unknown[];
  page: { page: number; page_size: number; total: number };
} {
  return {
    items: [],
    page: { page: 1, page_size: 20, total: 0 },
  };
}

async function renderAndSettle(seen: string[]): Promise<RenderResult> {
  server.use(
    http.get("/v1/catalog", ({ request }) => {
      seen.push(request.url);
      return HttpResponse.json(catalogBody());
    }),
  );
  const view = renderCatalog();
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0);
  });
  return view;
}

describe("CatalogPage live refresh", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    setTestClient(createClient({ baseUrl: "/v1", getAccess: () => null, getRefresh: () => null }));
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("initial fetch happens on mount", async () => {
    const seen: string[] = [];
    await renderAndSettle(seen);
    expect(seen.length).toBe(1);
  });

  it("poll refetch happens after the interval", async () => {
    const seen: string[] = [];
    await renderAndSettle(seen);
    expect(seen.length).toBe(1);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(CATALOG_POLL_MS);
    });
    expect(seen.length).toBe(2);
  });

  it("skips the poll request when the tab is hidden", async () => {
    const seen: string[] = [];
    await renderAndSettle(seen);
    Object.defineProperty(document, "hidden", { value: true, configurable: true });
    try {
      await act(async () => {
        await vi.advanceTimersByTimeAsync(CATALOG_POLL_MS);
      });
      expect(seen.length).toBe(1);
    } finally {
      Object.defineProperty(document, "hidden", { value: false, configurable: true });
    }
  });

  it("refetches on window focus", async () => {
    const seen: string[] = [];
    await renderAndSettle(seen);
    await act(async () => {
      window.dispatchEvent(new Event("focus"));
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(seen.length).toBe(2);
  });

  it("no fetch after unmount (interval cleanup)", async () => {
    const seen: string[] = [];
    const view = await renderAndSettle(seen);
    view.unmount();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(CATALOG_POLL_MS * 2);
    });
    expect(seen.length).toBe(1);
  });
});

describe("CatalogPage filter drawer (phones)", () => {
  beforeEach(() => {
    setTestClient(createClient({ baseUrl: "/v1", getAccess: () => null, getRefresh: () => null }));
  });

  it("показывает кнопку «Фильтры» с иконкой-фильтром", async () => {
    renderCatalog("/");
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    const button = screen.getByTestId("catalog-filter-button");
    expect(button).toHaveTextContent("Фильтры");
    expect(button.querySelector("svg")).not.toBeNull();
  });

  it("кнопка открывает drawer слева с теми же фильтрами", async () => {
    renderCatalog("/");
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    fireEvent.click(screen.getByTestId("catalog-filter-button"));
    const drawer = await screen.findByRole("dialog", { name: "Фильтры" });
    expect(drawer).toHaveAttribute("data-testid", "catalog-filter-drawer");
    expect(drawer).toHaveAttribute("aria-modal", "true");
    expect(within(drawer).getByTestId("filter-q")).toBeInTheDocument();
    expect(within(drawer).getByTestId("filter-apply")).toBeInTheDocument();
  });

  it("«Применить» в drawer обновляет URL и закрывает drawer", async () => {
    const seen: string[] = [];
    server.use(
      http.get("/v1/catalog", ({ request }) => {
        seen.push(request.url);
        return HttpResponse.json({
          items: [makeProductCard("p-1")],
          page: { page: 1, page_size: 20, total: 1 },
        });
      }),
    );
    renderCatalog("/");
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    fireEvent.click(screen.getByTestId("catalog-filter-button"));
    const drawer = await screen.findByTestId("catalog-filter-drawer");
    const baseline = seen.length;
    fireEvent.change(within(drawer).getByTestId("filter-q"), { target: { value: "ром" } });
    fireEvent.click(within(drawer).getByTestId("filter-apply"));
    await waitFor(() => expect(seen.length).toBeGreaterThan(baseline));
    expect(decodeURIComponent(seen[seen.length - 1])).toContain("q=ром");
    expect(screen.queryByTestId("catalog-filter-drawer")).not.toBeInTheDocument();
  });

  it("«Сбросить» в drawer очищает URL и закрывает drawer", async () => {
    renderCatalog("/?kind=spirits&q=виски");
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    fireEvent.click(screen.getByTestId("catalog-filter-button"));
    const drawer = await screen.findByTestId("catalog-filter-drawer");
    fireEvent.click(within(drawer).getByTestId("filter-reset"));
    await waitFor(() =>
      expect(screen.queryByTestId("catalog-filter-drawer")).not.toBeInTheDocument(),
    );
    await waitFor(() => expect(screen.getByTestId("filter-q")).toHaveValue(""));
    expect(screen.getByTestId("filter-kind")).toHaveValue("");
  });

  it("Escape закрывает drawer и возвращает фокус на кнопку", async () => {
    renderCatalog("/");
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    // Phone CSS (display: inline-flex) overrides the desktop `hidden` in a real
    // browser; jsdom applies no author CSS and jsdom ≥25 leaves hidden elements
    // unfocusable, so drop it to simulate phone rendering.
    const opener = screen.getByTestId("catalog-filter-button");
    opener.removeAttribute("hidden");
    fireEvent.click(opener);
    await screen.findByTestId("catalog-filter-drawer");
    fireEvent.keyDown(document, { key: "Escape" });
    await waitFor(() =>
      expect(screen.queryByTestId("catalog-filter-drawer")).not.toBeInTheDocument(),
    );
    expect(screen.getByTestId("catalog-filter-button")).toHaveFocus();
  });

  it("клик по backdrop закрывает drawer", async () => {
    renderCatalog("/");
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    fireEvent.click(screen.getByTestId("catalog-filter-button"));
    await screen.findByTestId("catalog-filter-drawer");
    fireEvent.click(screen.getByTestId("catalog-filter-backdrop"));
    await waitFor(() =>
      expect(screen.queryByTestId("catalog-filter-drawer")).not.toBeInTheDocument(),
    );
  });

  it("фокус уходит в drawer, скролл страницы блокируется и восстанавливается", async () => {
    renderCatalog("/");
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    // Phone CSS (display: inline-flex) overrides the desktop `hidden` in a real
    // browser; jsdom applies no author CSS and jsdom ≥25 leaves hidden elements
    // unfocusable, so drop it to simulate phone rendering.
    const opener = screen.getByTestId("catalog-filter-button");
    opener.removeAttribute("hidden");
    fireEvent.click(opener);
    const drawer = await screen.findByTestId("catalog-filter-drawer");
    expect(within(drawer).getByTestId("catalog-filter-close")).toHaveFocus();
    expect(document.body.style.overflow).toBe("hidden");
    fireEvent.click(within(drawer).getByTestId("catalog-filter-close"));
    await waitFor(() =>
      expect(screen.queryByTestId("catalog-filter-drawer")).not.toBeInTheDocument(),
    );
    expect(document.body.style.overflow).not.toBe("hidden");
    expect(screen.getByTestId("catalog-filter-button")).toHaveFocus();
  });
});

describe("ProductCard two-div structure", () => {
  beforeEach(() => {
    localStorage.setItem(PICKED_SHOP_KEY, JSON.stringify(makeShop("s-center")));
    setTestClient(createClient({ baseUrl: "/v1", getAccess: () => null, getRefresh: () => null }));
  });

  it("card has exactly two child divs: content (image + text) and actions", async () => {
    renderCatalog("/");
    await waitFor(() => expect(screen.getByTestId("catalog-grid")).toBeInTheDocument());
    const card = screen.getAllByTestId("product-card")[0];
    const kids = Array.from(card.children).filter(
      (el): el is HTMLElement => el instanceof HTMLElement && el.tagName === "DIV",
    );
    expect(kids).toHaveLength(2);
    const [content, actions] = kids;
    if (!content || !actions) throw new Error("expected content + actions divs");
    expect(content.getAttribute("data-testid")).toBe("product-card-content-p-1");
    expect(within(content).getByTestId("product-card-link")).toBeInTheDocument();
    expect(content.querySelector("h3")).not.toBeNull();
    expect(content.querySelector("img, [data-testid='product-photo-fallback']")).not.toBeNull();
    // Chip lives in content, next to the image — not in the actions row.
    expect(within(content).getByText("В наличии")).toBeInTheDocument();
    expect(actions.getAttribute("data-testid")).toBe("product-card-actions");
    expect(within(actions).getByTestId("price-tag")).toBeInTheDocument();
    expect(within(actions).getByTestId("cart-controls-p-1")).toBeInTheDocument();
    expect(within(actions).queryByText("В наличии")).toBeNull();
  });

  it("card CSS: flex-vertical space-between, absolute corner chip, x2/3 price, nowrap row", async () => {
    const css = readFileSync(
      join(import.meta.dirname, "..", "..", "ui", "components", "Card.css"),
      "utf8",
    );
    const cardBlocks = css.match(/div\[data-testid="product-card"\]\s*\{[^}]*\}/g) ?? [];
    expect(
      cardBlocks.some(
        (block) => block.includes("flex-direction: column") && block.includes("space-between"),
      ),
    ).toBe(true);
    expect(css).toMatch(/product-card-content-[^}]*position:\s*relative/);
    const chipBlocks =
      css.match(/div\[data-testid="product-card"\]\s*span\[data-testid="badge"\]\s*\{[^}]*\}/g) ??
      [];
    expect(chipBlocks).toHaveLength(1);
    const [chip] = chipBlocks;
    if (!chip) throw new Error("expected card chip rule");
    // Layering: pinned inside the image corner, above the photo.
    expect(chip).toMatch(/position:\s*absolute/);
    expect(chip).toMatch(/z-index:\s*1/);
    expect(chip).toMatch(/top:\s*var\(--sp-2\)/);
    expect(chip).toMatch(/right:\s*var\(--sp-2\)/);
    // Size: x2/3 of the success-tone font/padding, no outside overhang.
    expect(chip).toContain("calc(var(--step-tiny) * 2 / 3)");
    expect(chip).toContain("calc(var(--sp-1-5) * 2 / 3)");
    expect(chip).not.toContain("translate(50%");
    // Solid: baked-opaque success hue, no translucent wash.
    expect(chip).toContain("color-mix");
    expect(chip).not.toContain("rgba");
    expect(css).toContain("calc(var(--step-body) * 2 / 3)");
    expect(css).toMatch(/product-card-actions[^}]*flex-wrap:\s*nowrap/);
  });
});
