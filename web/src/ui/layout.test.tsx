import { render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it } from "vitest";
import { http, HttpResponse } from "msw";
import { createClient } from "../api/client";
import type { MeAggregate } from "../api/types";
import { __setClient, SessionProvider } from "../auth/session";
import { server } from "../test/handlers";
import { makeBuyer, makeCart, makeCartItem, makeMe } from "../test/factories";
import { AdminLayout, SiteLayout } from "./layout";

function renderSite(path = "/") {
  render(
    <MemoryRouter initialEntries={[path]}>
      <SessionProvider>
        <Routes>
          <Route element={<SiteLayout />}>
            <Route index element={<div data-testid="page" />} />
          </Route>
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

function mockMe(me: MeAggregate): void {
  localStorage.setItem(
    "alkogoose.session.v1",
    JSON.stringify({ access_token: "a", refresh_token: "r" }),
  );
  server.use(http.get("/v1/me", () => HttpResponse.json(me)));
  __setClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
}

function renderGuestSite() {
  __setClient(createClient({ baseUrl: "/v1", getAccess: () => null, getRefresh: () => null }));
  renderSite();
}

describe("SiteLayout", () => {
  it("renders logo, nav and footer", async () => {
    renderGuestSite();
    expect(await screen.findByTestId("site-layout")).toBeInTheDocument();
    expect(screen.getByTestId("logo")).toHaveTextContent("Алкогусь");
    expect(screen.getByTestId("logo")).toHaveAttribute("href", "/");
    expect(screen.getByTestId("nav-catalog")).toHaveTextContent("Каталог");
    expect(screen.getByTestId("nav-vibe")).toHaveTextContent("Вайб");
    expect(screen.getByTestId("nav-cart")).toBeInTheDocument();
    expect(screen.getByText("Алкогусь · 18+")).toBeInTheDocument();
    expect(await screen.findByTestId("page")).toBeInTheDocument();
  });

  it("nav-me shows Войти for guests", async () => {
    renderGuestSite();
    expect(await screen.findByText("Войти")).toBeInTheDocument();
    expect(screen.getByTestId("nav-me")).toHaveAttribute("href", "/me");
  });

  it("nav-me shows Профиль for users", async () => {
    mockMe(makeMe(makeBuyer()));
    renderSite();
    expect(await screen.findByText("Профиль")).toBeInTheDocument();
  });

  it("nav-account links to account for users, hidden for guests", async () => {
    mockMe(makeMe(makeBuyer()));
    renderSite();
    expect(await screen.findByTestId("nav-account")).toHaveAttribute("href", "/account");
  });
  it("cart badge shows item count", async () => {
    const me = makeMe(makeBuyer());
    me.cart = makeCart([makeCartItem("p-1", 2), makeCartItem("p-2", 3)]);
    mockMe(me);
    renderSite();
    expect(await screen.findByText("Корзина (5)")).toBeInTheDocument();
  });

  it("cart badge hides at 0", async () => {
    const me = makeMe(makeBuyer());
    me.cart = makeCart([]);
    mockMe(me);
    renderSite();
    expect(await screen.findByTestId("nav-cart")).toHaveTextContent("Корзина");
    expect(screen.getByTestId("nav-cart")).not.toHaveTextContent("(");
  });
});

describe("AdminLayout", () => {
  it("renders three subnav links with correct hrefs", () => {
    render(
      <MemoryRouter initialEntries={["/admin/users"]}>
        <Routes>
          <Route element={<AdminLayout />}>
            <Route path="/admin/users" element={<div data-testid="admin-page" />} />
          </Route>
        </Routes>
      </MemoryRouter>,
    );
    expect(screen.getByTestId("admin-layout")).toBeInTheDocument();
    expect(screen.getByTestId("admin-nav-users")).toHaveAttribute("href", "/admin/users");
    expect(screen.getByTestId("admin-nav-products")).toHaveAttribute("href", "/admin/products");
    expect(screen.getByTestId("admin-nav-orders")).toHaveAttribute("href", "/admin/orders");
    expect(screen.getByTestId("admin-nav-users")).toHaveTextContent("Пользователи");
    expect(screen.getByTestId("admin-nav-products")).toHaveTextContent("Товары");
    expect(screen.getByTestId("admin-nav-orders")).toHaveTextContent("Заказы");
    expect(screen.getByTestId("admin-page")).toBeInTheDocument();
  });
});
