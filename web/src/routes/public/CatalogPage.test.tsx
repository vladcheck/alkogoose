import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { RenderResult } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createClient } from "@/api/client";
import { makeCart, makeProductCard } from "@/test/factories";
import { setTestClient, SessionProvider } from "@/auth/session";
import { server } from "@/test/handlers";
import { CATALOG_POLL_MS, CatalogPage } from "@/routes/public/CatalogPage";
import { KIND_OPTIONS } from "@/ui/catalog";

function renderCatalog(route = "/"): RenderResult {
  return render(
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
    setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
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

  it("слайдеры показывают значения по умолчанию и коммитят max-границы по «Применить»", async () => {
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
    // Empty draft ⇔ sliders at defaults; old pair inputs are gone.
    expect(screen.queryByTestId("filter-min-vintage")).not.toBeInTheDocument();
    expect(screen.queryByTestId("filter-max-vintage")).not.toBeInTheDocument();
    expect(screen.getByTestId("filter-range-price")).toBeInTheDocument();
    expect(screen.getByTestId("filter-range-abv")).toBeInTheDocument();
    expect(screen.getByTestId("filter-range-vintage")).toBeInTheDocument();
    expect(screen.getByTestId("filter-price")).toHaveValue("10000");
    expect(screen.getByTestId("filter-abv")).toHaveValue("40");
    expect(screen.getByTestId("filter-year")).toHaveValue("2026");
    expect(screen.getByTestId("filter-range-price")).toHaveTextContent("от 0");
    expect(screen.getByTestId("filter-range-vintage")).toHaveTextContent("от 1900");
    const baseline = seen.length;
    fireEvent.change(screen.getByTestId("filter-price"), { target: { value: "20000" } });
    expect(screen.getByTestId("filter-price")).toHaveValue("20000");
    expect(screen.getByTestId("filter-price-value")).toHaveTextContent("20 000 ₽");
    fireEvent.change(screen.getByTestId("filter-abv"), { target: { value: "12" } });
    expect(screen.getByTestId("filter-abv-value")).toHaveTextContent("12 %");
    // Черновик: движение слайдера не должно вызывать новый запрос.
    expect(seen.length).toBe(baseline);
    await user.click(screen.getByTestId("filter-apply"));
    await waitFor(() => expect(seen.length).toBeGreaterThan(baseline));
    expect(decodeURIComponent(seen[seen.length - 1])).toContain("max_price=20000");
    expect(decodeURIComponent(seen[seen.length - 1])).toContain("max_abv=12");
    expect(seen[seen.length - 1]).not.toContain("min_price");
  });

  it("слайдер года читается из URL, попадает в запрос по «Применить» и сбрасывается", async () => {
    const seen: string[] = [];
    server.use(
      http.get("/v1/catalog", ({ request }) => {
        seen.push(request.url);
        return HttpResponse.json({ items: [], page: { page: 1, page_size: 20, total: 0 } });
      }),
    );
    const user = userEvent.setup();
    renderCatalog("/?max_vintage=2022");
    await waitFor(() => expect(seen.length).toBeGreaterThan(0));
    expect(seen[seen.length - 1]).toContain("max_vintage=2022");
    expect(screen.getByTestId("filter-year")).toHaveValue("2022");
    expect(screen.getByTestId("filter-year-value")).toHaveTextContent("2022");
    const baseline = seen.length;
    fireEvent.change(screen.getByTestId("filter-year"), { target: { value: "2019" } });
    expect(screen.getByTestId("filter-year")).toHaveValue("2019");
    expect(seen.length).toBe(baseline);
    await user.click(screen.getByTestId("filter-apply"));
    await waitFor(() => expect(seen.length).toBeGreaterThan(baseline));
    expect(seen[seen.length - 1]).toContain("max_vintage=2019");
    await user.click(screen.getByTestId("filter-reset"));
    await waitFor(() => expect(screen.getByTestId("filter-year")).toHaveValue("2026"));
    expect(screen.getByTestId("filter-year-value")).toHaveTextContent("2026");
    expect(screen.getByTestId("filter-price")).toHaveValue("10000");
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
