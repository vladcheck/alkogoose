import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createClient } from "@/api/client";

import { putUploadBlob } from "@/api/endpoints";
import { setTestClient, SessionProvider } from "@/auth/session";
import { saveTokens } from "@/auth/storage";
import { PICKED_SHOP_KEY } from "@/shop/pickedShop";
import { ShopPickProvider } from "@/shop/ShopPickContext";
import { server } from "@/test/handlers";
import { makeBuyer, makeMe, makeProductCard, makeShop } from "@/test/factories";
import { parseMaxPrice, VibePage } from "@/routes/public/VibePage";
import { isEmailLike } from "@/routes/public/RegisterPage";
import { RegisterPage } from "@/routes/public/RegisterPage";
import { LoginPage } from "@/routes/public/LoginPage";
import { ProductPage } from "@/routes/public/ProductPage";
import { CatalogPage } from "@/routes/public/CatalogPage";

import { SiteLayout } from "@/ui/layout";

const TOKENS = { access_token: "a", refresh_token: "r" };

function seedAuthed(): void {
  localStorage.setItem("alkogoose.session.v1", JSON.stringify(TOKENS));
  server.use(http.get("/v1/me", () => HttpResponse.json(makeMe(makeBuyer()))));
  setTestClient(
    createClient({
      baseUrl: "/v1",
      getAccess: () => "a",
      getRefresh: () => "r",
      onRefreshed: (t) => saveTokens(t),
    }),
  );
}

beforeEach(() => {
  localStorage.clear();
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "t", getRefresh: () => "r" }));
});

describe("R1 B2: refresh persists rotated tokens", () => {
  it("retry re-reads persisted tokens after refresh", async () => {
    const store = { access: "stale", refresh: "refresh-1" };
    let refreshes = 0;
    server.use(
      http.get("/v1/protected", ({ request }) => {
        if (request.headers.get("Authorization") === "Bearer fresh") {
          return HttpResponse.json({ ok: true });
        }
        return HttpResponse.json({ code: "unauthorized", message: "expired" }, { status: 401 });
      }),
      http.post("/v1/auth/refresh", () => {
        refreshes += 1;
        return HttpResponse.json({ access_token: "fresh", refresh_token: "fresh-r" });
      }),
    );
    const client = createClient({
      baseUrl: "/v1",
      getAccess: () => store.access,
      getRefresh: () => store.refresh,
      onUnauthorized: () => undefined,
      onRefreshed: (t) => {
        store.access = t.access_token;
        store.refresh = t.refresh_token;
      },
    });
    await expect(client.request("GET", "/protected")).resolves.toEqual({ ok: true });
    expect(refreshes).toBe(1);
    expect(store.access).toBe("fresh");
  });
});

function renderRegister(next: string | null): void {
  render(
    <MemoryRouter initialEntries={[next ? `/register?next=${next}` : "/register"]}>
      <SessionProvider>
        <Routes>
          <Route path="/register" element={<RegisterPage />} />
          <Route path="/product/:id" element={<div data-testid="product-target" />} />
          <Route path="/" element={<div data-testid="home-target" />} />
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

describe("R1 B3/C7: register keeps ?next= and validates email", () => {
  it("lands on next after register", async () => {
    const user = userEvent.setup();
    renderRegister(encodeURIComponent("/product/p-1"));
    await user.type(screen.getByTestId("register-name"), "Иван");
    await user.type(screen.getByTestId("register-email"), "ivan@example.com");
    await user.type(screen.getByTestId("register-password"), "password123");
    fireEvent.change(screen.getByTestId("register-birthdate"), {
      target: { value: "1990-01-01" },
    });
    await user.click(screen.getByTestId("register-submit"));
    await waitFor(() => expect(screen.getByTestId("product-target")).toBeInTheDocument());
  });

  it("falls back to / for a hostile next", async () => {
    const user = userEvent.setup();
    renderRegister(encodeURIComponent("https://evil.example/"));
    await user.type(screen.getByTestId("register-name"), "Иван");
    await user.type(screen.getByTestId("register-email"), "ivan@example.com");
    await user.type(screen.getByTestId("register-password"), "password123");
    fireEvent.change(screen.getByTestId("register-birthdate"), {
      target: { value: "1990-01-01" },
    });
    await user.click(screen.getByTestId("register-submit"));
    await waitFor(() => expect(screen.getByTestId("home-target")).toBeInTheDocument());
  });

  it("rejects malformed email client-side", () => {
    expect(isEmailLike("plain")).toBe(false);
    expect(isEmailLike("a@b")).toBe(false);
    expect(isEmailLike("a@b.c")).toBe(true);
  });

  it("login create-account link preserves next", () => {
    render(
      <MemoryRouter initialEntries={["/login?next=%2Fproduct%2Fp-1"]}>
        <SessionProvider>
          <Routes>
            <Route path="/login" element={<LoginPage />} />
          </Routes>
        </SessionProvider>
      </MemoryRouter>,
    );
    const link = screen.getByRole("link", { name: "Создать аккаунт" });
    expect(link.getAttribute("href")).toContain("next=");
  });
});

describe("R1 B5/C3 merged: vibe rating failure surfaces", () => {
  it("failed feedback shows an error, no unhandled rejection", async () => {
    seedAuthed();
    const onUnhandled = vi.fn<() => void>();
    const handler = (e: PromiseRejectionEvent): void => {
      onUnhandled();
      e.preventDefault();
    };
    window.addEventListener("unhandledrejection", handler);
    try {
      server.use(
        http.post("/v1/vibe/recommendations/:id/feedback", () =>
          HttpResponse.json({ code: "internal", message: "boom" }, { status: 500 }),
        ),
      );
      render(
        <MemoryRouter initialEntries={["/vibe"]}>
          <SessionProvider>
            <Routes>
              <Route path="/vibe" element={<VibePage />} />
            </Routes>
          </SessionProvider>
        </MemoryRouter>,
      );
      const user = userEvent.setup();
      await user.type(screen.getByTestId("vibe-text"), "уютный вечер");
      await user.click(screen.getByRole("button", { name: "Подобрать" }));
      await waitFor(() => expect(screen.getByTestId("vibe-results")).toBeInTheDocument());
      await user.click(screen.getByTestId("vibe-star-p-1-5"));
      await waitFor(() =>
        expect(screen.getByTestId("vibe-rate-error-p-1")).toHaveTextContent(
          "Не удалось отправить оценку",
        ),
      );
      expect(screen.queryByText("Спасибо за оценку")).not.toBeInTheDocument();
    } finally {
      window.removeEventListener("unhandledrejection", handler);
    }
    expect(onUnhandled).not.toHaveBeenCalled();
  });

  it("ScoreBar is a named progressbar with range (C12)", async () => {
    seedAuthed();
    render(
      <MemoryRouter initialEntries={["/vibe"]}>
        <SessionProvider>
          <Routes>
            <Route path="/vibe" element={<VibePage />} />
          </Routes>
        </SessionProvider>
      </MemoryRouter>,
    );
    const user = userEvent.setup();
    await user.type(screen.getByTestId("vibe-text"), "вечер");
    await user.click(screen.getByRole("button", { name: "Подобрать" }));
    await waitFor(() => expect(screen.getByTestId("vibe-results")).toBeInTheDocument());
    const bars = screen.getAllByTestId("vibe-score");
    expect(bars.length).toBeGreaterThan(0);
    for (const bar of bars) {
      expect(bar.getAttribute("aria-valuemin")).toBe("0");
      expect(bar.getAttribute("aria-valuemax")).toBe("100");
      expect(bar.getAttribute("aria-label")).toBeTruthy();
    }
  });

  it("occasions failure shows a fallback note (C15)", async () => {
    server.use(
      http.get("/v1/vibe/occasions", () =>
        HttpResponse.json({ code: "internal", message: "boom" }, { status: 500 }),
      ),
    );
    render(
      <MemoryRouter initialEntries={["/vibe"]}>
        <SessionProvider>
          <Routes>
            <Route path="/vibe" element={<VibePage />} />
          </Routes>
        </SessionProvider>
      </MemoryRouter>,
    );
    expect(await screen.findByTestId("vibe-occasion-fallback")).toHaveTextContent(/не удалось/i);
  });

  it("parseMaxPrice rejects garbage and negatives (C8)", () => {
    expect(parseMaxPrice("")).toBeUndefined();
    expect(parseMaxPrice("abc")).toBeNull();
    expect(parseMaxPrice("-5")).toBeNull();
    expect(parseMaxPrice("5000")).toBe(5000);
  });
});

describe("R1 C4: product cart-write failure surfaces", () => {
  it("PUT /cart 500 with a DB leak shows the generic message", async () => {
    seedAuthed();
    const shop = makeShop("s-center");
    localStorage.setItem(PICKED_SHOP_KEY, JSON.stringify(shop));
    server.use(
      http.get("/v1/catalog/:id", () =>
        HttpResponse.json({ ...makeProductCard("p-1"), in_stock: true }),
      ),
      http.put("/v1/cart", () =>
        HttpResponse.json(
          { code: "bad_request", message: 'ERROR: column "shop_id" does not exist' },
          { status: 400 },
        ),
      ),
    );
    render(
      <MemoryRouter initialEntries={["/product/p-1"]}>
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
    const user = userEvent.setup();
    expect(await screen.findByTestId("product-detail")).toBeInTheDocument();
    await user.click(screen.getByTestId("add-to-cart"));
    await waitFor(() =>
      expect(screen.getByTestId("product-cart-error")).toHaveTextContent(
        "Не удалось добавить в корзину",
      ),
    );
    expect(screen.getByTestId("product-cart-error").textContent).not.toContain("shop_id");
  });
});

describe("R1 C9: catalog drops non-numeric filters", () => {
  it("abc vintage never reaches the wire", async () => {
    let seenUrl = "";
    server.use(
      http.get("/v1/catalog", ({ request }) => {
        seenUrl = request.url;
        return HttpResponse.json({
          items: [makeProductCard("p-1")],
          page: { page: 1, page_size: 20, total: 1 },
        });
      }),
    );
    render(
      <MemoryRouter initialEntries={["/?min_vintage=abc&min_price=100"]}>
        <SessionProvider>
          <ShopPickProvider>
            <Routes>
              <Route path="/" element={<CatalogPage />} />
            </Routes>
          </ShopPickProvider>
        </SessionProvider>
      </MemoryRouter>,
    );
    await waitFor(() => expect(seenUrl).toContain("min_price=100"));
    expect(seenUrl).not.toContain("min_vintage");
    expect(seenUrl).not.toContain("NaN");
  });
});

describe("R1 C11: decrement at qty 1 keeps the line", () => {
  it("catalog card decrement clamps instead of deleting", async () => {
    const bodies: unknown[] = [];
    localStorage.setItem("alkogoose.session.v1", JSON.stringify(TOKENS));
    const shop = makeShop("s-center");
    localStorage.setItem(PICKED_SHOP_KEY, JSON.stringify(shop));
    server.use(http.get("/v1/me", () => HttpResponse.json(makeMe(makeBuyer()))));
    setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
    const card = makeProductCard("p-1");
    server.use(
      http.get("/v1/catalog", () =>
        HttpResponse.json({
          items: [card],
          page: { page: 1, page_size: 20, total: 1 },
        }),
      ),
      http.get("/v1/cart", () =>
        HttpResponse.json({
          shop_id: shop.id,
          items: [{ product_id: "p-1", qty: 1, card }],
          total: { amount_minor: 100, currency: "RUB" },
        }),
      ),
      http.put("/v1/cart", async ({ request }) => {
        const body: unknown = await request.json();
        bodies.push(body);
        return HttpResponse.json({
          shop_id: shop.id,
          items: [{ product_id: "p-1", qty: 1, card }],
          total: { amount_minor: 100, currency: "RUB" },
        });
      }),
    );
    render(
      <MemoryRouter initialEntries={["/"]}>
        <SessionProvider>
          <ShopPickProvider>
            <Routes>
              <Route path="/" element={<CatalogPage />} />
            </Routes>
          </ShopPickProvider>
        </SessionProvider>
      </MemoryRouter>,
    );
    const user = userEvent.setup();
    await waitFor(() => expect(screen.getByTestId("card-decr-p-1")).toBeInTheDocument());
    await user.click(screen.getByTestId("card-decr-p-1"));
    await waitFor(() => expect(bodies.length).toBeGreaterThan(0));
    // Qty stays 1: the line is not silently deleted (explicit remove only).
    expect(JSON.stringify(bodies.at(-1))).toContain('"qty":1');
  });
});

describe("R1 B4: logout control exists", () => {
  it("authed nav shows Выйти and signs out", async () => {
    seedAuthed();
    render(
      <MemoryRouter initialEntries={["/"]}>
        <SessionProvider>
          <SiteLayout />
        </SessionProvider>
      </MemoryRouter>,
    );
    const user = userEvent.setup();
    expect(await screen.findByTestId("nav-logout")).toBeInTheDocument();
    await user.click(screen.getByTestId("nav-logout"));
    await waitFor(() => expect(screen.getByTestId("nav-login")).toBeInTheDocument());
    expect(localStorage.getItem("alkogoose.session.v1")).toBeNull();
  });
});

describe("R1 C6: blob PUT returns MediaConfirm", () => {
  it("resolves 200 JSON instead of void", async () => {
    const client = createClient({ baseUrl: "/v1", getAccess: () => "t" });
    const res = await putUploadBlob(client, "u-1", new Blob(["x"]), "text/plain");
    expect(res.media_id).toBeTruthy();
  });
});
